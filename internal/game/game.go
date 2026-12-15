// Package game is Hush without a window: the cave, its sound, the player and
// the hunters, stepped one tick (1/60 s) at a time.
package game

import (
	"math"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/wave"
)

// Dt is one tick.
const Dt = 1.0 / 60

// Notes: the wavelength of each of the player's notes, in cells.
var Lambda = [3]float64{18, 10, 5}

// NoteName names the notes for the screen.
var NoteName = [3]string{"Low", "Middle", "High"}

// Input is what the player does in one tick.
type Input struct {
	MoveX, MoveY float64 // -1 to 1 each
	Creep        bool
	Sing         [3]bool // held
	Throw        bool    // pressed this tick
	AimX, AimY   float64 // where a stone goes, in cells
}

// Player is the small creature you are.
type Player struct {
	Pos, Vel cave.P
	Radius   float64
	Face     float64         // the way it last moved, radians
	Notes    [3]*wave.Source // the last of each note sung
	Held     [3]float64      // seconds each note has been held
	stride   float64
	Steps    int // footsteps taken
}

// Game is one dive.
type Game struct {
	Map    *cave.Map
	F      *wave.Field
	P      Player
	Time   float64
	Ticks  int
	Events []Event // what happened this tick, for picture and sound
}

// Event is something that happened this tick.
type Event struct {
	Kind EventKind
	At   cave.P
	Note int
	Gain float64
}

// EventKind is the kind of an event.
type EventKind uint8

const (
	Step    EventKind = iota
	Breathe           // a note starts to gather
	Sing              // a note is sung
)

// New starts a dive into the cave m.
func New(m *cave.Map) *Game {
	mat := make([]wave.Material, len(m.Mat))
	copy(mat, m.Mat)
	f := wave.New(m.W, m.H, mat)
	for _, c := range m.Crystals {
		f.AddResonator(c.At.X, c.At.Y, c.Radius, wave.Omega(Lambda[c.Note]), c.Note)
	}
	g := &Game{Map: m, F: f}
	g.P = Player{Pos: m.Start, Radius: 1.3}
	return g
}

// Speeds in cells a second.
const (
	walkSpeed  = 19.0
	creepSpeed = 8.0
	accel      = 140.0
)

// Step moves the game on by one tick.
func (g *Game) Step(in Input) {
	g.Events = g.Events[:0]
	g.move(in)
	g.sing(in)
	g.F.Tick()
	g.Time += Dt
	g.Ticks++
}

func (g *Game) emit(e Event) { g.Events = append(g.Events, e) }

// move walks the player, with footsteps that make sound.
func (g *Game) move(in Input) {
	p := &g.P
	mx, my := clamp(in.MoveX, -1, 1), clamp(in.MoveY, -1, 1)
	if l := math.Hypot(mx, my); l > 1 {
		mx, my = mx/l, my/l
	}
	top := walkSpeed
	if in.Creep {
		top = creepSpeed
	}
	want := cave.P{X: mx * top, Y: my * top}
	dv := cave.P{X: want.X - p.Vel.X, Y: want.Y - p.Vel.Y}
	if l := math.Hypot(dv.X, dv.Y); l > accel*Dt {
		dv.X, dv.Y = dv.X/l*accel*Dt, dv.Y/l*accel*Dt
	}
	p.Vel.X += dv.X
	p.Vel.Y += dv.Y
	// Each axis on its own, so the player slides along walls.
	nx := cave.P{X: p.Pos.X + p.Vel.X*Dt, Y: p.Pos.Y}
	if g.fits(nx, p.Radius) {
		p.Pos = nx
	} else {
		p.Vel.X = 0
	}
	ny := cave.P{X: p.Pos.X, Y: p.Pos.Y + p.Vel.Y*Dt}
	if g.fits(ny, p.Radius) {
		p.Pos = ny
	} else {
		p.Vel.Y = 0
	}
	speed := math.Hypot(p.Vel.X, p.Vel.Y)
	if speed > 0.5 {
		p.Face = math.Atan2(p.Vel.Y, p.Vel.X)
	}
	p.stride += speed * Dt
	if p.stride >= 3.2 {
		p.stride = 0
		p.Steps++
		// Footsteps grow with speed: a creep is a whisper, a walk a thud.
		k := speed / walkSpeed
		amp := 0.06 + 0.5*k*k
		g.F.Add(&wave.Source{X: p.Pos.X, Y: p.Pos.Y, Layer: wave.Low, Amp: amp, Radius: 1.2, Fade: 5})
		g.emit(Event{Kind: Step, At: p.Pos, Gain: amp})
	}
}

// fits reports whether a body of radius r at c stays out of the rock.
func (g *Game) fits(c cave.P, r float64) bool {
	if !g.Map.Open(c) {
		return false
	}
	for a := range 12 {
		t := float64(a) / 12 * 2 * math.Pi
		if !g.Map.Open(cave.P{X: c.X + math.Cos(t)*r, Y: c.Y + math.Sin(t)*r}) {
			return false
		}
	}
	return true
}

// Note loudness: a tapped note, and one held for the full breath.
var (
	noteAmp     = [3]float64{1.0, 1.25, 1.8}
	breath      = 1.1 // seconds to a full breath
	pingPeriods = 2.5 // how many waves long a note is
)

// Loudness is how loud a note sung after holding it for held seconds is,
// from 0.4 (a tap) to 1.
func Loudness(held float64) float64 { return 0.4 + 0.6*min(1, held/breath) }

// sing gathers breath while a note is held and sings it when let go.
func (g *Game) sing(in Input) {
	p := &g.P
	for n := range 3 {
		if in.Sing[n] {
			if p.Held[n] == 0 {
				g.emit(Event{Kind: Breathe, At: p.Pos, Note: n})
			}
			p.Held[n] += Dt
			continue
		}
		if p.Held[n] > 0 {
			g.Ping(n, Loudness(p.Held[n]))
			p.Held[n] = 0
		}
	}
}

// Ping sings note n from where the player is, at a loudness from 0 to 1.
func (g *Game) Ping(n int, loud float64) {
	p := &g.P
	steps := int(pingPeriods * Lambda[n] / wave.Speed)
	s := g.F.Add(&wave.Source{X: p.Pos.X, Y: p.Pos.Y, Layer: n, Omega: wave.Omega(Lambda[n]),
		Amp: noteAmp[n] * loud * 1.6, Radius: 1.4, Len: steps / 2, Fade: steps / 2})
	p.Notes[n] = s
	g.emit(Event{Kind: Sing, At: p.Pos, Note: n, Gain: loud})
}

func clamp(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

// CaveSpec is the size and makeup of the cave at a depth (0 is the first).
func CaveSpec(depth int) cave.Spec {
	return cave.Spec{W: 300 + depth*20, H: 200 + depth*12, Open: 0.5, Moss: 5 + depth, Extra: 3 + depth/2}
}
