package game

import (
	"math"
	"math/rand/v2"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/wave"
)

// Bot plays like an attentive person: it decides a few times a second, sees
// a hunter only while sound lights it, goes from heart to heart singing
// each its note, creeps when something is near, throws stones to lead
// hunters off and hides in moss from a shrieker's call.
type Bot struct {
	Skill float64 // 0 to 1: how quick and careful
	rng   *rand.Rand

	in       Input
	wait     int // ticks till the next decision
	singing  int // the note being held, or -1
	holdLeft int
	flow     []int32
	flowTo   int
	seen     map[*Hunter]sighting // where and when it last saw each hunter
	pingIn   int
	hideTill float64
	threwAt  float64
}

// NewBot makes a bot.
func NewBot(seed uint64, skill float64) *Bot {
	return &Bot{Skill: skill, rng: rand.New(rand.NewPCG(seed, 99)), singing: -1, flowTo: -1, seen: map[*Hunter]sighting{}}
}

type sighting struct {
	at   cave.P
	when float64
}

// Play decides what to do this tick.
func (b *Bot) Play(g *Game) Input {
	in := b.in
	in.Throw = false
	if b.holdLeft > 0 {
		b.holdLeft--
		if b.holdLeft == 0 {
			in.Sing = [3]bool{}
			b.singing = -1
		}
		b.in = in
		return in
	}
	if b.wait > 0 {
		b.wait--
		return in
	}
	// A person reacts a few times a second, quicker when skilled.
	b.wait = int(12 - 6*b.Skill + b.rng.Float64()*4)
	in = Input{}
	p := g.P.Pos

	// What it can see: hunters lit by sound, remembered for a few seconds.
	for _, h := range g.Hunters {
		if h.Lit > 0.25 || (h.Kind == Sleeper && h.State != Sleep) || h.State == Inhale {
			b.seen[h] = sighting{h.Pos, g.Time}
		}
	}
	threat, td := (*Hunter)(nil), math.MaxFloat64
	sleeperNear := false
	for h, s := range b.seen {
		if g.Time-s.when > 5 {
			delete(b.seen, h)
			continue
		}
		d := s.at.Dist(p)
		if h.Kind == Sleeper && h.State == Sleep {
			sleeperNear = sleeperNear || d < 30
			continue
		}
		if h.Kind == Mimic {
			continue
		}
		if d < td {
			threat, td = h, d
		}
	}

	// A shrieker drawing breath nearby: into moss if there is some close.
	for _, h := range g.Hunters {
		if h.Kind == Shrieker && h.State == Inhale && h.Pos.Dist(p) < 70 {
			if m, ok := b.nearMoss(g, p, 12); ok {
				b.moveTo(g, &in, m, false)
				b.hideTill = g.Time + 1.5
				b.in = in
				return in
			}
		}
	}
	if g.Time < b.hideTill {
		b.in = in
		return in // keep still in the moss
	}

	// Something coming: throw a stone away from both, then get away.
	hunting := threat != nil && (threat.State == Hunt || threat.State == Lunge || threat.State == Listen)
	if threat != nil && (td < 18 || hunting && td < 26) {
		if (hunting || td < 18) && g.P.Stones > 0 && g.Time-b.threwAt > 2.5 && b.rng.Float64() < 0.4+0.5*b.Skill {
			b.threwAt = g.Time
			away := threat.Pos.Sub(p).Unit()
			side := cave.P{X: -away.Y, Y: away.X}
			if b.rng.IntN(2) == 0 {
				side = side.Scale(-1)
			}
			in.Throw = true
			in.Aim = threat.Pos.Add(side.Scale(25)).Add(away.Scale(10))
		}
		b.moveTo(g, &in, b.escape(g, threat.Pos), !(hunting && td < 16) && td > 7)
		b.in = in
		return in
	}

	// The next heart, or the way down.
	var target *Crystal
	best := int32(math.MaxInt32)
	dist := g.Map.Dist
	for _, c := range g.hearts() {
		if c.Awake {
			continue
		}
		// Nearest by walking from the player: use the start's map as a guide.
		near := g.nearestOpen(c.At, 2)
		d := int32(near.Dist(p))
		_ = dist
		if d < best {
			target, best = c, d
		}
	}
	if target == nil {
		b.moveTo(g, &in, g.Map.Exit, sleeperNear || threat != nil && td < 40)
		b.in = in
		return in
	}
	stand := g.nearestOpen(target.At, 3)
	if p.Dist(target.At) < 14 && g.lineOfSound(p, target.At) {
		// Sing to it with a full breath, unless something is close.
		if (threat == nil || td > 30) && !(sleeperNear && target.Note == wave.Low && b.rng.Float64() < 0.7) {
			in.Sing[target.Note] = true
			b.singing = target.Note
			b.holdLeft = int(g.Kit.Breath*60) + 4
			b.in = in
			return in
		}
	}
	b.moveTo(g, &in, stand, sleeperNear || threat != nil && td < 40)
	// Light the way now and then with a soft high note, to see.
	b.pingIn--
	if b.pingIn <= 0 && (threat == nil || td > 30) {
		in.Sing[wave.High] = true
		b.singing = wave.High
		b.holdLeft = 1
		b.pingIn = 18 + b.rng.IntN(12)
	}
	b.in = in
	return in
}

// escape is the open place about 16 cells off that is furthest from the
// danger, reached in a straight line.
func (b *Bot) escape(g *Game, danger cave.P) cave.P {
	p := g.P.Pos
	best, bs := p, -1.0
	for k := range 16 {
		a := float64(k) / 16 * 2 * math.Pi
		dir := cave.P{X: math.Cos(a), Y: math.Sin(a)}
		reach := 0.0
		for d := 1.0; d <= 16; d++ {
			if !g.fits(p.Add(dir.Scale(d)), g.P.Radius) {
				break
			}
			reach = d
		}
		q := p.Add(dir.Scale(reach))
		if s := q.Dist(danger) + reach*0.5; reach >= 4 && s > bs {
			best, bs = q, s
		}
	}
	return best
}

// moveTo sets the input to walk (or creep) along the cave towards to.
func (b *Bot) moveTo(g *Game, in *Input, to cave.P, creep bool) {
	c := g.cell(to)
	if c != b.flowTo || b.flow == nil {
		b.flow = g.flowField(to, float32(g.P.Radius)+0.8)
		b.flowTo = c
	}
	d := g.downhill(b.flow, g.P.Pos)
	if g.P.Pos.Dist(to) < 2 {
		d = cave.P{}
	}
	// A little wobble, as hands are not exact.
	j := (1 - b.Skill) * 0.3
	in.MoveX = d.X + (b.rng.Float64()-0.5)*j
	in.MoveY = d.Y + (b.rng.Float64()-0.5)*j
	in.Creep = creep
}

// nearMoss finds moss within r cells.
func (b *Bot) nearMoss(g *Game, p cave.P, r float64) (cave.P, bool) {
	best, bd := cave.P{}, math.MaxFloat64
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			q := cave.P{X: p.X + dx, Y: p.Y + dy}
			if g.inMoss(q) && g.clearAt(q) >= 1.5 {
				if d := q.Dist(p); d < bd {
					best, bd = q, d
				}
			}
		}
	}
	return best, bd < math.MaxFloat64
}

// lineOfSound reports whether nothing but air lies between a and b, up to
// the last few cells (b is inside a crystal).
func (g *Game) lineOfSound(a, b cave.P) bool {
	d := b.Sub(a)
	n := int(d.Len())
	for k := 1; k < n-4; k++ {
		q := a.Add(d.Scale(float64(k) / float64(n)))
		if !g.Map.Open(q) {
			return false
		}
	}
	return true
}

// Result is how a played dive went.
type Result struct {
	Won     bool
	Seconds float64
	Hearts  int
	Hits    int
	Cause   string
}

// PlayOut plays a dive with a bot until it ends or time runs out.
func PlayOut(g *Game, b *Bot, limit float64) Result {
	hits := 0
	for !g.Over && g.Time < limit {
		g.Step(b.Play(g))
		for _, e := range g.Events {
			if e.Kind == Hurt {
				hits++
				if Log != nil {
					Log("%.0fs hit: %s", g.Time, LastHit)
				}
			}
		}
	}
	cause := g.Cause
	if !g.Over {
		cause = "time"
	}
	return Result{Won: g.Won, Seconds: g.Time, Hearts: g.Hearts(), Hits: hits, Cause: cause}
}

// Log, if set, is told why each hit happened.
var Log func(format string, args ...any)
