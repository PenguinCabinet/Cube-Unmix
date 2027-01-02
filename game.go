package main

import (
	"math/rand/v2"
	"strings"
	"time"
)

type vector [3]int

var axes = [3]vector{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
var titleActions = []string{"free", "timed", "time_attack", "settings", "leaderboard"}

type face struct {
	Name  string `json:"name"`
	Axis  int    `json:"axis"`
	Layer int    `json:"layer"`
	Color int    `json:"color"`
}

var faces = []face{
	{"R", 0, 1, 0}, {"L", 0, -1, 1}, {"U", 1, 1, 2},
	{"D", 1, -1, 3}, {"F", 2, 1, 4}, {"B", 2, -1, 5},
}

type move struct {
	Name      string `json:"name"`
	Axis      int    `json:"axis"`
	Layer     int    `json:"layer"`
	Direction int    `json:"direction"`
}

var moves = func() []move {
	var result []move
	add := func(name string, axis, layer, direction int) {
		result = append(result, move{name, axis, layer, direction}, move{name + "'", axis, layer, -direction})
	}
	for _, face := range faces {
		add(face.Name, face.Axis, face.Layer, -face.Layer)
	}
	add("M", 0, 0, 1)
	add("E", 1, 0, 1)
	add("S", 2, 0, -1)
	return result
}()

type piece struct {
	Position vector    `json:"position"`
	Basis    [3]vector `json:"basis"`
}

type position [26]piece
type faceGrid [6][3][3]int

var home = func() position {
	var pieces position
	index := 0
	for x := -1; x <= 1; x++ {
		for y := -1; y <= 1; y++ {
			for z := -1; z <= 1; z++ {
				if x != 0 || y != 0 || z != 0 {
					pieces[index] = piece{vector{x, y, z}, axes}
					index++
				}
			}
		}
	}
	return pieces
}()

func (m move) rotate(v vector) vector {
	a, b := (m.Axis+1)%3, (m.Axis+2)%3
	v[a], v[b] = -m.Direction*v[b], m.Direction*v[a]
	return v
}

func (p *position) turn(m move) {
	for i := range p {
		item := &p[i]
		if item.Position[m.Axis] == m.Layer {
			item.Position = m.rotate(item.Position)
			for j, v := range item.Basis {
				item.Basis[j] = m.rotate(v)
			}
		}
	}
}

func (p position) grid() faceGrid {
	var grid faceGrid
	for i, item := range p {
		x, y, z := item.Position[0], item.Position[1], item.Position[2]
		for _, source := range faces {
			if home[i].Position[source.Axis] != source.Layer {
				continue
			}
			for side, target := range faces {
				if item.Basis[source.Axis][target.Axis]*source.Layer != target.Layer {
					continue
				}
				row, col := 1-y, 1+x
				switch target.Axis {
				case 0:
					col = 1 - z*target.Layer
				case 1:
					row = 1 + z*target.Layer
				case 2:
					col = 1 + x*target.Layer
				}
				grid[side][row][col] = source.Color
				break
			}
		}
	}
	return grid
}

func (p position) solved() bool {
	for _, face := range p.grid() {
		for _, row := range face {
			for _, color := range row {
				if color != face[1][1] {
					return false
				}
			}
		}
	}
	return true
}

func (p position) scramble() []move {
	var queue []move
	previous := -1
	for {
		for range 19 {
			var next move
			for {
				next = moves[rand.IntN(12)]
				if next.Axis != previous {
					break
				}
			}
			p.turn(next)
			queue = append(queue, next)
			previous = next.Axis
		}
		if !p.solved() {
			return queue
		}
	}
}

type animation struct {
	move
	Start     int64 `json:"start"`
	Duration  int64 `json:"duration"`
	mixing    bool
	end       time.Time
	committed bool
}

type game struct {
	screen, mode     string
	motion           bool
	pieces           position
	active           *animation
	queue            []move
	success          bool
	nextAt, deadline time.Time
	pausedAt         time.Time
	attackStart      time.Time
	attackElapsed    time.Duration
	count            int
	assisted         bool
	leaderboard      *leaderboard
	revision         int64
}

const challengeDuration = 5 * time.Minute

func newGame() game {
	return game{screen: "title", motion: true, pieces: home, revision: time.Now().UnixMilli()}
}

func (g *game) ready() bool {
	return g.screen == "game" && g.active == nil && g.nextAt.IsZero()
}

func (g *game) actions() []string {
	if g.screen == "title" {
		return titleActions
	}
	actions := []string{}
	if g.ready() {
		for _, m := range moves {
			actions = append(actions, m.Name)
		}
	}
	return actions
}

func (g *game) change(action string, now time.Time) bool {
	if action == "title" {
		motion, revision, board := g.motion, g.revision, g.leaderboard
		*g = newGame()
		g.motion, g.revision, g.leaderboard = motion, revision+1, board
		return true
	}
	if g.screen == "title" {
		switch action {
		case "settings", "leaderboard":
			g.screen = action
			return true
		case "free", "timed", "time_attack":
			g.screen, g.mode = "game", action
			g.mix(now)
			return true
		}
	}
	if action == "reset" && g.mode == "free" && g.ready() {
		g.mix(now)
		return true
	}
	return false
}

func (g *game) mix(now time.Time) {
	g.revision++
	g.success = false
	g.queue = g.pieces.scramble()
	g.advanceMix(now)
}

func (g *game) advanceMix(now time.Time) {
	if !g.motion {
		for _, next := range g.queue {
			g.pieces.turn(next)
		}
		g.queue = nil
	}
	if len(g.queue) > 0 {
		next := g.queue[0]
		g.queue = g.queue[1:]
		g.active = &animation{move: next, Start: now.UnixMilli(), Duration: 70, mixing: true, end: now.Add(70 * time.Millisecond)}
	} else if g.mode == "timed" && g.deadline.IsZero() {
		g.deadline = now.Add(challengeDuration)
	} else if g.mode == "time_attack" {
		g.attackStart = now.Add(3 * time.Second)
		g.nextAt = g.attackStart
	}
}

func (g *game) play(index int, now time.Time) bool {
	return g.startMove(index, now) != nil
}

func (g *game) startMove(index int, now time.Time) *animation {
	if !g.ready() || index < 0 || index >= len(moves) {
		return nil
	}
	g.revision++
	duration := 180 * time.Millisecond
	if !g.motion {
		duration = 0
	}
	active := &animation{move: moves[index], Start: now.UnixMilli(), Duration: duration.Milliseconds(), end: now.Add(duration)}
	g.active = active
	g.tick(now)
	return active
}

func (g *game) tick(now time.Time) {
	if g.screen != "game" {
		return
	}
	if !g.deadline.IsZero() && g.remaining(now) == 0 {
		g.screen = "result"
		g.revision++
		g.active, g.queue, g.nextAt = nil, nil, time.Time{}
		if g.leaderboard != nil {
			g.leaderboard.add(record{Solved: g.count, Assisted: g.assisted, RecordedAt: now})
		}
		return
	}
	if active := g.active; active != nil && (!g.motion || !now.Before(active.end)) {
		g.active = nil
		g.pieces.turn(active.move)
		active.committed = true
		if active.mixing {
			g.advanceMix(now)
		} else {
			g.success = g.pieces.solved()
			if g.success && g.mode == "timed" {
				g.count++
				g.pause(now)
				g.nextAt = now.Add(950 * time.Millisecond)
			} else if g.success && g.mode == "time_attack" {
				finished := now
				if active.end.Before(now) {
					finished = active.end
				}
				g.attackElapsed = max(0, finished.Sub(g.attackStart))
				g.screen = "result"
				g.count = 1
				if g.leaderboard != nil {
					g.leaderboard.add(record{Solved: 1, Mode: g.mode, ElapsedMS: g.attackElapsed.Milliseconds(), Assisted: g.assisted, RecordedAt: now})
				}
			}
		}
	}
	if !g.nextAt.IsZero() && !now.Before(g.nextAt) {
		g.nextAt = time.Time{}
		if g.mode == "timed" {
			g.resume(now)
			g.mix(now)
		}
	}
}

func (g *game) resume(now time.Time) {
	if !g.pausedAt.IsZero() {
		g.deadline = g.deadline.Add(now.Sub(g.pausedAt))
		g.pausedAt = time.Time{}
	}
}

func (g *game) pause(now time.Time) {
	if !g.deadline.IsZero() && g.pausedAt.IsZero() {
		g.pausedAt = now
	}
}

func (g *game) markAssisted() {
	if g.screen == "game" && (g.mode == "timed" || g.mode == "time_attack") {
		g.assisted = true
	}
}

func (g *game) cube() *faceGrid {
	if g.screen != "game" {
		return nil
	}
	grid := g.pieces.grid()
	return &grid
}

type cubeState struct {
	Scene        string    `json:"scene" jsonschema:"Legacy scene: title or game; use screen for the precise view"`
	Screen       string    `json:"screen" jsonschema:"Current view: title, settings, leaderboard, game, or result"`
	Mode         string    `json:"mode" jsonschema:"free, timed, or time_attack during a game; empty before starting"`
	Action       []string  `json:"action" jsonschema:"Available moves during play, or title actions on the title scene"`
	SceneActions []string  `json:"scene_actions" jsonschema:"Available change_scene actions for the current screen"`
	Cube         *faceGrid `json:"cube" jsonschema:"Current face colors as R,L,U,D,F,B arrays, null outside play"`
	Ready        bool      `json:"ready" jsonschema:"True when a move can be submitted"`
	Revision     int64     `json:"revision" jsonschema:"State version to send as expected_revision on the next move"`
	Success      bool      `json:"success" jsonschema:"Whether the current cube has been solved"`
	Motion       bool      `json:"motion"`
	Count        int       `json:"count" jsonschema:"Number solved in the timed challenge"`
	Assisted     bool      `json:"assisted" jsonschema:"This timed run used HTTP or MCP and belongs in the AI leaderboard"`
	RemainingMS  int64     `json:"remaining_ms" jsonschema:"Time left in milliseconds in the timed challenge, otherwise zero"`
	ElapsedMS    int64     `json:"elapsed_ms" jsonschema:"Elapsed milliseconds in time attack, frozen at success"`
	Facelets     string    `json:"facelets,omitempty" jsonschema:"54 row-major facelets in URFDLB order; letters are relative to current center colors"`
	Move         string    `json:"move,omitempty" jsonschema:"Move committed by this call, if any"`
}

func (g *game) state(now time.Time) cubeState {
	state := cubeState{
		Scene: "title", Screen: g.screen, Mode: g.mode, Action: g.actions(), Cube: g.cube(),
		Ready: g.ready(), Revision: g.revision, Success: g.success, Motion: g.motion, Count: g.count, Assisted: g.assisted,
	}
	if g.screen == "title" {
		state.SceneActions = titleActions
	} else {
		state.SceneActions = []string{"title"}
		if g.mode == "free" && state.Ready {
			state.SceneActions = append(state.SceneActions, "reset")
		}
	}
	if g.mode == "timed" {
		state.RemainingMS = g.remaining(now).Milliseconds()
	}
	if g.mode == "time_attack" {
		state.ElapsedMS = g.elapsed(now).Milliseconds()
	}
	if state.Cube != nil {
		state.Scene = "game"
		state.Facelets = state.Cube.facelets()
	}
	return state
}

func (grid faceGrid) facelets() string {
	const labels = "URFDLB"
	order := [...]int{2, 0, 4, 3, 1, 5}
	var center [6]byte
	for i, side := range order {
		center[grid[side][1][1]] = labels[i]
	}
	var result strings.Builder
	result.Grow(54)
	for _, side := range order {
		for _, row := range grid[side] {
			for _, color := range row {
				result.WriteByte(center[color])
			}
		}
	}
	return result.String()
}

func (g *game) elapsed(now time.Time) time.Duration {
	if g.screen == "result" {
		return g.attackElapsed
	}
	if g.attackStart.IsZero() {
		return 0
	}
	return max(0, now.Sub(g.attackStart))
}

func (g *game) remaining(now time.Time) time.Duration {
	if g.deadline.IsZero() {
		return challengeDuration
	}
	if !g.pausedAt.IsZero() {
		now = g.pausedAt
	}
	return max(0, g.deadline.Sub(now))
}

func (g *game) snapshot(now time.Time) map[string]any {
	remaining := g.remaining(now)
	return map[string]any{
		"screen": g.screen, "mode": g.mode, "motion": g.motion, "pieces": g.pieces,
		"active": g.active, "success": g.success, "count": g.count, "remaining": remaining.Milliseconds(),
		"actions": g.actions(), "now": now.UnixMilli(), "revision": g.revision,
	}
}
