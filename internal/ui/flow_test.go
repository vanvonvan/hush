package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/store"
)

func testFlow() *flow {
	st := store.Fresh("")
	st.SeenHelp = true
	return newFlow(st, func() time.Time { return time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC) }, func() uint64 { return 7 })
}

var idle = Keys{Focused: true}

func (f *flow) press(k Keys) {
	k.Focused = true
	f.update(k)
	for range 50 {
		if f.screen == scPlay {
			break
		}
		f.update(idle)
	}
}

func (f *flow) pick(t *testing.T, label string) {
	t.Helper()
	for f.ticks <= 46 && f.screen != scPlay {
		f.update(idle)
	}
	for i, e := range f.entries() {
		if e.label == label {
			f.sel = i
			f.press(Keys{Confirm: true})
			return
		}
	}
	t.Fatalf("no %q on screen %d", label, f.screen)
}

func TestFirstDiveShowsHelp(t *testing.T) {
	f := testFlow()
	f.st.SeenHelp = false
	f.pick(t, "New run")
	f.pick(t, "Go down")
	if f.screen != scHelp {
		t.Fatalf("screen %d", f.screen)
	}
	at := f.g.Time
	f.press(Keys{Confirm: true})
	if f.screen != scPlay || f.g.Time != at {
		t.Fatalf("screen %d, the dive ran behind the help", f.screen)
	}
	f.home()
	f.startDive()
	if f.screen != scPlay {
		t.Fatal("help twice")
	}
}

func TestPauseHoldsTheDive(t *testing.T) {
	f := testFlow()
	f.pick(t, "New run")
	f.pick(t, "Go down")
	for range 100 {
		f.update(idle)
	}
	f.update(Keys{Back: true, Focused: true})
	if f.screen != scPause {
		t.Fatal("not paused")
	}
	at := f.g.Time
	for range 100 {
		f.update(idle)
	}
	if f.g.Time != at {
		t.Fatal("time passed")
	}
	f.pick(t, "Settings")
	f.press(Keys{Back: true})
	if f.screen != scPause {
		t.Fatal("settings didn't go back to the pause")
	}
	f.pick(t, "Carry on")
	if f.screen != scPlay {
		t.Fatal("didn't carry on")
	}
	// Losing focus pauses.
	f.update(Keys{})
	if f.screen != scPause {
		t.Fatal("losing focus didn't pause")
	}
}

func TestAClearedDiveGivesAGiftAndGoesDeeper(t *testing.T) {
	f := testFlow()
	f.pick(t, "New run")
	f.pick(t, "Go down")
	f.g.Won, f.g.Over = true, true
	for range 200 {
		f.update(idle)
		if f.screen != scPlay {
			break
		}
	}
	if f.screen != scCleared {
		t.Fatalf("screen %d", f.screen)
	}
	f.pick(t, "Choose a gift")
	if f.screen != scGifts || !f.st.Run.Choose {
		t.Fatal("no gift to choose, or not saved as choosing")
	}
	gift := f.run.Offer[2]
	f.press(Keys{Number: 3})
	if f.screen != scBrief || (gift != game.GiftMend && f.run.Gifts[gift] != 1) || f.run.Depth != 1 {
		t.Fatalf("after choosing: screen %d depth %d", f.screen, f.run.Depth)
	}
	if f.st.Run == nil || f.st.Run.Depth != 1 || f.st.Run.Choose {
		t.Fatal("the run wasn't saved")
	}
}

func TestCaughtForGoodEndsTheRunAndRecordsIt(t *testing.T) {
	f := testFlow()
	f.pick(t, "New run")
	f.pick(t, "Go down")
	f.g.Over, f.g.Cause = true, "Drifter"
	f.g.P.HP = 0
	for range 200 {
		f.update(idle)
		if f.screen != scPlay {
			break
		}
	}
	if f.screen != scCaught {
		t.Fatalf("screen %d", f.screen)
	}
	f.pick(t, "Go on")
	if f.screen != scEnd || f.st.Run != nil || len(f.st.Runs) != 1 || f.st.Played != 1 {
		t.Fatalf("screen %d, run kept %v, runs %v", f.screen, f.st.Run != nil, f.st.Runs)
	}
}

func TestARunCanBeLeftAndTakenUpAgain(t *testing.T) {
	dir := t.TempDir()
	st, _ := store.Open(filepath.Join(dir, "hush.json"))
	f := newFlow(st, time.Now, func() uint64 { return 7 })
	f.pick(t, "New run")
	f.run.Depth = 3
	f.keepRun()
	f.pick(t, "Save and leave")
	st2, _ := store.Open(filepath.Join(dir, "hush.json"))
	f2 := newFlow(st2, time.Now, func() uint64 { return 9 })
	if f2.entries()[0].label != "Go on" {
		t.Fatal("no way to go on")
	}
	f2.pick(t, "Go on")
	if f2.screen != scBrief || f2.run.Depth != 3 || f2.run.Seed != 7 {
		t.Fatalf("screen %d depth %d", f2.screen, f2.run.Depth)
	}
}

func TestTodaysCavesAreTheSameAndRecorded(t *testing.T) {
	a, b := testFlow(), testFlow()
	b.seed = func() uint64 { return 99 }
	a.pick(t, "Today's caves")
	b.pick(t, "Today's caves")
	if a.run.Seed != b.run.Seed || a.run.Daily != "2026-12-15" {
		t.Fatal("today's caves differ")
	}
	a.pick(t, "Go down")
	a.g.Over = true
	a.g.P.HP = 0
	for range 200 {
		a.update(idle)
	}
	if _, ok := a.st.Daily["2026-12-15"]; !ok {
		t.Fatal("today's run not recorded")
	}
}

func TestPracticeKeepsNothing(t *testing.T) {
	f := testFlow()
	f.pick(t, "Practice")
	f.pick(t, "Depth 5")
	if f.screen != scPlay || f.g.Depth != 4 {
		t.Fatal("practice didn't start at depth 5")
	}
	f.g.Over = true
	f.g.P.HP = 0
	for range 200 {
		f.update(idle)
	}
	if f.screen != scCaught || len(f.st.Runs) != 0 || f.st.Run != nil {
		t.Fatal("practice was kept")
	}
	f.pick(t, "Try again")
	if f.screen != scPlay {
		t.Fatal("no retry")
	}
}

func TestGivingUpEndsTheRun(t *testing.T) {
	f := testFlow()
	f.pick(t, "New run")
	f.pick(t, "Go down")
	f.update(Keys{Back: true, Focused: true})
	f.pick(t, "Give up the run")
	if f.screen != scEnd || f.st.Run != nil || len(f.st.Runs) != 1 {
		t.Fatal("giving up didn't end the run")
	}
}

func TestControlsCanBeChangedAndPutBack(t *testing.T) {
	f := testFlow()
	f.pick(t, "Settings")
	f.pick(t, "Controls")
	// The first slot of "Sing low".
	f.sel = int(actLow) * 2
	f.press(Keys{Confirm: true})
	if f.capture < 0 {
		t.Fatal("not waiting for a key")
	}
	f.press(Keys{Pressed: []string{"U"}})
	if f.binds[actLow][0] != "U" || f.st.Controls["low"][0] != "U" {
		t.Fatal("not changed or not saved")
	}
	// Taking a key another action has swaps them.
	f.sel = int(actLow) * 2
	f.press(Keys{Confirm: true})
	f.press(Keys{Pressed: []string{"K"}})
	if f.binds[actLow][0] != "K" || f.binds[actMid][0] != "U" {
		t.Fatalf("no swap: %v", f.binds)
	}
	// Reserved keys can't be taken.
	f.sel = int(actHigh) * 2
	f.press(Keys{Confirm: true})
	f.press(Keys{Pressed: []string{"P"}})
	if f.binds[actHigh][0] == "P" {
		t.Fatal("took a reserved key")
	}
	f.press(Keys{Pressed: []string{"Escape"}})
	f.pick(t, "Put back the usual keys")
	if f.binds != defaultBinds() {
		t.Fatal("not put back")
	}
}

func TestTheHelpShowsThePlayersKeys(t *testing.T) {
	f := testFlow()
	f.binds.set(actLow, 0, "Q")
	f.binds.set(actThrow, 0, "F")
	f.binds.set(actThrow, 1, "")
	f.g = nil
	f.pick(t, "New run")
	f.pick(t, "Go down")
	f.g.Time = 7.5
	f.told = map[string]bool{}
	f.teach()
	found := false
	for _, t := range f.toasts {
		found = found || strings.Contains(t.text, "Hold Q")
	}
	if !found {
		t.Fatalf("the lesson doesn't use the player's key: %+v", f.toasts)
	}
}

func TestMuteAndVolume(t *testing.T) {
	f := testFlow()
	f.update(Keys{Mute: true, Focused: true})
	if f.volume() != 0 {
		t.Fatal("not muted")
	}
	f.pick(t, "Settings")
	f.press(Keys{Right: true})
	if f.st.Muted || f.volume() != 0.9 {
		t.Fatalf("volume %v", f.volume())
	}
}

func TestEveryDepthSaysWhatLivesThere(t *testing.T) {
	for d := range game.Depths {
		if n := depthNote(d); len(n) < 5 {
			t.Fatalf("depth %d: %q", d, n)
		}
	}
	if k, ok := newAt(0); !ok || k != game.Drifter {
		t.Fatal("the first cave should bring drifters")
	}
}
