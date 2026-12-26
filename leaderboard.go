package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type record struct {
	Solved            int       `json:"solved"`
	Assisted          bool      `json:"assisted"`
	RecordedAt        time.Time `json:"recorded_at"`
	Rank              int       `json:"rank,omitempty"`
	LegacyLastSolveMS int64     `json:"last_solve_ms,omitempty"`
}

type leaderboard struct {
	mu         sync.Mutex
	path       string
	records    []record
	err        error
	loadFailed bool
}

func loadLeaderboard(path string) *leaderboard {
	board := &leaderboard{path: path}
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &board.records)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		board.err = fmt.Errorf("read leaderboard: %w", err)
		board.loadFailed = true
	}
	return board
}

func (b *leaderboard) add(entry record) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.records = append(b.records, entry)
	if b.path == "" || b.loadFailed {
		return
	}
	b.err = b.save()
}

func (b *leaderboard) save() error {
	dir := filepath.Dir(b.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "leaderboard-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(b.records)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), b.path)
}

func (b *leaderboard) ranked() (human, ai []record, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	human, ai = []record{}, []record{}
	for _, entry := range b.records {
		entry.LegacyLastSolveMS = 0
		if entry.Assisted {
			ai = append(ai, entry)
		} else {
			human = append(human, entry)
		}
	}
	order := func(a, b record) int {
		return cmp.Compare(b.Solved, a.Solved)
	}
	for _, division := range [][]record{human, ai} {
		slices.SortStableFunc(division, order)
		rank := 1
		for i := range division {
			if i > 0 && division[i-1].Solved != division[i].Solved {
				rank = i + 1
			}
			division[i].Rank = rank
		}
	}
	return human, ai, b.err
}
