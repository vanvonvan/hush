// Package game is Hush without a window: the cave, its sound, the player and
// the hunters, stepped one tick (1/60 s) at a time.
package game

import (
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/wave"
)

// Dt is one tick.
const Dt = 1.0 / 60

// Lambda is the wavelength of each of the player's notes, in cells.
var Lambda = [3]float64{18, 10, 5}

// NoteName names the notes for the screen.
var NoteName = [3]string{"Low", "Middle", "High"}

// Input is what the player does in one tick.
type Input struct {
	MoveX, MoveY float64 // -1 to 1 each
	Creep        bool
	Sing         [3]bool // held
	Throw        bool    // pressed this tick
	Aim          cave.P  // where a stone goes, in cells; zero throws the way you face
}

// Kit is what the player brings into a dive: the gifts chosen so far.
type Kit struct {
	MaxHP     int
	MaxStones int
	Breath    float64 // seconds to a full breath
	Hush      float64 // footsteps' loudness, 1 normal
	Throw     float64 // how far a stone flies, cells
	Glow      float64 // how long lit rock stays lit, 1 normal
	Rest      float64 // seconds unhurtable after a hit
	Scent     float64 // how fast waiting gives you away, 1 normal
	Sight     float64 // how long a lit hunter stays visible, 1 normal
	HeartGain float64 // how fast hearts wake, 1 normal
}

// DefaultKit is what you start a run with.
func DefaultKit() Kit {
	return Kit{MaxHP: 3, MaxStones: 3, Breath: 1.1, Hush: 1, Throw: 38, Glow: 1, Rest: 3, Scent: 1, Sight: 1, HeartGain: 1}
}

// Player is the small creature you are.
type Player struct {
	Pos, Vel cave.P
	Radius   float64
	Face     float64
	Notes    [3]*wave.Source // the last of each note sung
	Held     [3]float64      // seconds each note has been held
	HP       int
	Stones   int
	Hurt     float64 // seconds left unhurtable
	Still    float64 // seconds since the player last moved
	stride   float64
	Steps    int
	Sung     int
}

// Crystal is a crystal in the cave and its resonator.
type Crystal struct {
	cave.Crystal
	R      *wave.Resonator
	Charge float64 // a heart's waking, 0 to 1
	Awake  bool
	cool   float64
}

// Stone is a thrown stone in the air.
type Stone struct {
	Pos, Vel cave.P
	Left     float64 // cells it can still fly
}

// Game is one dive.
type Game struct {
	Map      *cave.Map
	F        *wave.Field
	P        Player
	Kit      Kit
	Depth    int
	Hunters  []*Hunter
	Crystals []*Crystal
	Stones   []*Stone
	Pebbles  []cave.P // stones lying about, to pick up
	Noises   []Noise
	Open     bool // the way down is open
	Over     bool
	Won      bool
	Cause    string // what ended the dive
	Time     float64
	Ticks    int
	Events   []Event
	Trail    []cave.P // where the player has been, every half second
	endAt    float64

	rng       *rand.Rand
	clear     []float32
	nextNoise int
}

// Event is something that happened this tick, for picture and sound.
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
	Throw             // a stone leaves the hand
	Clack             // a stone lands
	Pickup            // a stone picked up
	Ring              // a crystal rings out
	Heart             // a heart wakes
	Opened            // the way down opens
	Hurt              // the player is caught
	Died
	Down // the player goes down: the dive is won
	Woke
	Roar
	Inhaling
	Shriek
	Spotted
	Mimicked
	Click // a hunter's own small sound; Note is its kind
)

// CaveSpec is the size and makeup of the cave at a depth (0 is the first).
func CaveSpec(depth int) cave.Spec {
	return cave.Spec{W: 300 + depth*20, H: 200 + depth*12, Open: 0.5, Moss: 5 + depth, Extra: 3 + depth/2}
}

// Depths is how many dives make a run.
const Depths = 8

// Roster is who hunts at a depth.
func Roster(depth int) []Kind {
	r := [Depths][]Kind{
		{Drifter},
		{Drifter, Sleeper},
		{Drifter, Shrieker, Mimic},
		{Drifter, Drifter, Sleeper, Skitter, Skitter, Skitter},
		{Drifter, Drifter, Shrieker, Mimic, Sleeper},
		{Drifter, Drifter, Shrieker, Sleeper, Skitter, Skitter, Skitter, Skitter},
		{Drifter, Drifter, Drifter, Shrieker, Shrieker, Mimic, Sleeper},
		{Drifter, Drifter, Drifter, Shrieker, Shrieker, Mimic, Sleeper, Sleeper, Skitter, Skitter, Skitter, Skitter},
	}
	return r[max(0, min(depth, Depths-1))]
}

// New starts a dive at a depth into the cave m, with a kit.
func New(m *cave.Map, depth int, kit Kit) *Game {
	mat := make([]wave.Material, len(m.Mat))
	copy(mat, m.Mat)
	f := wave.New(m.W, m.H, mat)
	f.GlowKeep = float32(math.Pow(0.982, 1/kit.Glow))
	g := &Game{Map: m, F: f, Kit: kit, Depth: depth, rng: rand.New(rand.NewPCG(m.Seed, uint64(depth)+77))}
	g.clear = m.Clearance()
	for _, c := range m.Crystals {
		r := f.AddResonator(c.At.X, c.At.Y, c.Radius, wave.Omega(Lambda[c.Note]), c.Note)
		g.Crystals = append(g.Crystals, &Crystal{Crystal: c, R: r})
	}
	g.P = Player{Pos: m.Start, Radius: 1.3, HP: kit.MaxHP, Stones: kit.MaxStones}
	g.place(Roster(depth))
	for range 4 + depth/2 {
		g.Pebbles = append(g.Pebbles, g.spot(30, 1.5))
	}
	return g
}

// spot is an open place at least far cells' walk from the start, with room
// for a body of radius r.
func (g *Game) spot(far int32, r float64) cave.P {
	m := g.Map
	for range 4000 {
		i := g.rng.IntN(len(m.Mat))
		if m.Dist[i] >= far && float64(g.clear[i]) >= r+1 {
			return cave.P{X: float64(i%m.W) + 0.5, Y: float64(i/m.W) + 0.5}
		}
	}
	return m.Exit
}

// place puts the hunters in the cave: away from the start and each other.
// Sleepers lie by a heart; skitters come in a pack.
func (g *Game) place(roster []Kind) {
	hearts := g.hearts()
	sleepers := 0
	var pack cave.P
	for _, k := range roster {
		rad := kinds[k].radius
		var p cave.P
		switch {
		case k == Sleeper:
			c := hearts[(sleepers+1)%len(hearts)]
			sleepers++
			p = g.nearestOpen(c.At, rad+3)
			for range 60 {
				a := g.rng.Float64() * 2 * math.Pi
				q := cave.P{X: c.At.X + math.Cos(a)*13, Y: c.At.Y + math.Sin(a)*13}
				if g.clearAt(q) >= rad+1 && g.reach(q) {
					p = q
					break
				}
			}
		case k == Skitter && pack != (cave.P{}):
			p = g.nearestOpen(cave.P{X: pack.X + g.rng.Float64()*6 - 3, Y: pack.Y + g.rng.Float64()*6 - 3}, 1.2)
		default:
			best, bd := cave.P{}, -1.0
			for range 30 {
				q := g.spot(int32(float64(g.Map.W)*0.35), rad)
				d := 1e9
				for _, h := range g.Hunters {
					d = math.Min(d, h.Pos.Dist(q))
				}
				if d > bd {
					best, bd = q, d
				}
			}
			p = best
			if k == Skitter {
				pack = p
			}
		}
		h := NewHunter(k, p)
		h.Goal = p
		g.Hunters = append(g.Hunters, h)
	}
}

// reach reports whether p can be walked to from the start.
func (g *Game) reach(p cave.P) bool { return g.Map.Dist[g.cell(p)] >= 0 }

// hearts are the three crystals that open the way down.
func (g *Game) hearts() []*Crystal {
	var hs []*Crystal
	for _, c := range g.Crystals {
		if c.Heart {
			hs = append(hs, c)
		}
	}
	return hs
}

// Hearts is how many hearts are awake.
func (g *Game) Hearts() int {
	n := 0
	for _, c := range g.hearts() {
		if c.Awake {
			n++
		}
	}
	return n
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
	if g.Over {
		g.F.Tick()
		g.Time += Dt
		g.Ticks++
		return
	}
	g.move(in)
	g.sing(in)
	g.throw(in)
	g.stepStones()
	g.F.Tick()
	g.stepCrystals()
	g.stepHunters()
	g.touch()
	if g.Over {
		g.endAt = g.Time
	}
	if g.Ticks%30 == 0 {
		g.Trail = append(g.Trail, g.P.Pos)
	}
	g.Time += Dt
	g.Ticks++
}

// EndedAt is the time the dive ended.
func (g *Game) EndedAt() float64 { return g.endAt }

func (g *Game) emit(e Event) { g.Events = append(g.Events, e) }

// LastHit says what caught the player last, for logs.
var LastHit string

// move walks the player, with footsteps that make sound.
func (g *Game) move(in Input) {
	p := &g.P
	if p.Hurt > 0 {
		p.Hurt -= Dt
	}
	mx, my := clamp(in.MoveX, -1, 1), clamp(in.MoveY, -1, 1)
	if l := math.Hypot(mx, my); l > 1 {
		mx, my = mx/l, my/l
	}
	top := walkSpeed
	if in.Creep {
		top = creepSpeed
	}
	want := cave.P{X: mx * top, Y: my * top}
	dv := want.Sub(p.Vel)
	if l := dv.Len(); l > accel*Dt {
		dv = dv.Scale(accel * Dt / l)
	}
	p.Vel = p.Vel.Add(dv)
	// Each axis on its own, so the player slides along walls.
	if nx := (cave.P{X: p.Pos.X + p.Vel.X*Dt, Y: p.Pos.Y}); g.fits(nx, p.Radius) {
		p.Pos = nx
	} else {
		p.Vel.X = 0
	}
	if ny := (cave.P{X: p.Pos.X, Y: p.Pos.Y + p.Vel.Y*Dt}); g.fits(ny, p.Radius) {
		p.Pos = ny
	} else {
		p.Vel.Y = 0
	}
	speed := p.Vel.Len()
	if speed > 3 {
		p.Still = math.Max(0, p.Still-Dt*4)
	} else {
		p.Still += Dt
	}
	if speed > 0.5 {
		p.Face = math.Atan2(p.Vel.Y, p.Vel.X)
	}
	p.stride += speed * Dt
	if p.stride >= 3.2 {
		p.stride = 0
		p.Steps++
		// Footsteps grow with speed: a creep is a whisper, a walk a thud.
		k := speed / walkSpeed
		amp := (0.12 + 1.4*k*k) * g.Kit.Hush
		g.F.Add(&wave.Source{X: p.Pos.X, Y: p.Pos.Y, Layer: wave.Steps, Amp: amp, Radius: 1.2, Fade: 5})
		g.noise(p.Pos, amp*0.25, wave.Steps, ByPlayer)
		g.emit(Event{Kind: Step, At: p.Pos, Gain: k})
	}
	// Stones lying about are picked up by walking over them.
	for i := 0; i < len(g.Pebbles); i++ {
		if p.Stones < g.Kit.MaxStones && g.Pebbles[i].Dist(p.Pos) < p.Radius+1.5 {
			p.Stones++
			g.emit(Event{Kind: Pickup, At: g.Pebbles[i]})
			g.Pebbles = append(g.Pebbles[:i], g.Pebbles[i+1:]...)
			i--
		}
	}
	// The way down.
	if g.Open && p.Pos.Dist(g.Map.Exit) < 3.5 {
		g.Over, g.Won = true, true
		g.emit(Event{Kind: Down, At: p.Pos})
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
	pingPeriods = 2.5 // how many waves long a note is
)

// Loudness is how loud a note sung after holding it for held seconds is,
// from 0.4 (a tap) to 1.
func (g *Game) Loudness(held float64) float64 { return 0.4 + 0.6*min(1, held/g.Kit.Breath) }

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
			g.Ping(n, g.Loudness(p.Held[n]))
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
	p.Sung++
	g.noise(p.Pos, loud, n, ByPlayer)
	g.emit(Event{Kind: Sing, At: p.Pos, Note: n, Gain: loud})
}

// Stones fly this fast, cells a second.
const stoneSpeed = 55.0

func (g *Game) throw(in Input) {
	p := &g.P
	if !in.Throw || p.Stones == 0 {
		return
	}
	dir := cave.P{X: math.Cos(p.Face), Y: math.Sin(p.Face)}
	reach := g.Kit.Throw
	if in.Aim != (cave.P{}) {
		if d := in.Aim.Sub(p.Pos); d.Len() > 0.5 {
			dir = d.Unit()
		}
		reach = math.Max(4, math.Min(reach, in.Aim.Dist(p.Pos)))
	}
	p.Stones--
	g.Stones = append(g.Stones, &Stone{Pos: p.Pos, Vel: dir.Scale(stoneSpeed), Left: reach})
	g.emit(Event{Kind: Throw, At: p.Pos})
}

func (g *Game) stepStones() {
	keep := g.Stones[:0]
	for _, s := range g.Stones {
		step := s.Vel.Scale(Dt)
		next := s.Pos.Add(step)
		s.Left -= step.Len()
		if !g.Map.Open(next) || s.Left <= 0 {
			// It lands: a sharp clack where it falls.
			at := s.Pos
			g.F.Add(&wave.Source{X: at.X, Y: at.Y, Layer: wave.High, Amp: 6, Radius: 1.1, Fade: 3})
			g.noise(at, 1.4, wave.High, ByStone)
			g.emit(Event{Kind: Clack, At: at})
			g.Pebbles = append(g.Pebbles, g.nearestOpen(at, 0.8))
			continue
		}
		s.Pos = next
		keep = append(keep, s)
	}
	g.Stones = keep
}

// How crystals answer.
const (
	ringAt    = 0.05 // a crystal this loud calls out to the hunters
	heartFrom = 2e-4 // a heart gathers while its note reaches it louder than this
)

// heartGain is how fast a heart of each note gathers while it rings.
var heartGain = [3]float64{240, 240, 240}

func (g *Game) stepCrystals() {
	for _, c := range g.Crystals {
		lv := c.R.Level()
		c.cool -= Dt
		if c.Heart && !c.Awake {
			if e := c.R.Heard(g.F, c.Note); e > heartFrom {
				c.Charge += math.Min(e, 0.02) * heartGain[c.Note] * g.Kit.HeartGain * Dt
			} else {
				c.Charge = math.Max(0, c.Charge-Dt*0.02)
			}
			if c.Charge >= 1 {
				c.Charge, c.Awake = 1, true
				c.R.Excite(0.6)
				c.R.Q = 120 // an awake heart rings on
				g.noise(c.At, 2.0, c.Note, ByCrystal)
				g.emit(Event{Kind: Heart, At: c.At, Note: c.Note})
				if g.Hearts() == 3 && !g.Open {
					g.Open = true
					g.F.Add(&wave.Source{X: g.Map.Exit.X, Y: g.Map.Exit.Y, Layer: wave.Low, Amp: 2.5, Omega: wave.Omega(26), Len: 120, Fade: 60, Radius: 3})
					g.emit(Event{Kind: Opened, At: g.Map.Exit})
				}
				continue
			}
		}
		// A crystal set ringing by the player calls the hunters; one rung
		// by a hunter's own call doesn't.
		if lv > ringAt && c.cool <= 0 && c.R.Heard(g.F, c.Note) > c.R.Heard(g.F, wave.Other) {
			c.cool = 2.5
			g.noise(c.At, math.Min(2, lv*12), c.Note, ByCrystal)
			g.emit(Event{Kind: Ring, At: c.At, Note: c.Note, Gain: lv})
		}
	}
}

// touch: a hunter that reaches the player hurts them.
func (g *Game) touch() {
	p := &g.P
	if p.Hurt > 0 {
		return
	}
	for _, h := range g.Hunters {
		if !kinds[h.Kind].harmful || h.State == Sleep || h.State == Wake || h.State == Stunned || h.Calm > 0 {
			continue
		}
		if h.Pos.Dist(p.Pos) > h.Radius+p.Radius {
			continue
		}
		p.HP--
		p.Hurt = g.Kit.Rest
		LastHit = fmt.Sprintf("%s state %d after %s at %.0f; last seen %.1fs ago, lit %.2f, player still %.1f", KindName[h.Kind], h.State, h.Why, h.WhyDist, g.Time-h.SeenAt, h.Lit, p.Still)
		h.State = Stunned
		h.Timer = 2.5
		h.Calm = 4 + g.Kit.Rest
		// Knocked back, with a cry everyone hears.
		away := p.Pos.Sub(h.Pos).Unit()
		if away == (cave.P{}) {
			away = cave.P{X: 1}
		}
		p.Vel = away.Scale(30)
		g.F.Add(&wave.Source{X: p.Pos.X, Y: p.Pos.Y, Layer: wave.Other, Amp: 1.4, Omega: wave.Omega(7), Len: 16, Fade: 12, Radius: 1.4})
		g.noise(p.Pos, 1.0, wave.Other, ByPlayer)
		g.emit(Event{Kind: Hurt, At: p.Pos})
		if p.HP <= 0 {
			g.Over = true
			g.Cause = KindName[h.Kind]
			g.emit(Event{Kind: Died, At: p.Pos})
		}
		return
	}
}

func clamp(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }
