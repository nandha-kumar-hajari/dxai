package main

import (
	"testing"
	"time"
)

func TestWaitCountsFromTheFirstSighting(t *testing.T) {
	s, day := seenList{}, 24*time.Hour
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, step := range []struct {
		after  time.Duration
		newest string
		want   string
	}{{0, "a", ""}, {6 * day, "b", ""}, {7 * day, "b", "a"}, {12 * day, "b", "a"}, {13 * day, "c", "b"}, {30 * day, "c", "c"}} {
		if got, _ := s.add("r", step.newest, start.Add(step.after)); got != step.want {
			t.Errorf("after %v: got %q, want %q", step.after, got, step.want)
		}
	}
}
