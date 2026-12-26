package main

import (
	"testing"
	"time"
)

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
	}
	if !g.success || g.count != 1 || g.ready() {
		t.Fatal("solving did not score exactly once and pause before the next round")
	}
	g.tick(g.nextAt)
	if g.active == nil || !g.active.mixing {
		t.Fatal("next timed scramble did not start")
	}
	g.tick(g.deadline)
	if g.screen != "result" || g.count != 1 || g.ready() {
		t.Fatal("time limit did not end the round with the correct score")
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
