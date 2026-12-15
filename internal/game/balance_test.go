package game

import (
	"fmt"
	"os"
	"testing"

	"github.com/vanvonvan/hush/internal/cave"
)

// TestBalance plays every depth with a careful bot and prints the results.
// Set HUSH_BALANCE=1 to run it.
func TestBalance(t *testing.T) {
	if os.Getenv("HUSH_BALANCE") == "" {
		t.Skip("set HUSH_BALANCE=1")
	}
	skill := 0.7
	if v := os.Getenv("HUSH_SKILL"); v != "" {
		fmt.Sscan(v, &skill)
	}
	Log = t.Logf
	defer func() { Log = nil }()
	only := -1
	if v := os.Getenv("HUSH_DEPTH"); v != "" {
		fmt.Sscan(v, &only)
		only-- // as the game counts them, from 1
	}
	for depth := range Depths {
		if only >= 0 && depth != only {
			continue
		}
		won := 0
		for seed := uint64(1); seed <= 4; seed++ {
			g := New(cave.Generate(seed*1000+uint64(depth), CaveSpec(depth)), depth, DefaultKit())
			r := PlayOut(g, NewBot(seed, skill), 400)
			if r.Won {
				won++
			}
			t.Logf("depth %d seed %d: won %v in %.0f s, hearts %d, hits %d, %s", depth, seed, r.Won, r.Seconds, r.Hearts, r.Hits, r.Cause)
		}
		t.Logf("depth %d: %d of 4", depth, won)
	}
}
