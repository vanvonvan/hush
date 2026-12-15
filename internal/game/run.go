package game

import (
	"math/rand/v2"

	"github.com/vanvonvan/hush/internal/cave"
)

// Gift is something chosen between dives.
type Gift int

// The gifts.
const (
	GiftSoles Gift = iota
	GiftLungs
	GiftPouch
	GiftHide
	GiftArm
	GiftLinger
	GiftStill
	GiftMend
	GiftRest
	GiftSight
	GiftHeart
	NumGifts
)

// GiftInfo describes a gift.
type GiftInfo struct {
	Name, What string
	Max        int
}

// Gifts describes every gift.
var Gifts = [NumGifts]GiftInfo{
	GiftSoles:  {"Soft soles", "Your footsteps are a third quieter", 2},
	GiftLungs:  {"Deep lungs", "A full breath gathers in half the time", 1},
	GiftPouch:  {"Stone pouch", "Carry two more stones", 2},
	GiftHide:   {"Thick hide", "Take one more hit", 2},
	GiftArm:    {"Long arm", "Stones fly 40% further", 2},
	GiftLinger: {"Lingering light", "Lit rock stays lit twice as long", 2},
	GiftStill:  {"Faint scent", "Hunters smell you half as soon when you wait", 2},
	GiftMend:   {"Mend", "Heal every wound now", 9},
	GiftRest:   {"Slip away", "After a hit, hunters lose you for longer", 1},
	GiftSight:  {"Afterimage", "Hunters stay visible twice as long once lit", 1},
	GiftHeart:  {"Heart song", "Hearts wake 40% faster", 2},
}

// Run is a descent through the eight caves.
type Run struct {
	Seed   uint64        `json:"seed"`
	Depth  int           `json:"depth"` // the dive being played or next
	Gifts  [NumGifts]int `json:"gifts"`
	HP     int           `json:"hp"`
	Score  int           `json:"score"`
	Hits   int           `json:"hits"`
	Time   float64       `json:"time"` // seconds in the dark so far
	Daily  string        `json:"daily,omitempty"`
	Offer  [3]Gift       `json:"offer"`
	Choose bool          `json:"choose"` // a gift is waiting to be chosen
	Done   bool          `json:"done"`
	Won    bool          `json:"won"`
	Cause  string        `json:"cause,omitempty"`
}

// NewRun starts a run from a seed.
func NewRun(seed uint64) *Run {
	r := &Run{Seed: seed}
	r.HP = r.Kit().MaxHP
	return r
}

// DailySeed is the seed everyone shares on a day ("2026-12-15").
func DailySeed(day string) uint64 {
	var h uint64 = 1469598103934665603
	for _, c := range []byte("hush " + day) {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return h
}

// Kit is what the gifts so far add up to.
func (r *Run) Kit() Kit {
	k := DefaultKit()
	n := func(g Gift) float64 { return float64(r.Gifts[g]) }
	for range r.Gifts[GiftSoles] {
		k.Hush *= 0.66
	}
	k.Breath /= 1 + n(GiftLungs)
	k.MaxStones += 2 * r.Gifts[GiftPouch]
	k.MaxHP += r.Gifts[GiftHide]
	k.Throw *= 1 + 0.4*n(GiftArm)
	k.Glow *= 1 + n(GiftLinger)
	k.Scent /= 1 + n(GiftStill)
	k.Rest += 2 * n(GiftRest)
	k.Sight *= 1 + n(GiftSight)
	k.HeartGain *= 1 + 0.4*n(GiftHeart)
	return k
}

// Cave is the cave of the current dive.
func (r *Run) Cave() *cave.Map {
	return cave.Generate(r.Seed+uint64(r.Depth)*7919, CaveSpec(r.Depth))
}

// Start sets up the current dive.
func (r *Run) Start() *Game {
	g := New(r.Cave(), r.Depth, r.Kit())
	g.P.HP = max(1, min(r.HP, g.Kit.MaxHP))
	return g
}

// Finish takes a finished dive. After a cleared dive there is a gift to
// choose, unless the run is over.
func (r *Run) Finish(g *Game, hits int) {
	r.Time += g.Time
	r.Hits += hits
	r.HP = g.P.HP
	if !g.Won {
		r.Done = true
		r.Cause = g.Cause
		return
	}
	r.Score += DiveScore(r.Depth, g.Time, hits)
	r.Depth++
	if r.Depth >= Depths {
		r.Depth = Depths - 1
		r.Done, r.Won = true, true
		r.Score += 500 + 150*r.HP
		return
	}
	// Each new cave gives back one wound.
	r.HP = min(r.HP+1, r.Kit().MaxHP)
	r.offer()
}

// DiveScore is what clearing a dive is worth: more the deeper, the
// quicker and the cleaner.
func DiveScore(depth int, seconds float64, hits int) int {
	quick := max(0, 240-int(seconds))
	return 100*(depth+1) + quick - 40*hits
}

func (r *Run) offer() {
	rng := rand.New(rand.NewPCG(r.Seed, uint64(r.Depth)*31+uint64(r.Hits)))
	var pool []Gift
	for gft := range NumGifts {
		if r.Gifts[gft] >= Gifts[gft].Max {
			continue
		}
		if gft == GiftMend && r.HP >= r.Kit().MaxHP {
			continue
		}
		pool = append(pool, gft)
	}
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	for i := range r.Offer {
		r.Offer[i] = pool[i%len(pool)]
	}
	r.Choose = true
}

// Pick takes one of the offered gifts.
func (r *Run) Pick(i int) {
	if !r.Choose || i < 0 || i >= len(r.Offer) {
		return
	}
	gft := r.Offer[i]
	r.Choose = false
	if gft == GiftMend {
		r.HP = r.Kit().MaxHP
		return
	}
	r.Gifts[gft]++
	if gft == GiftHide {
		r.HP++
	}
}
