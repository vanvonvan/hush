package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vanvonvan/hush/internal/game"
)

func TestSaveAndOpen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "deep", "er", "x.json")
	s, err := Open(p)
	if err != nil || s.Volume != 0.8 {
		t.Fatal(err, s.Volume)
	}
	s.Muted = true
	s.Controls = map[string][]string{"low": {"Q", ""}}
	r := game.NewRun(5)
	r.Depth, r.Choose = 2, true
	r.Offer = [3]game.Gift{game.GiftLungs, game.GiftPouch, game.GiftArm}
	r.Gifts[game.GiftSoles] = 2
	s.Run = r
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	g, err := Open(p)
	if err != nil || !g.Muted || g.Controls["low"][0] != "Q" || g.Run == nil || g.Run.Depth != 2 ||
		g.Run.Gifts[game.GiftSoles] != 2 || g.Run.Seed != 5 || !g.Run.Choose || g.Run.Offer[2] != game.GiftArm {
		t.Fatalf("%v %+v", err, g.Data)
	}
	// A reopened run goes on.
	g.Run.Pick(1)
	if g.Run.Gifts[game.GiftPouch] != 1 || g.Run.Kit().MaxStones != 5 {
		t.Fatal("the saved run can't go on")
	}
	if a, b := r.Cave(), g.Run.Cave(); a.Start != b.Start {
		t.Fatal("the saved run's cave changed")
	}
}

func TestDamagedFileIsKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(p, []byte("{nope"), 0o644)
	s, err := Open(p)
	if err == nil || s.Volume != 0.8 {
		t.Fatal("no warning")
	}
	if raw, _ := os.ReadFile(p + ".damaged"); string(raw) != "{nope" {
		t.Fatal("the old file is gone")
	}
}

func TestNewerFileIsLeftAlone(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(p, []byte(`{"version":99}`), 0o644)
	s, err := Open(p)
	if err == nil {
		t.Fatal("no warning")
	}
	s.Save()
	if raw, _ := os.ReadFile(p); string(raw) != `{"version":99}` {
		t.Fatal("changed")
	}
}

func TestNonsenseIsMended(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	os.WriteFile(p, []byte(`{"version":1,"volume":7,"width":-4,"run":{"depth":77,"hp":2}}`), 0o644)
	s, err := Open(p)
	if err != nil || s.Volume != 0.8 || s.Width != 0 || s.Run != nil || s.Daily == nil {
		t.Fatalf("%v %+v", err, s.Data)
	}
	os.WriteFile(p, []byte(`{"version":1,"run":{"depth":1,"hp":2,"gifts":[9,0,0,0,0,0,0,0,0,0,0]}}`), 0o644)
	if s, _ = Open(p); s.Run != nil {
		t.Fatal("a run with impossible gifts was kept")
	}
}

func TestRecords(t *testing.T) {
	s := Fresh("")
	if !s.AddRun(Result{Score: 5}) || s.AddRun(Result{Score: 4}) || !s.AddRun(Result{Score: 9}) {
		t.Error("runs")
	}
	for i := range 20 {
		s.AddRun(Result{Score: i})
	}
	if len(s.Runs) != Keep || s.Runs[0].Score != 19 || s.Played != 23 {
		t.Error("the list", s.Runs)
	}
	for i := range 40 {
		s.AddDaily(fmt.Sprintf("2026-01-%02d", i), 4)
	}
	if !s.AddDaily("2026-01-39", 600) || s.AddDaily("2026-01-39", 6) {
		t.Error("daily best")
	}
	if len(s.Daily) != 31 || s.Daily["2026-01-39"] != 600 || s.Daily["2026-01-00"] != 0 {
		t.Error("daily", s.Daily)
	}
}

func TestPathCanBeMoved(t *testing.T) {
	t.Setenv("HUSH_DATA", "/somewhere")
	if p, _ := Path(); p != "/somewhere/hush.json" {
		t.Fatal(p)
	}
}
