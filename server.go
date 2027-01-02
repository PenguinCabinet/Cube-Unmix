package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type service struct {
	mu   sync.Mutex
	game game
}

func (s *service) runClock(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			s.game.tick(time.Now())
			s.mu.Unlock()
		}
	}
}

type moveRequest struct {
	Action           *int   `json:"action,omitempty" jsonschema:"Legacy zero-based move index from action; supply either action or move"`
	Move             string `json:"move,omitempty" jsonschema:"One quarter turn: R L U D F B M E S, optionally followed by an apostrophe for inverse"`
	ExpectedRevision *int64 `json:"expected_revision,omitempty" jsonschema:"Revision from get_cube or the preceding move; reuse it if delivery is uncertain to prevent a duplicate turn"`
}

func (m moveRequest) index() (int, bool) {
	if m.Action != nil {
		index := *m.Action
		return index, m.Move == "" && index >= 0 && index < len(moves)
	}
	for i, move := range moves {
		if move.Name == m.Move {
			return i, true
		}
	}
	return 0, false
}

func address() (string, error) {
	port := os.Getenv("CUBE_UNMIX_PORT")
	if port == "" {
		port = "38473"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", fmt.Errorf("invalid CUBE_UNMIX_PORT: %q", port)
	}
	return net.JoinHostPort("127.0.0.1", port), nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeConflict(w http.ResponseWriter, code, message string, state cubeState) {
	writeJSON(w, http.StatusConflict, map[string]any{"code": code, "error": message, "state": state})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Use application/json")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	err = decoder.Decode(into)
	if err == nil {
		if extra := decoder.Decode(new(any)); extra != io.EOF {
			err = errors.New("expected one JSON object")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
		} else {
			writeError(w, http.StatusBadRequest, "Invalid JSON body")
		}
		return false
	}
	return true
}

func (s *service) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /scene", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.game.tick(time.Now())
		writeJSON(w, 200, s.game.state(time.Now()))
	})
	mux.HandleFunc("GET /cube", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("wait") == "true" {
			s.waitFor(w, r, func(g *game) bool { return g.screen != "game" || g.ready() })
			return
		}
		s.mu.Lock()
		now := time.Now()
		s.game.tick(now)
		state := s.game.state(now)
		s.mu.Unlock()
		if state.Screen == "title" {
			state.Action = nil
		}
		writeJSON(w, 200, state)
	})
	mux.HandleFunc("POST /cube", func(w http.ResponseWriter, r *http.Request) {
		var body moveRequest
		if !decodeJSON(w, r, &body) {
			return
		}
		index, valid := body.index()
		if !valid || (body.ExpectedRevision != nil && *body.ExpectedRevision < 0) {
			writeError(w, 400, "Supply exactly one valid move name or action index (0–17), and a nonnegative expected_revision if supplied")
			return
		}
		s.moveCube(w, r, body, index)
	})
	mux.HandleFunc("POST /scene", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Action string }
		if decodeJSON(w, r, &body) {
			s.mutate(w, r, func(g *game, now time.Time) bool { return g.change(body.Action, now) })
		}
	})
	mux.HandleFunc("POST /settings", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Motion *bool }
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Motion == nil {
			writeError(w, 400, "Expected boolean motion")
			return
		}
		s.mutate(w, r, func(g *game, now time.Time) bool {
			g.motion = *body.Motion
			g.tick(now)
			return true
		})
	})
	mux.HandleFunc("GET /leaderboard", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		board := s.game.leaderboard
		s.mu.Unlock()
		human, ai := []record{}, []record{}
		if board != nil {
			human, ai, _ = board.rankedMode(r.URL.Query().Get("mode"))
		}
		writeJSON(w, 200, map[string][]record{"human": human, "ai": ai})
	})
	router := http.NewServeMux()
	router.Handle("/mcp/v1/", http.StripPrefix("/mcp/v1", mux))
	router.Handle("/", mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/mcp/v1") {
		case "/scene", "/cube", "/settings", "/leaderboard":
			s.mu.Lock()
			s.game.tick(time.Now())
			s.game.markAssisted()
			s.mu.Unlock()
		}
		router.ServeHTTP(w, r)
	})
}

func (s *service) mutate(w http.ResponseWriter, r *http.Request, action func(*game, time.Time) bool) {
	s.mu.Lock()
	now := time.Now()
	s.game.tick(now)
	if !action(&s.game, now) {
		state := s.game.state(now)
		s.mu.Unlock()
		writeConflict(w, "scene_action_unavailable", "This action is unavailable on the current screen. Check get_scene before retrying.", state)
		return
	}
	s.game.markAssisted()
	if r.URL.Query().Get("wait") == "true" {
		s.mu.Unlock()
		s.waitFor(w, r, func(g *game) bool { return g.screen != "game" || g.ready() })
		return
	}
	if r.URL.Query().Get("state") == "true" {
		state := s.game.state(now)
		s.mu.Unlock()
		writeJSON(w, 200, state)
		return
	}
	writeJSON(w, 200, s.game.snapshot(now))
	s.mu.Unlock()
}

func (s *service) moveCube(w http.ResponseWriter, r *http.Request, body moveRequest, index int) {
	s.mu.Lock()
	now := time.Now()
	s.game.tick(now)
	if body.ExpectedRevision != nil && *body.ExpectedRevision != s.game.revision {
		state := s.game.state(now)
		s.mu.Unlock()
		writeConflict(w, "stale_revision", "Board changed. Read get_cube and replan from the current state; no move was applied by this call.", state)
		return
	}
	active := s.game.startMove(index, now)
	if active == nil {
		state := s.game.state(now)
		s.mu.Unlock()
		writeConflict(w, "cube_not_ready", "No move was applied. Call get_cube to wait for readiness, or change_scene to start a game.", state)
		return
	}
	revision := s.game.revision
	if r.URL.Query().Get("wait") != "true" {
		writeJSON(w, 200, s.game.snapshot(now))
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	var committed bool
	state, err := s.await(r.Context(), func(g *game) bool {
		committed = active.committed
		return g.active != active
	})
	if err != nil {
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{
			"code": "move_outcome_unknown", "error": "Wait interrupted. Read get_cube before retrying; the move may have been applied.",
		})
		return
	}
	if !committed {
		writeConflict(w, "move_interrupted", "The screen changed or time expired before this move committed. Check the current state.", state)
		return
	}
	state.Move = active.Name
	if state.Revision != revision {
		writeConflict(w, "move_committed_state_changed", "This move committed, but the game changed again. Do not replay it; replan from the current state.", state)
		return
	}
	writeJSON(w, 200, state)
}

func (s *service) waitFor(w http.ResponseWriter, r *http.Request, done func(*game) bool) {
	state, err := s.await(r.Context(), done)
	if err != nil {
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{
			"code": "not_ready_in_time", "error": "The wait ended before the cube was ready. Read get_scene to check the current state.",
		})
		return
	}
	if r.URL.Path == "/cube" && state.Screen == "title" {
		state.Action = nil
	}
	writeJSON(w, 200, state)
}

func (s *service) await(ctx context.Context, done func(*game) bool) (cubeState, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	ticker := time.NewTicker(15 * time.Millisecond)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		now := time.Now()
		s.game.tick(now)
		if done(&s.game) {
			state := s.game.state(now)
			s.mu.Unlock()
			return state, nil
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return cubeState{}, ctx.Err()
		case <-ticker.C:
		}
	}
}
