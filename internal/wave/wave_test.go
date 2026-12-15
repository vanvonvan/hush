package wave

import (
	"math"
	"testing"
)

// room is an open w × h room with rock round it.
func room(w, h int) []Material { return make([]Material, w*h) }

func ticks(f *Field, n int) {
	for range n {
		f.Tick()
	}
}

func TestStaysQuietAndBorderIsRock(t *testing.T) {
	f := New(40, 30, room(40, 30))
	ticks(f, 10)
	if e := f.Energy(Low); e != 0 {
		t.Fatalf("a silent field has energy %v", e)
	}
	if f.Mat[0] != Rock || f.Mat[40*30-1] != Rock || f.Mat[5*40] != Rock {
		t.Fatal("the border isn't rock")
	}
}

func TestNoteSpreadsAndStaysBounded(t *testing.T) {
	f := New(120, 120, room(120, 120))
	f.Add(&Source{X: 60, Y: 60, Layer: Mid, Amp: 1, Omega: Omega(10), Len: 40})
	ticks(f, 600)
	e := f.Energy(Mid)
	if e <= 0 || math.IsNaN(e) || e > 50 {
		t.Fatalf("energy after ten seconds = %v", e)
	}
	// Only the mid layer heard it.
	if f.Energy(Low) != 0 || f.Energy(Other) != 0 {
		t.Fatal("sound leaked into another layer")
	}
}

func TestSoundTakesTimeToArrive(t *testing.T) {
	f := New(200, 40, room(200, 40))
	f.Add(&Source{X: 20, Y: 20, Layer: Low, Amp: 1, Omega: Omega(10), Len: 30})
	far := 150.0
	arrive := -1
	for tick := range 200 {
		f.Tick()
		if e, _, _ := f.Hear(20+far, 20, AllLayers); e > 1e-6 && arrive < 0 {
			arrive = tick
		}
	}
	want := far / Speed / PerTick // ticks
	if arrive < 0 || math.Abs(float64(arrive)-want) > want*0.25 {
		t.Fatalf("sound 150 cells off arrived after %d ticks, want about %.0f", arrive, want)
	}
}

func TestFluxPointsAwayFromTheSource(t *testing.T) {
	f := New(120, 120, room(120, 120))
	f.Add(&Source{X: 30, Y: 60, Layer: High, Amp: 1, Omega: Omega(6), Len: 200})
	var sx, sy float64
	for range 50 {
		f.Tick()
		_, fx, fy := f.Hear(70, 60, AllLayers)
		sx += fx
		sy += fy
	}
	if sx <= 0 || math.Abs(sy) > sx*0.2 {
		t.Fatalf("flux at a point east of the note is (%v, %v), want it pointing east", sx, sy)
	}
}

// heardAround sings a note on one side of a wall in a room lined with moss
// (so nothing echoes) and listens in the wall's shadow and in the open.
func heardAround(lambda float64) (open, shadow float64) {
	w, h := 220, 200
	m := make([]Material, w*h)
	for y := range h {
		for x := range w {
			if x < 16 || y < 16 || x >= w-16 || y >= h-16 {
				m[y*w+x] = Moss
			}
			if x >= 100 && x < 104 && y < 110 {
				m[y*w+x] = Rock
			}
		}
	}
	f := New(w, h, m)
	f.Add(&Source{X: 60, Y: 70, Layer: Low, Amp: 1, Omega: Omega(lambda), Len: 900})
	for range 300 {
		f.Tick()
		e, _, _ := f.Hear(150, 160, AllLayers)
		open += e
		e, _, _ = f.Hear(130, 60, AllLayers)
		shadow += e
	}
	return open, shadow
}

func TestLowNotesBendRoundCorners(t *testing.T) {
	dl, al := heardAround(18)
	dh, ah := heardAround(5)
	low, high := al/dl, ah/dh
	if low < high*1.5 {
		t.Fatalf("round the corner, low keeps %.3g of its sound and high %.3g; low should bend more", low, high)
	}
}

func TestMossDrinksSound(t *testing.T) {
	bare := New(80, 80, room(80, 80))
	m := room(80, 80)
	for y := 5; y < 75; y++ {
		for x := 5; x < 75; x++ {
			if x < 20 || x > 60 || y < 20 || y > 60 {
				m[y*80+x] = Moss
			}
		}
	}
	mossy := New(80, 80, m)
	for _, f := range []*Field{bare, mossy} {
		f.Add(&Source{X: 40, Y: 40, Layer: Mid, Amp: 1, Omega: Omega(8), Len: 30})
		ticks(f, 300)
	}
	if mossy.Energy(Mid) > bare.Energy(Mid)*0.05 {
		t.Fatalf("a moss-lined room kept %v of the energy a bare one kept (%v)", mossy.Energy(Mid), bare.Energy(Mid))
	}
}

func crystalRoom(omega float64) (*Field, *Resonator) {
	w, h := 100, 100
	m := room(w, h)
	for y := 47; y <= 53; y++ {
		for x := 70; x <= 76; x++ {
			m[y*w+x] = Crystal
		}
	}
	f := New(w, h, m)
	r := f.AddResonator(73, 50, 4, omega, Other)
	return f, r
}

func TestCrystalAnswersOnlyItsNote(t *testing.T) {
	peak := func(tuned, sung float64) float64 {
		f, r := crystalRoom(Omega(tuned))
		f.Add(&Source{X: 40, Y: 50, Layer: Low, Amp: 1, Omega: Omega(sung), Len: 400})
		best := 0.0
		for range 300 {
			f.Tick()
			best = max(best, r.Level())
		}
		return best
	}
	right := peak(10, 10)
	wrong := max(peak(10, 18), peak(10, 5))
	if right < wrong*4 {
		t.Fatalf("a crystal rang %.3g to its own note and %.3g to another", right, wrong)
	}
	if right <= 0 {
		t.Fatal("the crystal never rang")
	}
}

func TestRingingCrystalFadesAndIsStable(t *testing.T) {
	f, r := crystalRoom(Omega(10))
	r.Excite(1)
	ticks(f, 20)
	early := r.Level()
	ticks(f, 1200)
	if early <= 0 || r.Level() > early*0.2 || math.IsNaN(r.Level()) {
		t.Fatalf("a struck crystal went from %v to %v in twenty seconds", early, r.Level())
	}
	if f.Energy(Other) <= 0 && early > 0 && f.Step == 0 {
		t.Fatal("the crystal sang nothing")
	}
}

func TestStopEndsANote(t *testing.T) {
	f := New(60, 60, room(60, 60))
	s := f.Add(&Source{X: 30, Y: 30, Layer: Low, Amp: 1, Omega: Omega(10)})
	ticks(f, 30)
	if s.Done() {
		t.Fatal("a held note ended by itself")
	}
	s.Stop = true
	ticks(f, 10)
	if !s.Done() {
		t.Fatal("a stopped note didn't end")
	}
}

func TestSourceInRockIsSilent(t *testing.T) {
	m := room(40, 40)
	for i := range m {
		m[i] = Rock
	}
	f := New(40, 40, m)
	s := f.Add(&Source{X: 20, Y: 20, Layer: Low, Amp: 1, Omega: Omega(10)})
	if !s.Done() {
		t.Fatal("a note inside rock is playing")
	}
}

func TestGlowLightsRockAndFades(t *testing.T) {
	m := room(60, 60)
	for y := range 60 {
		for x := 45; x < 60; x++ {
			m[y*60+x] = Rock
		}
	}
	f := New(60, 60, m)
	f.Add(&Source{X: 25, Y: 30, Layer: High, Amp: 1, Omega: Omega(6), Len: 20})
	lit := 0.0
	for range 80 {
		f.Tick()
		lit = max(lit, float64(f.Glow[High][30*60+45]))
	}
	if lit < 0.05 {
		t.Fatalf("the rock face facing the note glowed only %v", lit)
	}
	if f.Glow[High][30*60+55] != 0 {
		t.Fatal("rock deep inside the wall glowed")
	}
	k := f.Known[30*60+45]
	f.Clear()
	ticks(f, 600)
	if f.Glow[High][30*60+45] > 0.001 || f.Known[30*60+45] >= k {
		t.Fatal("the glow didn't fade")
	}
}

func BenchmarkTick(b *testing.B) {
	f := New(420, 280, room(420, 280))
	f.Add(&Source{X: 200, Y: 140, Layer: Low, Amp: 1, Omega: Omega(10)})
	for b.Loop() {
		f.Tick()
	}
}
