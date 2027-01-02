package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIntersectCubeIncludesSeams(t *testing.T) {
	direction := point{0, 0, -1}
	for _, test := range []struct {
		x    float64
		want vector
	}{
		{x: .49, want: vector{0, 0, 1}},
		{x: .50, want: vector{1, 0, 1}},
		{x: 1.49, want: vector{1, 0, 1}},
	} {
		hit := intersectCube(point{test.x, 0, 8}, direction, 0)
		if hit == nil || hit.layer != test.want || hit.normal != (point{0, 0, 1}) {
			t.Errorf("x = %v: expected front-face layer %v, got %+v", test.x, test.want, hit)
		}
	}
	if hit := intersectCube(point{1.51, 0, 8}, direction, 0); hit != nil {
		t.Errorf("background drag should miss the cube, got %+v", hit)
	}
}

func TestTimedRound(t *testing.T) {
	g := newGame()
	now := time.Unix(100, 0)
	g.change("timed", now)
	if !g.deadline.IsZero() || g.ready() {
		t.Fatal("countdown or input started during the opening scramble")
	}
	scramble := append([]move{g.active.move}, g.queue...)
	for g.active != nil {
		now = now.Add(70 * time.Millisecond)
		g.tick(now)
	}
	if g.deadline.Sub(now) != challengeDuration || !g.ready() {
		t.Fatal("countdown did not start when the cube became playable")
	}
	for i := len(scramble) - 1; i >= 0; i-- {
		now = now.Add(200 * time.Millisecond)
		remaining := g.remaining(now)
		original := scramble[i]
		for index, inverse := range moves {
			if inverse.Axis == original.Axis && inverse.Layer == original.Layer && inverse.Direction == -original.Direction {
				if !g.play(index, now) || g.play(index, now) {
					t.Fatal("turn was rejected or a second turn was accepted during animation")
				}
				break
			}
		}
		now = now.Add(180 * time.Millisecond)
		g.tick(now)
		if g.remaining(now) != remaining-180*time.Millisecond {
			t.Fatal("turn animation did not count toward the time limit")
		}
	}
	if !g.success || g.count != 1 || g.ready() {
		t.Fatal("solving did not score exactly once and pause before the next round")
	}
	frozen := g.remaining(now)
	now = g.nextAt
	g.tick(now)
	if g.active == nil || !g.active.mixing {
		t.Fatal("next timed scramble did not start")
	}
	if g.remaining(now) != frozen {
		t.Fatal("success display consumed time")
	}
	for g.active != nil {
		now = now.Add(70 * time.Millisecond)
		g.tick(now)
		frozen -= 70 * time.Millisecond
	}
	if g.remaining(now) != frozen {
		t.Fatal("next scramble did not count toward the time limit")
	}
	g.tick(g.deadline)
	if g.screen != "result" || g.count != 1 || g.ready() {
		t.Fatal("time limit did not end the round with the correct score")
	}
}

func TestLeaderboardCategoriesAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leaderboard.json")
	board := loadLeaderboard(path)
	s := &service{game: newGame()}
	s.game.leaderboard = board
	for index, assisted := range []bool{false, true} {
		now := time.Now()
		s.game.change("title", now)
		s.game.motion = false
		s.game.change("timed", now)
		if assisted {
			read := httptest.NewRequest(http.MethodGet, "/mcp/v1/cube", nil)
			s.handler().ServeHTTP(httptest.NewRecorder(), read)
		}
		s.game.count = index + 1
		s.game.tick(s.game.deadline)
		s.game.tick(s.game.deadline.Add(time.Second))
	}
	board.add(record{Solved: 2, LegacyLastSolveMS: 15_000, RecordedAt: time.Now()})
	board.add(record{Solved: 2, LegacyLastSolveMS: 13_000, RecordedAt: time.Now()})
	human, ai, err := loadLeaderboard(path).ranked()
	if err != nil || len(human) != 3 || len(ai) != 1 {
		t.Fatalf("unexpected persisted divisions: human=%v ai=%v err=%v", human, ai, err)
	}
	if human[0].Solved != 2 || human[0].Rank != 1 || human[1].Solved != 2 || human[1].Rank != 1 ||
		human[2].Solved != 1 || human[2].Rank != 3 || ai[0].Solved != 2 || ai[0].Rank != 1 ||
		human[0].LegacyLastSolveMS != 0 || human[1].LegacyLastSolveMS != 0 {
		t.Fatalf("wrong rank order: human=%v ai=%v", human, ai)
	}
}

func TestHTTPTimedStartIsAssisted(t *testing.T) {
	s := &service{game: newGame()}
	s.game.motion = false
	request := httptest.NewRequest(http.MethodPost, "/scene", strings.NewReader(`{"action":"timed"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	s.handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !s.game.assisted {
		t.Fatalf("timed round started via HTTP must be in the AI division: status=%d", response.Code)
	}
}

func TestTimeAttack(t *testing.T) {
	g := newGame()
	g.leaderboard = loadLeaderboard(filepath.Join(t.TempDir(), "records.json"))
	now := time.Unix(100, 0)
	g.change("time_attack", now)
	if g.ready() || !g.attackStart.IsZero() {
		t.Fatal("countdown must follow the scramble")
	}
	for g.active != nil {
		now = g.active.end
		g.tick(now)
	}
	start := now.Add(3 * time.Second)
	if g.attackStart != start || g.play(0, start.Add(-time.Millisecond)) {
		t.Fatal("input was accepted during the countdown")
	}
	g.markAssisted()
	g.tick(start)
	g.pieces = home
	g.pieces.turn(moves[0])
	if !g.play(1, start.Add(time.Second)) {
		t.Fatal("input was blocked after the countdown")
	}
	g.tick(start.Add(1250 * time.Millisecond))
	if g.screen != "result" || g.elapsed(start.Add(time.Hour)) != 1180*time.Millisecond {
		t.Fatal("the stopwatch did not stop at the end of the final rotation")
	}
	_, ai, err := g.leaderboard.rankedMode("time_attack")
	if err != nil || len(ai) != 1 || ai[0].ElapsedMS != 1180 {
		t.Fatalf("time attack record missing from AI division: %v, %v", ai, err)
	}
	human, ai, _ := g.leaderboard.ranked()
	if len(human)+len(ai) != 0 {
		t.Fatal("time attack record leaked into the five-minute ranking")
	}
}

func TestInstantMovesAndReset(t *testing.T) {
	g := newGame()
	g.motion = false
	now := time.Unix(100, 0)
	g.change("free", now)
	before := g.pieces
	for i := 0; i < len(moves); i += 2 {
		if !g.play(i, now) || !g.play(i+1, now) || g.pieces != before {
			t.Fatalf("%s and its inverse did not return to the same state", moves[i].Name)
		}
	}
	if !g.change("reset", now) || !g.ready() || g.pieces.solved() {
		t.Fatal("instant reset did not produce a playable scramble")
	}
}
