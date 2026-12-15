package game

import (
	"fmt"
	"math"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/wave"
)

// Kind is a kind of hunter. Each needs its own answer.
type Kind uint8

const (
	Drifter  Kind = iota // goes to what it hears: decoys and silence
	Sleeper              // huge, asleep; loud low notes wake it: sing high near it
	Shrieker             // calls, and hears its call come back off you: hide when it calls
	Mimic                // sings your notes back: use it to lure the others
	Skitter              // small, fast, in packs, hears footsteps: creep
	NumKinds
)

// KindName names the hunters for the screen.
var KindName = [NumKinds]string{"Drifter", "Sleeper", "Shrieker", "Mimic", "Skitter"}

// State is what a hunter is doing.
type State uint8

const (
	Wander State = iota
	Listen       // heard something; turns towards it
	Hunt         // going to where it heard it
	Search       // there, sniffing about
	Sleep
	Wake   // stirring: a moment to get away
	Inhale // a shrieker about to call
	Lunge  // a shrieker that heard you, rushing
	Stunned
	Echo // a mimic about to sing back
)

// What each kind is like.
type kindInfo struct {
	radius  float64
	wander  float64 // speed, cells a second
	hunt    float64
	hear    float64 // the quietest sound energy it notices
	sense   float64 // it knows you are there within this, sound or not
	harmful bool
	// Its own small sounds, which give it away: every click seconds or so.
	click, clickAmp float64
}

var kinds = [NumKinds]kindInfo{
	Drifter:  {radius: 2.2, wander: 7, hunt: 12, hear: 2.5e-4, sense: 0, harmful: true, click: 2.2, clickAmp: 0.5},
	Sleeper:  {radius: 4.2, wander: 0, hunt: 24, hear: 1.6e-3, sense: 0, harmful: true, click: 3.5, clickAmp: 0.7},
	Shrieker: {radius: 2.6, wander: 4, hunt: 30, hear: 6e-4, sense: 0, harmful: true},
	Mimic:    {radius: 2.0, wander: 0, hunt: 0, hear: 2.5e-4, sense: 0, harmful: true},
	Skitter:  {radius: 1.1, wander: 13, hunt: 22, hear: 1.2e-4, sense: 0.5, harmful: true, click: 0.9, clickAmp: 0.25},
}

// Hunter is one creature of the dark.
type Hunter struct {
	Kind   Kind
	Pos    cave.P
	Vel    cave.P
	Radius float64
	State  State
	Home   cave.P
	Goal   cave.P
	Face   float64
	Timer  float64 // seconds left in the state
	Lit    float64 // how visible it is: sound on it, fading
	Ear    float64 // what it hears, smoothed
	Calls  int     // shrieks made
	OnYou  float64 // a shrieker: how much of its last call fell on you

	heard int // the last noise it acted on
	// Why: what it last went after, for logs.
	Why     string
	WhyDist float64
	echo    int // the note a mimic will sing back
	flow    []int32
	flowTo  int
	stuck   float64
	clickIn float64
	Calm    float64 // seconds before it can hurt again
	SeenAt  float64 // when it was last lit enough to see
}

// Noise is a sound something made, for the hunters to work out where a
// sound came from. Whether they hear it at all is up to the field.
type Noise struct {
	ID    int
	At    cave.P
	Tick  int
	Loud  float64
	Layer int
	By    int // the hunter that made it, or one of the By... values below
	What  string
}

// Who made a noise, when no hunter did.
const (
	ByPlayer  = -1
	ByRoar    = -2 // a sleeper waking: hunters ignore it
	ByStone   = -3
	ByCrystal = -4
)

// lures reports whether hunters go after a noise: everything but each
// other's calls. A mimic's song is meant to fool them, so it does.
func (g *Game) lures(n Noise) bool {
	if n.By >= 0 {
		return g.Hunters[n.By].Kind == Mimic
	}
	return n.By != ByRoar
}

// noise records a sound.
func (g *Game) noise(at cave.P, loud float64, layer, by int) {
	g.nextNoise++
	what := map[int]string{ByPlayer: "player", ByRoar: "roar", ByStone: "stone", ByCrystal: "crystal"}[by]
	if by == ByPlayer {
		what = fmt.Sprintf("player layer %d loud %.2f", layer, loud)
	}
	g.Noises = append(g.Noises, Noise{ID: g.nextNoise, At: at, Tick: g.Ticks, Loud: loud, Layer: layer, By: by, What: what})
}

// ticksPerCell is how long sound takes to cross a cell, in ticks.
var ticksPerCell = 1 / (wave.Speed * wave.PerTick)

// source works out which noise a hunter at p is hearing now: one that has
// had time to arrive, not long ago, and the loudest of those from here.
func (g *Game) source(h *Hunter, self int) (Noise, bool) {
	best, bs := Noise{}, 0.0
	for _, n := range g.Noises {
		if n.ID <= h.heard || n.By == self || !g.lures(n) {
			continue
		}
		d := n.At.Dist(h.Pos)
		age := float64(g.Ticks - n.Tick)
		arrive := d * ticksPerCell
		if age+6 < arrive || age > arrive*2.5+70 {
			continue
		}
		if s := n.Loud / math.Sqrt(d+4); s > bs {
			best, bs = n, s
		}
	}
	return best, bs > 0
}

// Heard is what hunters listen to: the player's notes and steps, stones,
// crystals, and a mimic's copies.
const Heard = 1<<wave.Low | 1<<wave.Mid | 1<<wave.High | 1<<wave.Steps

// NewHunter puts a hunter of kind k at p.
func NewHunter(k Kind, p cave.P) *Hunter {
	h := &Hunter{Kind: k, Pos: p, Home: p, Goal: p, Radius: kinds[k].radius, flowTo: -1}
	switch k {
	case Sleeper:
		h.State = Sleep
	case Mimic:
		h.State = Wander
	case Shrieker:
		h.Timer = 3
	}
	return h
}

// stepHunters moves every hunter on by a tick.
func (g *Game) stepHunters() {
	for i, h := range g.Hunters {
		g.stepHunter(i, h)
	}
	// Forget noises nobody can still be hearing.
	keep := g.Noises[:0]
	for _, n := range g.Noises {
		if g.Ticks-n.Tick < 600 {
			keep = append(keep, n)
		}
	}
	g.Noises = keep
}

func (g *Game) stepHunter(i int, h *Hunter) {
	info := kinds[h.Kind]
	// Hunters listen to everything but each other: their own clicks and
	// calls are in the last layer.
	e, _, _ := g.F.Hear(h.Pos.X, h.Pos.Y, Heard)
	h.Ear = h.Ear*0.85 + e*0.15
	// Seen: any sound on its body lights it, and it fades after.
	all, _, _ := g.F.Hear(h.Pos.X, h.Pos.Y, wave.AllLayers)
	lit := math.Min(1, math.Sqrt(all)*9)
	h.Lit = math.Max(h.Lit*math.Pow(0.975, 1/g.Kit.Sight), lit)
	if lit > 0.25 {
		h.SeenAt = g.Time
	}
	h.Timer -= Dt
	h.Calm -= Dt
	if info.click > 0 {
		h.clickIn -= Dt
		if h.clickIn <= 0 {
			h.clickIn = info.click * (0.7 + 0.6*g.rng.Float64())
			amp := info.clickAmp
			if h.State == Hunt {
				amp *= 1.6 // eager
			}
			if h.Kind == Sleeper && h.State == Sleep {
				// A slow breath, deep and soft.
				g.F.Add(&wave.Source{X: h.Pos.X, Y: h.Pos.Y, Layer: wave.Other, Amp: amp, Omega: wave.Omega(24), Len: 20, Fade: 20, Radius: 2.5})
			} else {
				g.F.Add(&wave.Source{X: h.Pos.X, Y: h.Pos.Y, Layer: wave.Other, Amp: amp * 2, Radius: 1, Fade: 3})
			}
			g.emit(Event{Kind: Click, At: h.Pos, Note: int(h.Kind)})
		}
	}

	if h.State == Stunned {
		h.Vel = cave.P{}
		if h.Timer <= 0 {
			// It lost you in the struggle: off it goes.
			h.State = Wander
			h.Goal = g.wanderGoal(h)
			h.Timer = 6
			h.heard = g.nextNoise
			if h.Kind == Sleeper {
				h.State = Wander // home to sleep
			}
		}
		return
	}

	heard := false
	var src Noise
	if h.Ear > info.hear*g.dull() {
		src, heard = g.source(h, i)
	}
	near := info.sense > 0 && h.Pos.Dist(g.P.Pos) < info.sense+h.Radius+g.P.Radius

	switch h.Kind {
	case Sleeper:
		g.stepSleeper(h, heard, src)
	case Shrieker:
		g.stepShrieker(i, h, heard, src, near)
	case Mimic:
		g.stepMimic(i, h, heard, src)
	default:
		g.stepDrifter(h, heard, src, near)
	}
}

// hearAt turns a heard noise into a place to go, with an error that grows
// with distance: nobody is sure where a sound came from.
func (g *Game) hearAt(h *Hunter, n Noise) cave.P {
	h.heard = n.ID
	d := n.At.Dist(h.Pos)
	h.Why, h.WhyDist = n.What, d
	s := d * 0.08
	p := cave.P{X: n.At.X + g.rng.NormFloat64()*s, Y: n.At.Y + g.rng.NormFloat64()*s}
	return g.nearestOpen(p, h.Radius)
}

func (g *Game) stepDrifter(h *Hunter, heard bool, src Noise, near bool) {
	info := kinds[h.Kind]
	if near {
		h.Goal = g.P.Pos
		h.State = Hunt
		h.Timer = 2
		h.Why, h.WhyDist = "smell", h.Pos.Dist(g.P.Pos)
	}
	if heard {
		h.Goal = g.hearAt(h, src)
		if h.State == Wander {
			h.State = Listen
			h.Timer = 0.35
		} else {
			h.State = Hunt
			h.Timer = 12
		}
	}
	switch h.State {
	case Wander:
		if h.Timer <= 0 || g.goTo(h, h.Goal, info.wander) {
			h.Goal = g.wanderGoal(h)
			h.Timer = h.Pos.Dist(h.Goal)/info.wander*1.6 + 3
		}
	case Listen:
		h.Vel = h.Vel.Scale(0.85)
		h.Face = math.Atan2(h.Goal.Y-h.Pos.Y, h.Goal.X-h.Pos.X)
		if h.Timer <= 0 {
			h.State = Hunt
			h.Timer = 12
		}
	case Hunt:
		if g.goTo(h, h.Goal, info.hunt) || h.Timer <= 0 {
			h.State = Search
			h.Timer = 2.5
		}
	case Search:
		// Snuffle round the spot.
		if h.Pos.Dist(h.Goal) < 1.5 {
			a := g.rng.Float64() * 2 * math.Pi
			h.Goal = g.nearestOpen(cave.P{X: h.Pos.X + math.Cos(a)*6, Y: h.Pos.Y + math.Sin(a)*6}, h.Radius)
		}
		g.goTo(h, h.Goal, info.wander)
		if h.Timer <= 0 {
			h.State = Wander
			h.Goal = g.wanderGoal(h)
			h.Timer = 12
		}
	}
}

func (g *Game) stepSleeper(h *Hunter, heard bool, src Noise) {
	info := kinds[Sleeper]
	switch h.State {
	case Sleep:
		h.Vel = cave.P{}
		if heard {
			h.Goal = g.hearAt(h, src)
			h.State = Wake
			h.Timer = 0.9
			g.emit(Event{Kind: Woke, At: h.Pos})
		}
	case Wake:
		h.Face = math.Atan2(h.Goal.Y-h.Pos.Y, h.Goal.X-h.Pos.X)
		if h.Timer <= 0 {
			h.State = Hunt
			h.Timer = 8
			g.F.Add(&wave.Source{X: h.Pos.X, Y: h.Pos.Y, Layer: wave.Other, Amp: 2.2, Omega: wave.Omega(22), Len: 60, Fade: 30, Radius: 2.5})
			g.noise(h.Pos, 2.2, wave.Other, ByRoar)
			g.emit(Event{Kind: Roar, At: h.Pos})
		}
	case Hunt:
		if heard {
			h.Goal = g.hearAt(h, src)
			h.Timer = max(h.Timer, 4)
		}
		if g.goTo(h, h.Goal, info.hunt) || h.Timer <= 0 {
			h.State = Search
			h.Timer = 3
		}
	case Search:
		h.Vel = h.Vel.Scale(0.9)
		if heard {
			h.Goal = g.hearAt(h, src)
			h.State = Hunt
			h.Timer = 6
		} else if h.Timer <= 0 {
			h.State = Wander // home to sleep
		}
	case Wander:
		if heard {
			h.Goal = g.hearAt(h, src)
			h.State = Hunt
			h.Timer = 6
		} else if g.goTo(h, h.Home, 7) {
			h.State = Sleep
		}
	}
}

// Shriek timing.
const (
	shriekEvery  = 5.0
	inhaleTime   = 1.0
	shriekLambda = 8.0
)

func (g *Game) stepShrieker(i int, h *Hunter, heard bool, src Noise, near bool) {
	info := kinds[Shrieker]
	switch h.State {
	case Wander, Search:
		if heard && src.By != i {
			h.Goal = g.hearAt(h, src)
		}
		if h.Pos.Dist(h.Goal) < 2 {
			h.Goal = g.wanderGoal(h)
		}
		g.goTo(h, h.Goal, info.wander)
		if h.Timer <= 0 || near {
			h.State = Inhale
			h.Timer = inhaleTime
			g.emit(Event{Kind: Inhaling, At: h.Pos})
		}
	case Inhale:
		h.Vel = h.Vel.Scale(0.8)
		if h.Timer <= 0 {
			h.State = Wander
			h.Timer = shriekEvery + g.rng.Float64()*2
			h.Calls++
			h.echo = g.Ticks // when the call went out
			h.OnYou = 0
			g.F.Add(&wave.Source{X: h.Pos.X, Y: h.Pos.Y, Layer: wave.Other, Amp: 2.4, Omega: wave.Omega(shriekLambda), Len: 20, Fade: 20, Radius: 1.8})
			g.noise(h.Pos, 2.4, wave.Other, i)
			g.emit(Event{Kind: Shriek, At: h.Pos})
		}
	case Lunge:
		if g.goTo(h, h.Goal, info.hunt) || h.Timer <= 0 {
			h.State = Search
			h.Timer = 2 + shriekEvery
		}
	}
	// Its own call, coming back off you: if it reaches you loud and you
	// are not in moss, it knows where you are.
	if h.State == Wander && h.echo > 0 {
		e, _, _ := g.F.Hear(g.P.Pos.X, g.P.Pos.Y, 1<<wave.Other)
		h.OnYou = math.Max(h.OnYou, e)
		age := float64(g.Ticks - h.echo)
		d := g.P.Pos.Dist(h.Pos)
		if age > 2*d*ticksPerCell+8 {
			h.echo = 0
			if h.OnYou > echoNeed && !g.inMoss(g.P.Pos) {
				h.State = Lunge
				h.Goal = g.P.Pos
				h.Timer = 2.5
				g.emit(Event{Kind: Spotted, At: h.Pos})
			}
		}
	}
}

// echoNeed is how much of a shriek must fall on you for it to hear you.
const echoNeed = 1e-3

func (g *Game) stepMimic(i int, h *Hunter, heard bool, src Noise) {
	h.Vel = cave.P{}
	switch h.State {
	case Wander:
		// It answers only the player's notes, not footsteps or stones.
		if heard && src.By == ByPlayer && src.Layer <= wave.High && src.Loud > 0.3 {
			h.heard = src.ID
			h.echo = src.Layer
			h.State = Echo
			h.Timer = 0.8
		} else if heard {
			h.heard = src.ID
		}
	case Echo:
		if h.Timer <= 0 {
			n := h.echo
			steps := int(pingPeriods * Lambda[n] / wave.Speed)
			// In the very colour of your note: it is a good mimic.
			g.F.Add(&wave.Source{X: h.Pos.X, Y: h.Pos.Y, Layer: n, Omega: wave.Omega(Lambda[n]),
				Amp: noteAmp[n] * 1.6 * 1.3, Radius: 1.4, Len: steps / 2, Fade: steps / 2})
			g.noise(h.Pos, 1.3, n, i)
			g.emit(Event{Kind: Mimicked, At: h.Pos, Note: n})
			h.State = Wander
			h.Timer = 0
		}
	}
}

// core is the hard middle of a hunter of radius r: they are soft and
// squeeze through any gap the player can.
func core(r float64) float64 { return math.Min(r*0.5, 0.45) }

// goTo walks h towards goal along the cave, at speed. It reports whether
// it has got there.
func (g *Game) goTo(h *Hunter, goal cave.P, speed float64) bool {
	if h.Pos.Dist(goal) < 1.2 {
		h.Vel = h.Vel.Scale(0.8)
		return true
	}
	gi := g.cell(goal)
	if gi != h.flowTo || h.flow == nil {
		h.flow = g.flowField(goal, 1)
		h.flowTo = gi
	}
	// Head for the lowest of the cells round it, a few cells ahead.
	dir := g.downhill(h.flow, h.Pos)
	if dir == (cave.P{}) {
		dir = cave.P{X: goal.X - h.Pos.X, Y: goal.Y - h.Pos.Y}.Unit()
	}
	want := dir.Scale(speed)
	h.Vel = cave.P{X: h.Vel.X + (want.X-h.Vel.X)*0.2, Y: h.Vel.Y + (want.Y-h.Vel.Y)*0.2}
	next := cave.P{X: h.Pos.X + h.Vel.X*Dt, Y: h.Pos.Y + h.Vel.Y*Dt}
	if g.fits(next, core(h.Radius)) {
		h.Pos = next
		h.stuck = 0
	} else {
		// Blocked on a corner: step to the middle of the next cell on the
		// path, which is always open.
		h.stuck += Dt
		c := g.nextCell(h.flow, h.Pos)
		to := cave.P{X: float64(c%g.Map.W) + 0.5, Y: float64(c/g.Map.W) + 0.5}
		d := to.Sub(h.Pos)
		if l := d.Len(); l > 0 {
			h.Pos = h.Pos.Add(d.Scale(math.Min(1, speed*Dt/l)))
		}
		if h.stuck > 3 {
			h.stuck = 0
			return true // give up on this goal
		}
	}
	if s := math.Hypot(h.Vel.X, h.Vel.Y); s > 0.5 {
		h.Face = math.Atan2(h.Vel.Y, h.Vel.X)
	}
	return false
}

// wanderGoal picks somewhere for a hunter to wander to: mostly near home,
// sometimes anywhere, and sometimes near the player, whom they can smell
// faintly. Nowhere is safe for ever.
func (g *Game) wanderGoal(h *Hunter) cave.P {
	for range 60 {
		var p cave.P
		roll := g.rng.Float64()
		if roll < g.Scent() {
			a := g.rng.Float64() * 2 * math.Pi
			r := g.rng.Float64() * math.Max(3, 25-g.P.Still*0.5)
			p = cave.P{X: g.P.Pos.X + math.Cos(a)*r, Y: g.P.Pos.Y + math.Sin(a)*r}
		} else if roll < 0.65 {
			a := g.rng.Float64() * 2 * math.Pi
			r := 10 + g.rng.Float64()*45
			p = cave.P{X: h.Home.X + math.Cos(a)*r, Y: h.Home.Y + math.Sin(a)*r}
		} else {
			p = cave.P{X: g.rng.Float64() * float64(g.Map.W), Y: g.rng.Float64() * float64(g.Map.H)}
		}
		if g.clearAt(p) >= h.Radius+0.5 {
			return p
		}
	}
	return h.Home
}

func (g *Game) cell(p cave.P) int {
	x := max(0, min(g.Map.W-1, int(p.X)))
	y := max(0, min(g.Map.H-1, int(p.Y)))
	return y*g.Map.W + x
}

// clearAt is how far a point is from rock, in cells.
func (g *Game) clearAt(p cave.P) float64 { return float64(g.clear[g.cell(p)]) }

// nearestOpen is the nearest point to p with room for a body of radius r.
func (g *Game) nearestOpen(p cave.P, r float64) cave.P {
	if g.clearAt(p) >= r+0.3 {
		return p
	}
	for d := 1.0; d < 40; d++ {
		for a := range 16 {
			t := float64(a) / 16 * 2 * math.Pi
			q := cave.P{X: p.X + math.Cos(t)*d, Y: p.Y + math.Sin(t)*d}
			if g.clearAt(q) >= r+0.3 {
				return q
			}
		}
	}
	return p
}

// flowField is the walking distance to goal from every cell at least need
// cells from rock; -1 where there is none.
func (g *Game) flowField(goal cave.P, need float32) []int32 {
	w := g.Map.W
	d := make([]int32, len(g.clear))
	for i := range d {
		d[i] = -1
	}
	s := g.cell(g.nearestOpen(goal, float64(need)-0.3))
	d[s] = 0
	q := []int32{int32(s)}
	for len(q) > 0 {
		c := q[0]
		q = q[1:]
		for _, j := range [4]int32{c - 1, c + 1, c - int32(w), c + int32(w)} {
			if j >= 0 && int(j) < len(d) && d[j] < 0 && g.clear[j] >= need {
				d[j] = d[c] + 1
				q = append(q, j)
			}
		}
	}
	return d
}

// nextCell is the neighbouring cell one step down the path from p.
func (g *Game) nextCell(flow []int32, p cave.P) int {
	w := g.Map.W
	c := g.cell(p)
	best := c
	for _, d := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
		x, y := c%w+d[0], c/w+d[1]
		if x < 0 || y < 0 || x >= w || y >= g.Map.H {
			continue
		}
		j := y*w + x
		if flow[j] >= 0 && (flow[best] < 0 || flow[j] < flow[best]) {
			best = j
		}
	}
	return best
}

// downhill is the way down the flow field from p: follow the path a few
// cells ahead, through neighbours only, and head for where it gets to.
func (g *Game) downhill(flow []int32, p cave.P) cave.P {
	w := g.Map.W
	c := g.cell(p)
	if flow[c] < 0 {
		// Somewhere too tight for the map: find the nearest cell on it.
		best, bd := -1, math.MaxFloat64
		for dy := -6; dy <= 6; dy++ {
			for dx := -6; dx <= 6; dx++ {
				x, y := c%w+dx, c/w+dy
				if x < 0 || y < 0 || x >= w || y >= g.Map.H || flow[y*w+x] < 0 {
					continue
				}
				if d := float64(dx*dx + dy*dy); d < bd {
					best, bd = y*w+x, d
				}
			}
		}
		if best < 0 {
			return cave.P{}
		}
		c = best
	} else {
		for range 4 {
			next := c
			for _, d := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
				x, y := c%w+d[0], c/w+d[1]
				if x < 0 || y < 0 || x >= w || y >= g.Map.H {
					continue
				}
				j := y*w + x
				// Diagonals only where both sides are open.
				if d[0] != 0 && d[1] != 0 && (flow[c/w*w+x] < 0 || flow[y*w+c%w] < 0) {
					continue
				}
				if flow[j] >= 0 && flow[j] < flow[next] {
					next = j
				}
			}
			if next == c {
				break
			}
			c = next
		}
	}
	t := cave.P{X: float64(c%w) + 0.5, Y: float64(c/w) + 0.5}
	return t.Sub(p).Unit()
}

// inMoss reports whether p is in moss.
func (g *Game) inMoss(p cave.P) bool { return g.Map.Mat[g.cell(p)] == wave.Moss }

// Scent is how likely a wandering hunter is to head for the player's
// smell. It grows the longer the player keeps still: hiding works for a
// while, waiting for ever doesn't.
func (g *Game) Scent() float64 { return 0.1 + 0.8*math.Min(1, g.P.Still*g.Kit.Scent/50) }

// Note is the note a mimic is about to sing back.
func (h *Hunter) Note() int { return h.echo }

// dull is how much harder the hunters of this depth are to wake: the
// first caves forgive more.
func (g *Game) dull() float64 { return max(1, 2.4-0.35*float64(g.Depth)) }
