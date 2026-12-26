package main

import (
	"math/rand/v2"
	"time"
)

type vector [3]int

var axes = [3]vector{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
var titleActions = []string{"free", "timed", "settings"}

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
	Start    int64 `json:"start"`
	Duration int64 `json:"duration"`
	mixing   bool
	end      time.Time
}

type game struct {
	screen, mode     string
	motion           bool
	pieces           position
	active           *animation
	queue            []move
	success          bool
	nextAt, deadline time.Time
	count            int
	revision         int
}

const challengeDuration = 5 * time.Minute

func newGame() game { return game{screen: "title", motion: true, pieces: home} }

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
		motion, revision := g.motion, g.revision
		*g = newGame()
		g.motion, g.revision = motion, revision+1
		return true
	}
	if g.screen == "title" {
		switch action {
		case "settings":
			g.screen = "settings"
			return true
		case "free", "timed":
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
		g.active = &animation{next, now.UnixMilli(), 70, true, now.Add(70 * time.Millisecond)}
	} else if g.mode == "timed" && g.deadline.IsZero() {
		g.deadline = now.Add(challengeDuration)
	}
}

func (g *game) play(index int, now time.Time) bool {
	if !g.ready() || index < 0 || index >= len(moves) {
		return false
	}
	g.revision++
	duration := 180 * time.Millisecond
	if !g.motion {
		duration = 0
	}
	g.active = &animation{moves[index], now.UnixMilli(), duration.Milliseconds(), false, now.Add(duration)}
	g.tick(now)
	return true
}

func (g *game) tick(now time.Time) {
	if g.screen != "game" {
		return
	}
	expired := !g.deadline.IsZero() && !now.Before(g.deadline)
	if active := g.active; active != nil && (!g.motion || !now.Before(active.end)) &&
		(!expired || (!active.mixing && active.end.Before(g.deadline))) {
		g.active = nil
		g.pieces.turn(active.move)
		if active.mixing {
			g.advanceMix(now)
		} else {
			g.success = g.pieces.solved()
			if g.success && g.mode == "timed" {
				g.count++
				g.nextAt = now.Add(950 * time.Millisecond)
			}
		}
	}
	if expired {
		g.screen = "result"
		g.active, g.queue, g.nextAt = nil, nil, time.Time{}
		return
	}
	if !g.nextAt.IsZero() && !now.Before(g.nextAt) {
		g.nextAt = time.Time{}
		g.mix(now)
	}
}

func (g *game) cube() *faceGrid {
	if g.screen != "game" {
		return nil
	}
	grid := g.pieces.grid()
	return &grid
}

func (g *game) snapshot(now time.Time) map[string]any {
	remaining := challengeDuration
	if !g.deadline.IsZero() {
		remaining = max(0, g.deadline.Sub(now))
	}
	return map[string]any{
		"screen": g.screen, "mode": g.mode, "motion": g.motion, "pieces": g.pieces,
		"active": g.active, "success": g.success, "count": g.count, "remaining": remaining.Milliseconds(),
		"actions": g.actions(), "now": now.UnixMilli(), "revision": g.revision,
	}
}
