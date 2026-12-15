package game

import (
	"math"
	"testing"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/wave"
)

// arena is an open room w × h with rock round it and the given crystals.
// fill, if set, says which cells are rock or moss.
func arena(w, h int, fill func(x, y int) wave.Material, crystals ...cave.Crystal) *cave.Map {
	mat := make([]wave.Material, w*h)
	for y := range h {
		for x := range w {
			switch {
			case x < 3 || y < 3 || x >= w-3 || y >= h-3:
				mat[y*w+x] = wave.Rock
			case fill != nil:
				mat[y*w+x] = fill(x, y)
			}
		}
	}
	return cave.Build(w, h, mat, cave.P{X: 10, Y: float64(h) / 2}, cave.P{X: float64(w) - 10, Y: float64(h) / 2}, crystals)
}

// dive starts a game in m with only the given hunters, at the given places.
// It is a deep dive, so the hunters hear as keenly as they ever do.
func dive(m *cave.Map, hs ...*Hunter) *Game {
	g := New(m, 0, DefaultKit())
	g.Depth = Depths - 1
	g.Hunters = hs
	g.Pebbles = nil
	return g
}

func run(g *Game, ticks int, in func(t int) Input) {
	for t := range ticks {
		var i Input
		if in != nil {
			i = in(t)
		}
		g.Step(i)
	}
}

// sing holds note n for held ticks, then lets go.
func sing(n, held int) func(int) Input {
	return func(t int) Input {
		var in Input
		in.Sing[n] = t < held
		return in
	}
}

func at(x, y float64) cave.P { return cave.P{X: x, Y: y} }

func TestDrifterGoesToALoudNote(t *testing.T) {
	g := dive(arena(160, 80, nil), NewHunter(Drifter, at(120, 40)))
	h := g.Hunters[0]
	g.P.Pos = at(30, 40)
	run(g, 66, sing(wave.Low, 66))
	run(g, 60, nil)
	if h.State != Hunt && h.State != Listen {
		t.Fatalf("a drifter 90 cells off didn't hear a full low note: state %d, ear %.2g", h.State, h.Ear)
	}
	start := h.Pos.Dist(g.P.Pos)
	run(g, 120, nil)
	if d := h.Pos.Dist(g.P.Pos); d > start-15 {
		t.Fatalf("the drifter didn't come: %.0f cells off, was %.0f", d, start)
	}
}

func TestDrifterDoesNotHearCreeping(t *testing.T) {
	g := dive(arena(160, 80, nil), NewHunter(Drifter, at(60, 40)))
	h := g.Hunters[0]
	g.P.Pos = at(30, 40)
	ear := 0.0
	for tick := range 300 {
		h.Pos, h.State = at(60, 40), Wander
		g.Step(Input{MoveY: math.Sin(float64(tick) / 40), Creep: true})
		ear = math.Max(ear, h.Ear)
	}
	if ear > kinds[Drifter].hear {
		t.Fatalf("a drifter 30 cells off heard a creep: %.3g", ear)
	}
}

func TestDrifterHearsWalkingNearby(t *testing.T) {
	g := dive(arena(160, 80, nil), NewHunter(Drifter, at(45, 40)))
	h := g.Hunters[0]
	g.P.Pos = at(30, 35)
	heard := false
	for tick := range 200 {
		g.Step(Input{MoveY: math.Sin(float64(tick) / 30)})
		heard = heard || h.State == Hunt || h.State == Listen
	}
	if !heard {
		t.Fatal("a drifter 15 cells off didn't hear walking")
	}
}

// walled is an arena split by a wall with a gap at the top.
func walled(x, y int) wave.Material {
	if x >= 70 && x < 76 && y > 34 {
		return wave.Rock
	}
	return wave.Air
}

func TestHighNotesStayBehindWallsLowOnesDont(t *testing.T) {
	heard := func(note, held int) bool {
		g := dive(arena(160, 90, walled), NewHunter(Drifter, at(96, 52)))
		g.P.Pos = at(45, 70)
		run(g, held, sing(note, held))
		for range 120 {
			if s := g.Hunters[0].State; s == Wander {
				g.Hunters[0].Pos = at(96, 52) // keep it listening here
			}
			g.Step(Input{})
			if s := g.Hunters[0].State; s == Hunt || s == Listen {
				return true
			}
		}
		return false
	}
	if heard(wave.High, 1) {
		t.Fatal("a tapped high note was heard through a wall")
	}
	if !heard(wave.Low, 66) {
		t.Fatal("a full low note didn't get round the wall")
	}
}

func TestSleeperWakesToLowNotNearbyHigh(t *testing.T) {
	g := dive(arena(160, 80, nil), NewHunter(Sleeper, at(70, 40)))
	h := g.Hunters[0]
	g.P.Pos = at(52, 40)
	run(g, 1, sing(wave.High, 1))
	run(g, 120, nil)
	if h.State != Sleep {
		t.Fatalf("a tapped high note 18 cells off woke the sleeper (state %d)", h.State)
	}
	run(g, 66, sing(wave.Low, 66))
	run(g, 60, nil)
	if h.State == Sleep {
		t.Fatal("a full low note 18 cells off didn't wake the sleeper")
	}
	// It charges, then goes home to sleep again.
	g.P.Pos = at(150, 10)
	run(g, 60*25, nil)
	if h.State != Sleep || h.Pos.Dist(h.Home) > 3 {
		t.Fatalf("the sleeper didn't go back to sleep: state %d, %.0f from home", h.State, h.Pos.Dist(h.Home))
	}
}

func TestShriekerHearsYouInTheOpenNotInMoss(t *testing.T) {
	lunged := func(moss bool) bool {
		fill := func(x, y int) wave.Material {
			if moss && x > 20 && x < 44 && y > 28 && y < 52 {
				return wave.Moss
			}
			return wave.Air
		}
		g := dive(arena(160, 80, fill), NewHunter(Shrieker, at(80, 40)))
		h := g.Hunters[0]
		h.Home = at(80, 40)
		g.P.Pos = at(32, 40)
		for range 60 * 8 {
			g.Step(Input{})
			if h.State == Lunge {
				return true
			}
		}
		if h.Calls == 0 {
			t.Fatal("the shrieker never called")
		}
		return false
	}
	if !lunged(false) {
		t.Fatal("a shrieker didn't hear its call come back off a player in the open")
	}
	if lunged(true) {
		t.Fatal("a shrieker heard a player hiding in moss")
	}
}

func TestMimicSingsBackAndLuresOthers(t *testing.T) {
	g := dive(arena(200, 80, nil), NewHunter(Mimic, at(100, 40)), NewHunter(Drifter, at(170, 40)))
	g.P.Pos = at(60, 40)
	echoed := false
	for t := range 150 {
		var in Input
		in.Sing[wave.Mid] = t < 40
		g.Step(in)
		for _, e := range g.Events {
			echoed = echoed || e.Kind == Mimicked
		}
	}
	if !echoed {
		t.Fatal("the mimic didn't sing back")
	}
	d := g.Hunters[1]
	if d.State != Hunt && d.State != Listen && d.State != Search {
		t.Fatalf("the drifter didn't hear the mimic: state %d", d.State)
	}
	if d.Goal.Dist(at(100, 40)) > d.Goal.Dist(at(60, 40)) {
		t.Fatalf("the drifter went for the player (%v), not the louder, nearer mimic", d.Goal)
	}
}

func TestSkittersHearStepsNotCreeping(t *testing.T) {
	loudest := func(creep bool) float64 {
		g := dive(arena(160, 80, nil), NewHunter(Skitter, at(62, 40)))
		h := g.Hunters[0]
		g.P.Pos = at(30, 40)
		ear := 0.0
		for tick := range 240 {
			h.Pos, h.State = at(62, 40), Wander // keep it still, listening
			g.Step(Input{MoveY: math.Sin(float64(tick) / 30), Creep: creep})
			ear = math.Max(ear, h.Ear)
		}
		return ear
	}
	need := kinds[Skitter].hear
	if e := loudest(false); e < need {
		t.Fatalf("skitters 32 cells off heard walking at %.3g, need %.3g", e, need)
	}
	if e := loudest(true); e > need {
		t.Fatalf("skitters 32 cells off heard creeping at %.3g, need %.3g", e, need)
	}
}

func crystalAt(x, y float64, note int, heart bool) cave.Crystal {
	return cave.Crystal{At: at(x, y), Radius: 3, Note: note, Heart: heart}
}

func TestHeartWakesOnlyToItsNote(t *testing.T) {
	m := arena(120, 60, nil, crystalAt(60, 4, wave.Mid, true))
	for _, n := range []int{wave.Low, wave.High} {
		g := dive(m)
		g.P.Pos = at(60, 16)
		for range 6 {
			run(g, 80, sing(n, 66))
		}
		if g.Crystals[0].Charge > 0.05 {
			t.Fatalf("note %d stirred a middle heart to %.2f", n, g.Crystals[0].Charge)
		}
	}
	g := dive(m)
	g.P.Pos = at(60, 16)
	for range 6 {
		run(g, 80, sing(wave.Mid, 66))
	}
	if !g.Crystals[0].Awake {
		t.Fatalf("six full middle notes left the heart at %.2f", g.Crystals[0].Charge)
	}
}

func TestThreeHeartsOpenTheWayDown(t *testing.T) {
	m := arena(160, 60, nil, crystalAt(40, 4, wave.Low, true), crystalAt(80, 4, wave.Mid, true), crystalAt(120, 4, wave.High, true))
	g := dive(m)
	for n, x := range []float64{40, 80, 120} {
		g.P.Pos = at(x, 14)
		for range 8 {
			if g.Crystals[n].Awake {
				break
			}
			run(g, 80, sing(n, 66))
		}
	}
	if !g.Open || g.Hearts() != 3 {
		t.Fatalf("three hearts sung to: %d awake, open %v", g.Hearts(), g.Open)
	}
	if g.Over {
		t.Fatal("the dive ended before going down")
	}
	g.P.Pos = at(144, 30)
	run(g, 120, func(int) Input { return Input{MoveX: 1} })
	if !g.Over || !g.Won {
		t.Fatal("walking into the open way down didn't win the dive")
	}
}

func TestTheWayIsShutUntilTheHeartsWake(t *testing.T) {
	g := dive(arena(160, 60, nil))
	g.P.Pos = at(140, 30)
	run(g, 60, func(int) Input { return Input{MoveX: 1} })
	if g.Over {
		t.Fatal("went down with the way shut")
	}
}

func TestCaughtThreeTimesEndsTheDive(t *testing.T) {
	g := dive(arena(160, 60, nil), NewHunter(Drifter, at(30, 30)))
	g.P.Pos = at(30, 30)
	hits := 0
	for range 60 * 30 {
		h := g.Hunters[0]
		if h.State != Stunned {
			h.Pos = g.P.Pos // it keeps finding you
		}
		g.Step(Input{})
		for _, e := range g.Events {
			if e.Kind == Hurt {
				hits++
			}
		}
		if g.Over {
			break
		}
	}
	if !g.Over || g.Won || hits != 3 || g.P.HP != 0 || g.Cause != "Drifter" {
		t.Fatalf("over %v won %v after %d hits, HP %d, cause %q", g.Over, g.Won, hits, g.P.HP, g.Cause)
	}
}

func TestAHitGivesTimeToRun(t *testing.T) {
	g := dive(arena(160, 60, nil), NewHunter(Drifter, at(30, 30)))
	g.P.Pos = at(30, 30)
	g.Step(Input{})
	if g.P.HP != 2 {
		t.Fatalf("HP %d after a hit", g.P.HP)
	}
	g.Hunters[0].State = Hunt
	g.Hunters[0].Pos = g.P.Pos
	g.Step(Input{})
	if g.P.HP != 2 {
		t.Fatal("hurt twice at once")
	}
}

func TestStoneLandsAsADecoyAndCanBePickedUp(t *testing.T) {
	g := dive(arena(200, 80, nil), NewHunter(Drifter, at(120, 40)))
	g.P.Pos = at(40, 40)
	g.Step(Input{Throw: true, Aim: at(70, 40)})
	if g.P.Stones != 2 || len(g.Stones) != 1 {
		t.Fatalf("after a throw: %d stones in hand, %d flying", g.P.Stones, len(g.Stones))
	}
	clacked := false
	for range 120 {
		g.Step(Input{})
		for _, e := range g.Events {
			if e.Kind == Clack {
				clacked = true
				if e.At.Dist(at(70, 40)) > 3 {
					t.Fatalf("the stone landed at %v, aimed at 70,40", e.At)
				}
			}
		}
	}
	if !clacked || len(g.Pebbles) != 1 {
		t.Fatal("the stone didn't land")
	}
	h := g.Hunters[0]
	if h.Goal.Dist(at(70, 40)) > 15 {
		t.Fatalf("the drifter went to %v, not to the stone", h.Goal)
	}
	// Walk to the stone and pick it up.
	g.Hunters = nil
	for range 400 {
		d := g.Pebbles
		if len(d) == 0 {
			break
		}
		v := d[0].Sub(g.P.Pos).Unit()
		g.Step(Input{MoveX: v.X, MoveY: v.Y})
	}
	if g.P.Stones != 3 {
		t.Fatalf("picked up: %d stones", g.P.Stones)
	}
}

func TestNoThrowWithoutStones(t *testing.T) {
	g := dive(arena(100, 60, nil))
	g.P.Stones = 0
	g.Step(Input{Throw: true})
	if len(g.Stones) != 0 {
		t.Fatal("threw a stone it didn't have")
	}
}

func TestWallsStopThePlayer(t *testing.T) {
	g := dive(arena(100, 60, nil))
	g.P.Pos = at(20, 30)
	run(g, 300, func(int) Input { return Input{MoveX: -1} })
	if g.P.Pos.X < 3+g.P.Radius-0.01 {
		t.Fatalf("walked into the rock: %v", g.P.Pos)
	}
}

func TestCreepIsSlowerAndQuieter(t *testing.T) {
	g1, g2 := dive(arena(200, 60, nil)), dive(arena(200, 60, nil))
	run(g1, 120, func(int) Input { return Input{MoveX: 1} })
	run(g2, 120, func(int) Input { return Input{MoveX: 1, Creep: true} })
	if g2.P.Pos.X-10 > (g1.P.Pos.X-10)*0.6 {
		t.Fatalf("creeping went %.0f cells, walking %.0f", g2.P.Pos.X-10, g1.P.Pos.X-10)
	}
	if e1, e2 := g1.F.Energy(wave.Low), g2.F.Energy(wave.Low); e2 > e1*0.2 {
		t.Fatalf("creeping made %.3g of sound, walking %.3g", e2, e1)
	}
}

func TestLoudnessGrowsWithBreath(t *testing.T) {
	g := dive(arena(60, 60, nil))
	if a, b, c := g.Loudness(0.01), g.Loudness(0.5), g.Loudness(5); !(a < b && b < c && c == 1 && a >= 0.4) {
		t.Fatalf("loudness %v %v %v", a, b, c)
	}
}

// TestDoingNothingFails: standing still in the dark is not a way to win.
// The hunters smell you in the end, on every depth.
func TestDoingNothingFails(t *testing.T) {
	if testing.Short() {
		t.Skip("plays sixteen dives")
	}
	for depth := range Depths {
		for seed := uint64(1); seed <= 2; seed++ {
			g := New(cave.Generate(seed*31+uint64(depth), CaveSpec(depth)), depth, DefaultKit())
			for g.Time < 150 && g.P.HP == g.Kit.MaxHP {
				g.Step(Input{})
			}
			if g.P.HP == g.Kit.MaxHP {
				t.Errorf("depth %d seed %d: standing still was safe for two and a half minutes", depth, seed)
			} else {
				t.Logf("depth %d seed %d: found after %.0f s", depth, seed, g.Time)
			}
		}
	}
}

func TestEveryDiveIsSetUpFairly(t *testing.T) {
	for depth := range Depths {
		g := New(cave.Generate(uint64(depth)+5, CaveSpec(depth)), depth, DefaultKit())
		if len(g.Hunters) != len(Roster(depth)) {
			t.Fatalf("depth %d: %d hunters", depth, len(g.Hunters))
		}
		for _, h := range g.Hunters {
			if !g.fits(h.Pos, core(h.Radius)) {
				t.Fatalf("depth %d: a %s is in the rock", depth, KindName[h.Kind])
			}
			if h.Pos.Dist(g.P.Pos) < 40 {
				t.Fatalf("depth %d: a %s starts %.0f cells from the player", depth, KindName[h.Kind], h.Pos.Dist(g.P.Pos))
			}
		}
		if g.Hearts() != 0 || len(g.hearts()) != 3 {
			t.Fatalf("depth %d: hearts wrong", depth)
		}
	}
}

func TestSameSeedSameDive(t *testing.T) {
	play := func() cave.P {
		g := New(cave.Generate(9, CaveSpec(2)), 2, DefaultKit())
		run(g, 600, func(t int) Input {
			var in Input
			in.MoveX = math.Cos(float64(t) / 50)
			in.Sing[t/100%3] = t%100 < 30
			return in
		})
		return g.Hunters[0].Pos
	}
	if a, b := play(), play(); a != b {
		t.Fatalf("one seed played twice ended differently: %v, %v", a, b)
	}
}

func TestRunGoesDownAndOffersGifts(t *testing.T) {
	r := NewRun(5)
	if r.HP != 3 || r.Depth != 0 {
		t.Fatalf("a new run: HP %d depth %d", r.HP, r.Depth)
	}
	g := r.Start()
	g.Won, g.Over = true, true
	g.Time = 100
	g.P.HP = 2
	r.Finish(g, 1)
	if r.Depth != 1 || !r.Choose || r.HP != 3 || r.Score != DiveScore(0, 100, 1) {
		t.Fatalf("after a cleared dive: depth %d choose %v HP %d score %d", r.Depth, r.Choose, r.HP, r.Score)
	}
	seen := map[Gift]bool{}
	for _, o := range r.Offer {
		if seen[o] {
			t.Fatal("a gift offered twice")
		}
		seen[o] = true
	}
	first := r.Offer[0]
	r.Pick(0)
	if r.Choose || (first != GiftMend && r.Gifts[first] != 1) {
		t.Fatal("picking a gift didn't take")
	}
	r.Pick(1)
	if r.Gifts[r.Offer[1]] > 0 && r.Offer[1] != first {
		t.Fatal("picked a second gift")
	}
}

func TestRunEndsOnDeathAndWinsAtTheBottom(t *testing.T) {
	r := NewRun(5)
	g := r.Start()
	g.Over, g.Cause = true, "Drifter"
	g.P.HP = 0
	r.Finish(g, 3)
	if !r.Done || r.Won || r.Cause != "Drifter" {
		t.Fatal("dying didn't end the run")
	}
	r = NewRun(5)
	for range Depths {
		g := &Game{Won: true, Over: true, P: Player{HP: 3}}
		r.Finish(g, 0)
		if r.Choose {
			r.Pick(0)
		}
	}
	if !r.Done || !r.Won || r.Depth != Depths-1 {
		t.Fatalf("eight cleared dives: done %v won %v depth %d", r.Done, r.Won, r.Depth)
	}
}

func TestGiftsChangeTheKit(t *testing.T) {
	r := NewRun(1)
	base := r.Kit()
	for g := range NumGifts {
		r.Gifts[g] = 1
	}
	k := r.Kit()
	if !(k.Hush < base.Hush && k.Breath < base.Breath && k.MaxStones > base.MaxStones && k.MaxHP > base.MaxHP &&
		k.Throw > base.Throw && k.Glow > base.Glow && k.Scent < base.Scent && k.Rest > base.Rest && k.Sight > base.Sight && k.HeartGain > base.HeartGain) {
		t.Fatalf("gifts didn't all help: %+v vs %+v", k, base)
	}
}

func TestDailySeedIsTheSameAllDay(t *testing.T) {
	if DailySeed("2026-12-15") != DailySeed("2026-12-15") || DailySeed("2026-12-15") == DailySeed("2026-12-16") {
		t.Fatal("daily seeds wrong")
	}
	a, b := NewRun(DailySeed("2026-12-15")).Cave(), NewRun(DailySeed("2026-12-15")).Cave()
	if a.Start != b.Start || a.Exit != b.Exit {
		t.Fatal("the daily cave differs")
	}
}

func TestMendIsOfferedOnlyWhenHurt(t *testing.T) {
	for seed := uint64(1); seed < 40; seed++ {
		r := NewRun(seed)
		g := &Game{Won: true, Over: true, P: Player{HP: 3}}
		r.Finish(g, 0)
		for _, o := range r.Offer {
			if o == GiftMend {
				t.Fatal("mend offered at full health")
			}
		}
	}
}

func TestTheFirstCavesForgive(t *testing.T) {
	heard := func(depth int) bool {
		g := dive(arena(160, 80, nil), NewHunter(Drifter, at(45, 40)))
		g.Depth = depth
		h := g.Hunters[0]
		g.P.Pos = at(30, 35)
		heard := false
		for tick := range 200 {
			g.Step(Input{MoveY: math.Sin(float64(tick) / 30)})
			heard = heard || h.State == Hunt || h.State == Listen
		}
		return heard
	}
	if heard(0) || !heard(Depths-1) {
		t.Fatal("walking 15 cells off should be forgiven in the first cave and not in the last")
	}
}
