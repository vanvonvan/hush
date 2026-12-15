package sound

import (
	"encoding/binary"
	"math"
	"testing"
)

func loud(e *Engine, secs float64) float64 {
	l, r := sides(e, secs)
	return math.Sqrt((l*l + r*r) / 2)
}

// sides is how loud each ear is.
func sides(e *Engine, secs float64) (float64, float64) {
	b := make([]float32, int(secs*Rate)*2)
	e.Render(b)
	var l, r float64
	for i := 0; i+1 < len(b); i += 2 {
		l += float64(b[i]) * float64(b[i])
		r += float64(b[i+1]) * float64(b[i+1])
	}
	n := float64(len(b) / 2)
	return math.Sqrt(l / n), math.Sqrt(r / n)
}

func quietEngine() *Engine {
	e := New(1)
	e.SetMaster(1)
	loud(e, 0.5)
	return e
}

func TestEverySoundIsHeardAndEnds(t *testing.T) {
	for k := range NumKinds {
		for note := range 3 {
			e := quietEngine()
			if base := loud(e, 0.3); base > 1e-6 {
				t.Fatalf("not silent: %v", base)
			}
			e.Play(Event{Kind: k, Note: note})
			l := loud(e, 0.6)
			if l < 0.003 || l > 0.45 {
				t.Errorf("sound %d (note %d) has loudness %.4f", k, note, l)
			}
			loud(e, 14)
			if l := loud(e, 0.5); l > 0.002 {
				t.Errorf("sound %d never ends: %.4f", k, l)
			}
		}
	}
}

func TestTheFieldIsHeardFromItsSide(t *testing.T) {
	e := quietEngine()
	var m Mood
	m.Ears[1] = [2]float64{0.8, 0.1}
	e.SetMood(m)
	l, r := sides(e, 0.5)
	if l < 0.05 || l < r*4 {
		t.Fatalf("a note on the left: left %.3f right %.3f", l, r)
	}
	e.SetMood(Mood{})
	loud(e, 4)
	if l := loud(e, 0.5); l > 0.002 {
		t.Fatalf("the cave went quiet but the sound didn't: %.4f", l)
	}
}

func TestEachNoteHasItsPitch(t *testing.T) {
	for n, f := range Notes {
		e := quietEngine()
		var m Mood
		m.Ears[n] = [2]float64{1, 1}
		e.SetMood(m)
		loud(e, 0.3)
		b := make([]float32, Rate/2*2)
		e.Render(b)
		// Count rising zero crossings of the left ear: the fundamental
		// dominates.
		c := 0
		for i := 2; i < len(b); i += 2 {
			if b[i-2] < 0 && b[i] >= 0 {
				c++
			}
		}
		got := float64(c) * 2
		if math.Abs(got-f) > f*0.1 {
			t.Errorf("note %d: %v Hz, want %v", n, got, f)
		}
	}
}

func TestDangerAndDarkAreHeard(t *testing.T) {
	for _, m := range []Mood{{Danger: 1}, {Dark: 1}, {Drone: 1}, {Breath: 1, Note: 2}} {
		e := quietEngine()
		e.SetMood(m)
		loud(e, 2)
		if l := loud(e, 1); l < 0.003 {
			t.Errorf("%+v is silent: %v", m, l)
		}
	}
}

func TestVolumeZeroIsSilent(t *testing.T) {
	e := New(1)
	var m Mood
	m.Ears[0] = [2]float64{1, 1}
	m.Danger, m.Drone = 1, 1
	e.SetMood(m)
	e.Play(Event{Kind: Roar})
	e.SetMaster(0)
	loud(e, 1)
	if l := loud(e, 2); l > 1e-4 {
		t.Fatalf("loudness %v", l)
	}
}

func TestMuffleDullsIt(t *testing.T) {
	bright := func(mu float64) float64 {
		e := quietEngine()
		e.SetMood(Mood{Muffle: mu})
		loud(e, 1)
		e.Play(Event{Kind: Shriek})
		b := make([]float32, Rate*2)
		e.Render(b)
		d := 0.0
		for i := 2; i < len(b); i += 2 {
			d += math.Abs(float64(b[i] - b[i-2]))
		}
		return d
	}
	if bright(1) > bright(0)*0.6 {
		t.Fatal("a muffled cave is as bright as an open one")
	}
}

func TestNeverClips(t *testing.T) {
	e := quietEngine()
	var m Mood
	for n := range 3 {
		m.Ears[n] = [2]float64{1, 1}
	}
	m.Dark, m.Danger, m.Drone, m.Breath = 1, 1, 1, 1
	e.SetMood(m)
	for k := range NumKinds {
		for range 4 {
			e.Play(Event{Kind: k, Gain: 3})
		}
	}
	b := make([]float32, Rate*2*2)
	e.Render(b)
	for _, v := range b {
		if math.Abs(float64(v)) > 1 || math.IsNaN(float64(v)) {
			t.Fatal("clipped:", v)
		}
	}
}

func TestReadGivesFloats(t *testing.T) {
	e := quietEngine()
	e.Play(Event{Kind: Heart})
	p := make([]byte, 8*1000)
	n, err := e.Read(p)
	if n != len(p) || err != nil {
		t.Fatal(n, err)
	}
	some := false
	for i := 0; i < n; i += 4 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(p[i:]))
		some = some || v != 0
	}
	if !some {
		t.Fatal("silence")
	}
}
