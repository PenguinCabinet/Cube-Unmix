package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

type service struct {
	mu   sync.Mutex
	game game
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
		scene := "title"
		if s.game.screen == "game" {
			scene = "game"
		}
		writeJSON(w, 200, map[string]any{
			"scene": scene, "screen": s.game.screen, "mode": s.game.mode,
			"action": s.game.actions(), "cube": s.game.cube(),
		})
	})
	mux.HandleFunc("GET /cube", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.game.tick(time.Now())
		var actions []string
		if s.game.screen != "title" {
			actions = s.game.actions()
		}
		writeJSON(w, 200, map[string]any{"action": actions, "cube": s.game.cube()})
	})
	mux.HandleFunc("POST /cube", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Action *int }
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Action == nil || *body.Action < 0 || *body.Action >= len(moves) {
			writeError(w, 400, "Expected a valid numeric action index")
			return
		}
		s.mutate(w, func(g *game, now time.Time) bool { return g.play(*body.Action, now) })
	})
	mux.HandleFunc("POST /scene", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Action string }
		if decodeJSON(w, r, &body) {
			s.mutate(w, func(g *game, now time.Time) bool { return g.change(body.Action, now) })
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
		s.mutate(w, func(g *game, now time.Time) bool {
			g.motion = *body.Motion
			g.tick(now)
			return true
		})
	})
	return mux
}

func (s *service) mutate(w http.ResponseWriter, action func(*game, time.Time) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.game.tick(now)
	if !action(&s.game, now) {
		writeError(w, http.StatusConflict, "Action unavailable")
		return
	}
	writeJSON(w, 200, s.game.snapshot(now))
}
