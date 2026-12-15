// Package sound makes all of Hush's sound, live. The steady part is the
// cave itself: each tick the game says how much of each note is reaching
// the player's two ears, and that drives a tone for each note, so a ping
// is heard leaving and its echoes coming back off the real walls. The rest
// are single sounds: steps, stones, crystals and the things in the dark.
// There are no audio files.
package sound

import (
	"encoding/binary"
	"math"
	"sync"
)

// Kind is a single sound.
type Kind uint8

// Single sounds.
const (
	Step Kind = iota
	Breathe
	Sing
	Throw
	Clack
	Pickup
	Ring
	Heart
	Opened
	Hurt
	Died
	Down
	Woke
	Roar
	Inhale
	Shriek
	Spotted
	Click  // a hunter's click; Note is its kind
	Tick   // a menu moves
	Choose // a menu choice
	Win
	NumKinds
)

// Event is one single sound: where (pan -1 left to 1 right), how loud
// (0 means 1), and which note (0 low, 1 middle, 2 high) where that matters.
type Event struct {
	Kind Kind
	Pan  float64
	Gain float64
	Note int
}

// Notes are the three notes' pitches: D, A and the D two octaves up, so
// any of them together sound right.
var Notes = [3]float64{146.83, 220.00, 587.33}

// Mood is what the steady sounds do, set every tick.
type Mood struct {
	// Ears is how much of each note reaches the left and right ear, 0 to 1.
	Ears [3][2]float64
	// Dark is how much of the hunters' own sound reaches the player, 0 to 1.
	Dark   float64
	Breath float64 // a note being gathered, 0 to 1
	Note   int     // which note is being gathered
	Danger float64 // something is hunting the player
	Drone  float64 // the cave's hum, 0 to 1
	Muffle float64 // a pause or a menu: everything far away
}

const maxVoices = 64

// Engine makes the sound. Its setters are safe to call while it plays.
type Engine struct {
	mu    sync.Mutex
	mood  Mood
	vol   float64
	queue []Event

	r       rng
	ears    [3][2]smooth
	ph      [3][3]float64 // each note's tone, with two overtones
	dark    smooth
	breath  smooth
	danger  smooth
	drone   smooth
	muffle  smooth
	master  smooth
	darkF   svf
	darkN   brown
	breathF svf
	droneF  svf
	droneN  brown
	dph     [3]float64
	pulse   float64
	voices  []voice
	limit   float64
	buf     []float32
	dull    [2]svf
	echo    [2][]float32
	echoAt  [2]int
	pending []Event
}

// New makes an engine. The same seed always makes the same sound.
func New(seed uint64) *Engine {
	e := &Engine{r: newRNG(seed), limit: 1}
	for n := range e.ears {
		for s := range 2 {
			e.ears[n][s] = newSmooth(0.035)
		}
	}
	e.dark, e.breath = newSmooth(0.05), newSmooth(0.08)
	e.danger, e.drone, e.muffle = newSmooth(1.2), newSmooth(1.5), newSmooth(0.25)
	e.master = newSmooth(0.08)
	e.echo[0] = make([]float32, Rate*37/100) // a cave's slap-back
	e.echo[1] = make([]float32, Rate*43/100)
	return e
}

// SetMood sets what the steady sounds do.
func (e *Engine) SetMood(m Mood) { e.mu.Lock(); e.mood = m; e.mu.Unlock() }

// SetMaster sets the overall volume, 0 to 1. Zero is silence.
func (e *Engine) SetMaster(v float64) { e.mu.Lock(); e.vol = v; e.mu.Unlock() }

// Play queues a single sound.
func (e *Engine) Play(ev Event) {
	e.mu.Lock()
	if len(e.queue) < 96 {
		e.queue = append(e.queue, ev)
	}
	e.mu.Unlock()
}

// Read gives sound as 32-bit float stereo, so the engine can be the
// speaker's source.
func (e *Engine) Read(p []byte) (int, error) {
	n := len(p) / 8
	if cap(e.buf) < n*2 {
		e.buf = make([]float32, n*2)
	}
	b := e.buf[:n*2]
	e.Render(b)
	for i, v := range b {
		binary.LittleEndian.PutUint32(p[i*4:], math.Float32bits(v))
	}
	return n * 8, nil
}

// voice is one sound: a tone and some noise, both sliding from one pitch
// to another through a filter, dying away.
type voice struct {
	shape      shape
	f0, f1     float64
	c0, c1     float64
	q          float64
	noise      float64
	attack     float64
	decay      float64
	hold       float64
	gain, pan  float64
	slide      float64
	wait       float64
	echo       float64
	trem       float64 // a flutter, in Hz
	t, ph, ph2 float64
	f          svf
	gl, gr     float64
}

type shape uint8

const (
	sine shape = iota
	saw
	square
	fat
	bell // a sine with the inharmonic partials of struck glass
)

func (v *voice) next(r *rng) (float64, bool) {
	if v.wait > 0 {
		v.wait -= 1.0 / Rate
		return 0, false
	}
	v.t += 1.0 / Rate
	k := 1.0
	if v.slide > 0 {
		k = 1 - math.Exp(-3*v.t/v.slide)
	}
	hz := v.f0 + (v.f1-v.f0)*k
	v.ph += hz / Rate
	v.ph -= math.Floor(v.ph)
	var s float64
	switch v.shape {
	case sine:
		s = math.Sin(2 * math.Pi * v.ph)
	case saw:
		s = v.ph*2 - 1
	case square:
		s = math.Copysign(0.8, v.ph-0.5)
	case fat:
		v.ph2 += hz * 1.007 / Rate
		v.ph2 -= math.Floor(v.ph2)
		s = v.ph + v.ph2 - 1
	case bell:
		p := 2 * math.Pi * v.ph
		s = math.Sin(p) + 0.5*math.Sin(p*2.76)*math.Exp(-v.t*3) + 0.25*math.Sin(p*5.4)*math.Exp(-v.t*6)
	}
	if v.noise > 0 {
		s = s*(1-v.noise) + r.white()*v.noise
	}
	if v.c0 > 0 {
		if int(v.t*Rate)%16 == 1 {
			v.f.set(v.c0+(v.c1-v.c0)*k, v.q)
		}
		s, _ = v.f.next(s)
	}
	if v.trem > 0 {
		s *= 0.6 + 0.4*math.Sin(2*math.Pi*v.trem*v.t)
	}
	env := 1.0
	if v.t < v.attack {
		env = v.t / v.attack
	} else if d := v.t - v.attack - v.hold; d > 0 {
		env = math.Exp(-4 * d / v.decay)
		if env < 0.004 {
			return 0, true
		}
	}
	return s * env, false
}

func (e *Engine) add(v voice) {
	if len(e.voices) >= maxVoices {
		e.voices = e.voices[1:]
	}
	if v.q == 0 {
		v.q = 0.8
	}
	if v.c0 > 0 {
		v.f.set(v.c0, v.q)
	}
	l, r := pan(v.pan)
	v.gl, v.gr = l*v.gain, r*v.gain
	e.voices = append(e.voices, v)
}

// Render fills out with interleaved stereo samples.
func (e *Engine) Render(out []float32) {
	e.mu.Lock()
	m := e.mood
	target := e.vol
	e.pending = append(e.pending[:0], e.queue...)
	e.queue = e.queue[:0]
	e.mu.Unlock()
	for _, ev := range e.pending {
		e.start(ev)
	}
	for i := 0; i+1 < len(out); i += 2 {
		var l, r, el, er float64
		// The cave: each note as it reaches each ear.
		for n := range 3 {
			al := e.ears[n][0].next(m.Ears[n][0])
			ar := e.ears[n][1].next(m.Ears[n][1])
			if al+ar < 1e-4 && e.ph[n][0] == 0 {
				continue
			}
			f := Notes[n]
			for h, mul := range [3]float64{1, 2, 3} {
				e.ph[n][h] += f * mul / Rate
				e.ph[n][h] -= math.Floor(e.ph[n][h])
			}
			s := math.Sin(2*math.Pi*e.ph[n][0]) + 0.3*math.Sin(2*math.Pi*e.ph[n][1]) + 0.12*math.Sin(2*math.Pi*e.ph[n][2])
			g := [3]float64{0.30, 0.22, 0.13}[n]
			l += s * al * g
			r += s * ar * g
			el += s * al * g * 0.25
			er += s * ar * g * 0.25
		}
		// What the hunters make, as a dark breathing noise.
		if dk := e.dark.next(m.Dark); dk > 1e-4 {
			if i%64 == 0 {
				e.darkF.set(140+400*dk, 3)
			}
			_, bp := e.darkF.next(e.darkN.next(e.r.white()) * 3)
			l += bp * 0.35 * dk
			r += bp * 0.35 * dk
		}
		// A note being gathered: breath through the teeth, rising.
		if br := e.breath.next(m.Breath); br > 1e-4 {
			if i%64 == 0 {
				e.breathF.set(Notes[min(max(m.Note, 0), 2)]*(2+2*br), 4)
			}
			_, bp := e.breathF.next(e.r.white())
			l += bp * 0.05 * br
			r += bp * 0.05 * br
		}
		// The cave's hum, and a slow heart when something hunts you.
		dr, dg := e.drone.next(m.Drone), e.danger.next(m.Danger)
		if dr > 1e-4 {
			if i%128 == 0 {
				e.droneF.set(70+40*dg, 1.5)
			}
			lo, _ := e.droneF.next(e.droneN.next(e.r.white()))
			for k, f := range [3]float64{36.71, 55.0, 73.42} {
				e.dph[k] += f * (1 + 0.003*float64(k)) / Rate
				e.dph[k] -= math.Floor(e.dph[k])
			}
			hum := math.Sin(2*math.Pi*e.dph[0])*0.5 + math.Sin(2*math.Pi*e.dph[1])*0.3 + math.Sin(2*math.Pi*e.dph[2])*0.2
			x := (hum*0.05 + lo*0.12) * dr
			l += x
			r += x
		}
		if dg > 0.01 {
			e.pulse += (0.9 + 0.6*dg) / Rate
			ph := e.pulse - math.Floor(e.pulse)
			beat := math.Exp(-ph*30) + 0.7*math.Exp(-math.Max(0, ph-0.22)*30)*b2f(ph > 0.22)
			x := math.Sin(2*math.Pi*48*ph) * beat * 0.22 * dg
			l += x
			r += x
		}
		keep := e.voices[:0]
		for vi := range e.voices {
			v := &e.voices[vi]
			s, done := v.next(&e.r)
			l += s * v.gl
			r += s * v.gr
			el += s * v.gl * v.echo
			er += s * v.gr * v.echo
			if !done {
				keep = append(keep, *v)
			}
		}
		e.voices = keep
		// The cave answers late, from the other side.
		i0, i1 := e.echoAt[0], e.echoAt[1]
		a, b := float64(e.echo[0][i0]), float64(e.echo[1][i1])
		e.echo[0][i0] = float32(el + b*0.35)
		e.echo[1][i1] = float32(er + a*0.35)
		e.echoAt[0], e.echoAt[1] = (i0+1)%len(e.echo[0]), (i1+1)%len(e.echo[1])
		l += a * 0.5
		r += b * 0.5
		if mu := e.muffle.next(m.Muffle); mu > 0.003 {
			if i%64 == 0 {
				hz := 16000 * math.Pow(0.04, mu)
				e.dull[0].set(hz, 0.7)
				e.dull[1].set(hz, 0.7)
			}
			l, _ = e.dull[0].next(l)
			r, _ = e.dull[1].next(r)
		}
		g := e.master.next(target)
		l, r = e.limiter(l*g, r*g)
		out[i], out[i+1] = float32(l), float32(r)
	}
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// limiter keeps peaks under 1 smoothly.
func (e *Engine) limiter(l, r float64) (float64, float64) {
	peak := math.Max(math.Abs(l), math.Abs(r))
	want := 1.0
	if peak*e.limit > 0.9 {
		want = 0.9 / peak
	}
	if want < e.limit {
		e.limit = want
	} else {
		e.limit += (want - e.limit) * 0.0005
	}
	return math.Tanh(l * e.limit), math.Tanh(r * e.limit)
}

func (e *Engine) start(ev Event) {
	g := ev.Gain
	if g == 0 {
		g = 1
	}
	add := func(v voice) {
		v.gain *= g
		v.pan = min(max(v.pan+ev.Pan, -1), 1)
		e.add(v)
	}
	n := min(max(ev.Note, 0), 2)
	f := Notes[n]
	switch ev.Kind {
	case Step:
		add(voice{noise: 0.85, f0: 70, f1: 50, slide: 0.05, c0: 700 + 300*e.r.float(), c1: 200, q: 1.2, attack: 0.002, decay: 0.09, gain: 0.32})
	case Breathe:
		add(voice{noise: 1, c0: f * 4, c1: f * 6, slide: 0.3, q: 3, attack: 0.05, decay: 0.2, gain: 0.15})
	case Sing:
		// Only the start of the note: the field carries the rest.
		add(voice{shape: sine, f0: f * 1.02, f1: f, slide: 0.04, attack: 0.004, decay: 0.12, gain: 0.25})
		add(voice{noise: 1, c0: f * 6, c1: f * 3, slide: 0.1, q: 2, attack: 0.002, decay: 0.08, gain: 0.1})
	case Throw:
		add(voice{noise: 1, c0: 900, c1: 3200, slide: 0.15, q: 1.5, attack: 0.02, decay: 0.16, gain: 0.18})
	case Clack:
		add(voice{shape: bell, f0: 1800 + 600*e.r.float(), f1: 1700, attack: 0.001, decay: 0.07, gain: 0.3, echo: 0.6})
		add(voice{noise: 1, c0: 5000, c1: 2500, slide: 0.05, q: 2, attack: 0.001, decay: 0.05, gain: 0.25, echo: 0.6})
		add(voice{shape: bell, f0: 2300, f1: 2200, attack: 0.001, decay: 0.05, gain: 0.18, wait: 0.07})
	case Pickup:
		add(voice{shape: bell, f0: 1320, f1: 1320, attack: 0.001, decay: 0.12, gain: 0.12})
		add(voice{shape: bell, f0: 1760, f1: 1760, attack: 0.001, decay: 0.15, gain: 0.1, wait: 0.06})
	case Ring:
		add(voice{shape: bell, f0: f * 2, f1: f * 2, attack: 0.003, decay: 2.2, gain: 0.13, echo: 0.5})
	case Heart:
		for i, k := range []float64{1, 1.5, 2, 3} {
			add(voice{shape: bell, f0: f * k, f1: f * k, attack: 0.01, decay: 3.5, gain: 0.16 / (1 + float64(i)*0.4), wait: float64(i) * 0.11, echo: 0.6, pan: float64(i)*0.3 - 0.45})
		}
	case Opened:
		add(voice{shape: fat, f0: 36.7, f1: 73.4, slide: 3, c0: 120, c1: 900, attack: 1.5, hold: 1, decay: 3, gain: 0.35})
		for i, nn := range Notes {
			add(voice{shape: bell, f0: nn, f1: nn, attack: 0.6, hold: 1, decay: 3, gain: 0.1, wait: 0.4 + float64(i)*0.3, echo: 0.6})
		}
	case Hurt:
		add(voice{noise: 0.7, f0: 220, f1: 50, slide: 0.25, c0: 3000, c1: 200, attack: 0.001, decay: 0.6, gain: 0.7})
		add(voice{shape: saw, f0: 155, f1: 146.8, c0: 1200, c1: 300, slide: 0.4, attack: 0.002, decay: 0.8, gain: 0.25, trem: 11})
	case Died:
		add(voice{shape: fat, f0: 146.8, f1: 36.7, slide: 3, c0: 1600, c1: 80, attack: 0.02, hold: 1, decay: 3, gain: 0.35, echo: 0.5})
	case Down:
		for i := range 6 {
			ff := Notes[i%3] * math.Pow(2, float64(i/3))
			add(voice{shape: bell, f0: ff, f1: ff, attack: 0.005, decay: 1.8, gain: 0.12, wait: float64(i) * 0.09, echo: 0.5, pan: float64(i)*0.25 - 0.6})
		}
	case Woke:
		add(voice{shape: fat, f0: 41, f1: 55, slide: 1.2, c0: 200, c1: 600, q: 2, attack: 0.3, hold: 0.4, decay: 1.2, gain: 0.5})
	case Roar:
		add(voice{shape: fat, f0: 62, f1: 44, slide: 1.4, c0: 900, c1: 250, q: 2.5, attack: 0.08, hold: 0.6, decay: 1, gain: 0.55, trem: 17, echo: 0.4})
		add(voice{noise: 1, c0: 600, c1: 200, slide: 1, q: 1.5, attack: 0.1, hold: 0.5, decay: 1, gain: 0.45})
	case Inhale:
		add(voice{noise: 1, c0: 300, c1: 4200, slide: 1, q: 4, attack: 0.9, decay: 0.15, gain: 0.25})
	case Shriek:
		add(voice{shape: saw, f0: 1900, f1: 1400, slide: 0.5, c0: 6000, c1: 2500, q: 5, attack: 0.005, hold: 0.25, decay: 0.4, gain: 0.22, trem: 37, echo: 0.6})
		add(voice{shape: saw, f0: 2010, f1: 1490, slide: 0.5, c0: 6000, c1: 2500, q: 5, attack: 0.005, hold: 0.25, decay: 0.4, gain: 0.18, trem: 31})
	case Spotted:
		add(voice{shape: saw, f0: 880, f1: 830, c0: 3000, c1: 1500, slide: 0.2, attack: 0.002, decay: 0.25, gain: 0.12, echo: 0.4})
	case Click:
		switch n {
		case 1: // a sleeper's breath: deep and slow
			add(voice{noise: 0.6, f0: 48, f1: 42, slide: 0.8, c0: 260, c1: 160, q: 1.5, attack: 0.5, decay: 0.8, gain: 0.35})
		default:
			hz := [5]float64{2600, 0, 3400, 3000, 4200}[min(ev.Note, 4)]
			add(voice{noise: 0.5, f0: hz, f1: hz * 0.8, slide: 0.01, c0: hz, c1: hz, q: 6, attack: 0.0005, decay: 0.025, gain: 0.3, echo: 0.3})
			add(voice{noise: 0.5, f0: hz, f1: hz * 0.8, slide: 0.01, c0: hz, c1: hz, q: 6, attack: 0.0005, decay: 0.02, gain: 0.2, wait: 0.045})
		}
	case Tick:
		add(voice{shape: bell, f0: 1174, f1: 1174, attack: 0.001, decay: 0.06, gain: 0.08})
	case Choose:
		add(voice{shape: bell, f0: 587, f1: 587, attack: 0.002, decay: 0.5, gain: 0.12, echo: 0.4})
		add(voice{shape: bell, f0: 880, f1: 880, attack: 0.002, decay: 0.5, gain: 0.1, wait: 0.07, echo: 0.4})
	case Win:
		for i := range 9 {
			ff := Notes[i%3] * math.Pow(2, float64(i/3))
			add(voice{shape: bell, f0: ff, f1: ff, attack: 0.005, decay: 2.5, gain: 0.12, wait: float64(i) * 0.12, echo: 0.6, pan: math.Sin(float64(i)) * 0.6})
		}
	}
}
