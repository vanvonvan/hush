// Package wave is the sound in the cave: a scalar wave equation on a grid of
// cells, stepped a few times a tick. Rock holds the field at zero and so
// reflects; moss lets waves in and drinks them; crystals are resonators that
// ring when the right note reaches them. The field is kept in layers that
// share the physics but not the cells' values, so the picture can colour each
// voice on its own: the player's three notes and everything else.
package wave

import (
	"math"
	"runtime"
	"sync"
)

// Layers of sound.
const (
	Low = iota
	Mid
	High
	Other // the hunters' own sounds
	Steps // the player's footsteps: heard by all, drawn faintly
	Layers
)

// C2 is the wave speed squared, in cells per step. The scheme is stable up
// to 0.5; a little under keeps high notes from ringing on the grid.
const C2 = 0.45

// Speed is how far sound goes in one step, in cells.
var Speed = math.Sqrt(C2)

// PerTick is how many steps the field takes each tick (1/60 s).
const PerTick = 4

// Omega is the angular speed, in radians a step, of a note whose waves are
// lambda cells long.
func Omega(lambda float64) float64 { return 2 * math.Pi * Speed / lambda }

// Material of a cell.
type Material uint8

const (
	Air Material = iota
	Rock
	Moss    // air that drinks sound
	Crystal // rock that rings
)

// Solid reports whether sound stops at m.
func (m Material) Solid() bool { return m == Rock || m == Crystal }

// Source is a sound being made: a small round patch of cells pushed in and
// out. A note keeps going until Stop is set (or Len steps have passed), then
// fades out over Fade steps.
type Source struct {
	X, Y   float64
	Layer  int
	Amp    float64 // how hard it pushes
	Omega  float64 // radians a step; 0 is a single soft thump
	Radius float64 // cells
	Len    int     // steps; 0 means until stopped
	Fade   int     // steps to fade in and out
	Stop   bool

	age     int
	stopAt  int
	done    bool
	cells   []int32
	weights []float32
}

// Done reports whether the sound has ended.
func (s *Source) Done() bool { return s.done }

// Field is the cave's sound.
type Field struct {
	W, H int
	Mat  []Material
	U, P [Layers][]float32 // now and one step ago

	// Glow is what each cell remembers of the waves that passed it: air
	// keeps a short trail, rock the light that fell on its face. It fades.
	Glow [Layers][]float32
	// Known is how well each cell is known; it fades much more slowly.
	Known []float32
	// Seen is the most light each cell has ever had: it never fades.
	Seen []float32

	Res []*Resonator

	// GlowKeep is how much of lit rock's light stays each tick.
	GlowKeep float32

	keep    []float32 // how much of each cell's motion is kept each step
	edge    []int32   // solid cells next to air
	edgeNb  [][4]int32
	inner   []int32 // rock a little way in from a face, lit by it
	innerOf []int32 // the face cell each one takes its light from
	innerW  []float32
	sources []*Source
	Step    int // steps taken
	workers int
}

// New makes a silent field over the given materials, laid out row by row.
func New(w, h int, mat []Material) *Field {
	f := &Field{W: w, H: h, Mat: mat, workers: max(1, min(runtime.NumCPU(), 8)), GlowKeep: rockKeep}
	n := w * h
	for l := range Layers {
		f.U[l] = make([]float32, n)
		f.P[l] = make([]float32, n)
		f.Glow[l] = make([]float32, n)
	}
	f.Known = make([]float32, n)
	f.Seen = make([]float32, n)
	f.keep = make([]float32, n)
	// The border is rock, whatever the map says.
	for x := range w {
		mat[x], mat[(h-1)*w+x] = Rock, Rock
	}
	for y := range h {
		mat[y*w], mat[y*w+w-1] = Rock, Rock
	}
	f.Remap()
	return f
}

// Remap reads the materials again after they change.
func (f *Field) Remap() {
	w, h := f.W, f.H
	f.edge, f.edgeNb = f.edge[:0], f.edgeNb[:0]
	for i, m := range f.Mat {
		switch m {
		case Moss:
			f.keep[i] = 0.82
		case Air:
			f.keep[i] = 0.9965
		default:
			f.keep[i] = 0
			for l := range Layers {
				f.U[l][i], f.P[l][i] = 0, 0
			}
		}
	}
	// Rock takes a little of each wave that hits it.
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			if f.Mat[i] != Air {
				continue
			}
			for _, j := range []int{i - 1, i + 1, i - w, i + w} {
				if f.Mat[j].Solid() {
					f.keep[i] = 0.985
					break
				}
			}
		}
	}
	// Moss drinks more the deeper in it you are: a sharp edge would echo.
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			if f.Mat[i] != Moss {
				continue
			}
			n := 0
			for _, j := range []int{i - 1, i + 1, i - w, i + w} {
				if f.Mat[j] != Moss {
					n++
				}
			}
			if n > 0 {
				f.keep[i] = 0.93
			}
		}
	}
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			if !f.Mat[i].Solid() {
				continue
			}
			var nb [4]int32
			k := 0
			for _, j := range []int{i - 1, i + 1, i - w, i + w} {
				if !f.Mat[j].Solid() {
					nb[k] = int32(j)
					k++
				}
			}
			if k == 0 {
				continue
			}
			for ; k < 4; k++ {
				nb[k] = -1
			}
			f.edge = append(f.edge, int32(i))
			f.edgeNb = append(f.edgeNb, nb)
		}
	}
	// Light falls a few cells into the rock from the nearest face.
	f.inner, f.innerOf, f.innerW = f.inner[:0], f.innerOf[:0], f.innerW[:0]
	src := make([]int32, w*h)
	dist := make([]int8, w*h)
	for i := range src {
		src[i] = -1
	}
	q := make([]int32, 0, len(f.edge)*4)
	for _, i := range f.edge {
		src[i] = i
		q = append(q, i)
	}
	for len(q) > 0 {
		c := q[0]
		q = q[1:]
		if dist[c] >= innerDepth {
			continue
		}
		for _, j := range []int32{c - 1, c + 1, c - int32(w), c + int32(w)} {
			if j < 0 || int(j) >= w*h || !f.Mat[j].Solid() || src[j] >= 0 {
				continue
			}
			src[j], dist[j] = src[c], dist[c]+1
			f.inner = append(f.inner, j)
			f.innerOf = append(f.innerOf, src[c])
			f.innerW = append(f.innerW, 1)
			q = append(q, j)
		}
	}
}

// innerDepth is how many cells into the rock the light reaches.
const innerDepth = 5

// Add starts a sound. Sources inside rock are moved to the nearest air.
func (f *Field) Add(s *Source) *Source {
	if s.Radius <= 0 {
		s.Radius = 1.5
	}
	if s.Fade <= 0 {
		s.Fade = 6
	}
	if !f.place(s) {
		s.done = true
		return s
	}
	f.sources = append(f.sources, s)
	return s
}

// Move puts a playing source somewhere else. Into rock, it stays put.
func (f *Field) Move(s *Source, x, y float64) {
	if math.Abs(x-s.X) < 0.35 && math.Abs(y-s.Y) < 0.35 {
		return
	}
	ox, oy, oc, ow := s.X, s.Y, s.cells, s.weights
	s.X, s.Y = x, y
	if !f.place(s) {
		s.X, s.Y, s.cells, s.weights = ox, oy, oc, ow
	}
}

// place finds the cells a source pushes, and how much each.
func (f *Field) place(s *Source) bool {
	s.cells, s.weights = nil, nil
	r := int(math.Ceil(s.Radius * 2))
	cx, cy := int(math.Floor(s.X)), int(math.Floor(s.Y))
	var sum float32
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if x < 1 || y < 1 || x >= f.W-1 || y >= f.H-1 {
				continue
			}
			i := y*f.W + x
			if f.Mat[i].Solid() {
				continue
			}
			dx, dy := float64(x)+0.5-s.X, float64(y)+0.5-s.Y
			wgt := float32(math.Exp(-(dx*dx + dy*dy) / (s.Radius * s.Radius)))
			if wgt < 0.02 {
				continue
			}
			s.cells = append(s.cells, int32(i))
			s.weights = append(s.weights, wgt)
			sum += wgt
		}
	}
	if sum == 0 {
		return false
	}
	for k := range s.weights {
		s.weights[k] /= sum
	}
	return true
}

// envelope is how loud a source is at its age.
func (s *Source) envelope() float64 {
	if s.Omega == 0 { // a thump: one smooth bump
		t := float64(s.age) / float64(s.Fade*2)
		if t >= 1 {
			s.done = true
			return 0
		}
		return math.Sin(math.Pi * t)
	}
	if s.Len > 0 && s.age >= s.Len && s.stopAt == 0 {
		s.Stop = true
	}
	if s.Stop && s.stopAt == 0 {
		s.stopAt = s.age
	}
	e := min(1, float64(s.age)/float64(s.Fade))
	if s.stopAt > 0 {
		r := 1 - float64(s.age-s.stopAt)/float64(s.Fade)
		if r <= 0 {
			s.done = true
			return 0
		}
		e = min(e, r)
	}
	return e * e * (3 - 2*e)
}

// push adds the sources' and resonators' sound for this step.
func (f *Field) push() {
	live := f.sources[:0]
	for _, s := range f.sources {
		e := s.envelope()
		if s.done {
			continue
		}
		v := s.Amp * e
		if s.Omega != 0 {
			v *= math.Sin(s.Omega * float64(s.age))
		} else {
			v *= 0.25 // a thump is all push, no back and forth
		}
		u := f.U[s.Layer]
		for k, i := range s.cells {
			u[i] += float32(v) * s.weights[k]
		}
		s.age++
		live = append(live, s)
	}
	f.sources = live
	for _, r := range f.Res {
		r.step(f)
	}
}

// Tick moves the sound on by one tick (PerTick steps) and updates the glow.
func (f *Field) Tick() {
	for range PerTick {
		f.push()
		f.step()
		f.Step++
	}
	f.glow()
}

// step is one leapfrog step of every layer, split into bands of rows.
func (f *Field) step() {
	w, h := f.W, f.H
	rows := h - 2
	n := f.workers
	if rows < 64 {
		n = 1
	}
	var wg sync.WaitGroup
	for b := range n {
		y0 := 1 + rows*b/n
		y1 := 1 + rows*(b+1)/n
		wg.Add(1)
		go func() {
			defer wg.Done()
			for l := range Layers {
				u, p := f.U[l], f.P[l]
				for y := y0; y < y1; y++ {
					row := y * w
					for i := row + 1; i < row+w-1; i++ {
						k := f.keep[i]
						if k == 0 {
							continue
						}
						c := u[i]
						lap := u[i-1] + u[i+1] + u[i-w] + u[i+w] - 4*c
						p[i] = c + k*(c-p[i]) + C2*lap
					}
				}
			}
		}()
	}
	wg.Wait()
	for l := range Layers {
		f.U[l], f.P[l] = f.P[l], f.U[l]
	}
}

// How fast the glow and the knowledge fade, per tick.
const (
	glowKeep  = 0.90  // trails in the air
	rockKeep  = 0.982 // lit rock
	knownKeep = 0.9985
	glowGain  = 3.0
)

// glow updates what the cells remember.
func (f *Field) glow() {
	n := f.W * f.H
	var wg sync.WaitGroup
	parts := f.workers
	for b := range parts {
		i0, i1 := n*b/parts, n*(b+1)/parts
		wg.Add(1)
		go func() {
			defer wg.Done()
			for l := range Layers {
				u, g := f.U[l], f.Glow[l]
				for i := i0; i < i1; i++ {
					v := g[i] * f.GlowKeep
					if f.keep[i] != 0 {
						v = g[i] * glowKeep
						a := u[i]
						if a < 0 {
							a = -a
						}
						if a *= glowGain; a > v {
							v = a
						}
					}
					g[i] = v
				}
			}
		}()
	}
	wg.Wait()
	// Rock faces take the light of the air beside them.
	for k, i := range f.edge {
		for l := range Layers {
			u := f.U[l]
			var m float32
			for _, j := range f.edgeNb[k] {
				if j < 0 {
					break
				}
				a := u[j]
				if a < 0 {
					a = -a
				}
				m = max(m, a)
			}
			if m *= glowGain * 2.2; m > f.Glow[l][i] {
				f.Glow[l][i] = m
			}
		}
	}
	for k, i := range f.inner {
		for l := range Layers {
			f.Glow[l][i] = f.Glow[l][f.innerOf[k]] * f.innerW[k]
		}
	}
	for i := range n {
		s := f.Glow[0][i] + f.Glow[1][i] + f.Glow[2][i] + f.Glow[3][i] + f.Glow[4][i]*0.3
		k := f.Known[i] * knownKeep
		if s > k {
			k = min(1, s)
		}
		f.Known[i] = k
		if s > f.Seen[i] {
			f.Seen[i] = min(1, s)
		}
	}
}

// At is the field of one layer at a point, read between cells.
func (f *Field) At(l int, x, y float64) float64 {
	x, y = x-0.5, y-0.5
	x, y = clampF(x, 0, float64(f.W-1)), clampF(y, 0, float64(f.H-1))
	x0, y0 := int(x), int(y)
	x1, y1 := min(x0+1, f.W-1), min(y0+1, f.H-1)
	fx, fy := x-float64(x0), y-float64(y0)
	u := f.U[l]
	a := float64(u[y0*f.W+x0])*(1-fx) + float64(u[y0*f.W+x1])*fx
	b := float64(u[y1*f.W+x0])*(1-fx) + float64(u[y1*f.W+x1])*fx
	return a*(1-fy) + b*fy
}

// Hear is what an ear at (x, y) picks up this instant over the layers in
// mask (bit l for layer l): the sound's energy, and the direction it is
// travelling in (the energy flux), not normalised. A listener finds the
// sound's source by going against the flux.
func (f *Field) Hear(x, y float64, mask int) (energy, fx, fy float64) {
	cx, cy := int(math.Floor(x)), int(math.Floor(y))
	if cx < 1 || cy < 1 || cx >= f.W-1 || cy >= f.H-1 {
		return 0, 0, 0
	}
	i := cy*f.W + cx
	w := f.W
	for l := range Layers {
		if mask&(1<<l) == 0 {
			continue
		}
		u, p := f.U[l], f.P[l]
		c := float64(u[i])
		v := c - float64(p[i]) // how fast it moves
		gx := (float64(u[i+1]) - float64(u[i-1])) / 2
		gy := (float64(u[i+w]) - float64(u[i-w])) / 2
		energy += v*v/C2 + gx*gx + gy*gy
		fx -= v * gx
		fy -= v * gy
	}
	return energy, fx, fy
}

// AllLayers is the mask for every layer.
const AllLayers = 1<<Layers - 1

// Energy is the total energy in a layer, for tests.
func (f *Field) Energy(l int) float64 {
	var e float64
	u, p := f.U[l], f.P[l]
	for i := range u {
		v := float64(u[i] - p[i])
		e += float64(u[i])*float64(u[i]) + v*v
	}
	return e
}

// Clear silences everything.
func (f *Field) Clear() {
	for l := range Layers {
		clear(f.U[l])
		clear(f.P[l])
		clear(f.Glow[l])
	}
	f.sources = f.sources[:0]
	for _, r := range f.Res {
		r.x, r.v = 0, 0
	}
}

func clampF(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }
