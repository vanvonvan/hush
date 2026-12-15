// Package cave makes the caves: rock, open chambers and tunnels, moss in the
// hollows, singing crystals in the walls, where you come in and the way down.
package cave

import (
	"math"
	"math/rand/v2"

	"github.com/vanvonvan/hush/internal/wave"
)

// P is a point in cells.
type P struct{ X, Y float64 }

// Dist is the distance between two points.
func (a P) Dist(b P) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// Add, Sub and Scale are vector sums.
func (a P) Add(b P) P         { return P{a.X + b.X, a.Y + b.Y} }
func (a P) Sub(b P) P         { return P{a.X - b.X, a.Y - b.Y} }
func (a P) Scale(k float64) P { return P{a.X * k, a.Y * k} }
func (a P) Len() float64      { return math.Hypot(a.X, a.Y) }

// Unit is a in length 1, or zero.
func (a P) Unit() P {
	l := a.Len()
	if l == 0 {
		return a
	}
	return P{a.X / l, a.Y / l}
}

// Crystal is a cluster of crystal in a wall, tuned to one of the three notes.
type Crystal struct {
	At     P
	Radius float64
	Note   int  // wave.Low, wave.Mid or wave.High
	Heart  bool // one of the three that open the way down
}

// Map is one cave.
type Map struct {
	W, H     int
	Mat      []wave.Material
	Start    P
	Exit     P
	Crystals []Crystal
	Seed     uint64
	// Shape is how rocky each cell is, smoothly: rock is over a half. The
	// walls are drawn from it, so they are curves and not steps.
	Shape []float32
	// Dist is how far each open cell is from the start, walking; -1 in rock.
	Dist []int32
}

// Spec says what kind of cave to make.
type Spec struct {
	W, H  int
	Open  float64 // how much of the coarse grid starts open, about 0.5
	Moss  int     // moss patches
	Extra int     // crystals besides the three hearts
}

// coarse is the scale of the first sketch: one sketch cell is this many cells.
const coarse = 4

// Generate makes a cave from a seed. The same seed and spec give the same cave.
func Generate(seed uint64, s Spec) *Map {
	r := rand.New(rand.NewPCG(seed, seed^0x5bd1e995))
	for attempt := 0; ; attempt++ {
		m := try(r, s)
		if m != nil || attempt > 40 {
			if m == nil {
				m = fallback(s)
			}
			m.Seed = seed
			return m
		}
	}
}

func try(r *rand.Rand, s Spec) *Map {
	cw, ch := s.W/coarse, s.H/coarse
	// 1. A coarse sketch, smoothed by the cave rule.
	g := make([]bool, cw*ch) // true is rock
	for y := range ch {
		for x := range cw {
			edge := x < 2 || y < 2 || x >= cw-2 || y >= ch-2
			g[y*cw+x] = edge || r.Float64() > s.Open
		}
	}
	for range 5 {
		n := make([]bool, len(g))
		for y := range ch {
			for x := range cw {
				c := 0
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						xx, yy := x+dx, y+dy
						if xx < 0 || yy < 0 || xx >= cw || yy >= ch || g[yy*cw+xx] {
							c++
						}
					}
				}
				n[y*cw+x] = c >= 5 || x < 1 || y < 1 || x >= cw-1 || y >= ch-1
			}
		}
		g = n
	}
	connect(r, g, cw, ch)
	// 2. Up to full size: blur the sketch, add fine noise, cut at the middle.
	w, h := s.W, s.H
	v := make([]float64, w*h)
	for y := range h {
		for x := range w {
			fx, fy := (float64(x)+0.5)/coarse-0.5, (float64(y)+0.5)/coarse-0.5
			x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
			tx, ty := fx-float64(x0), fy-float64(y0)
			tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
			at := func(a, b int) float64 {
				a, b = max(0, min(cw-1, a)), max(0, min(ch-1, b))
				if g[b*cw+a] {
					return 1
				}
				return 0
			}
			v[y*w+x] = (at(x0, y0)*(1-tx)+at(x0+1, y0)*tx)*(1-ty) + (at(x0, y0+1)*(1-tx)+at(x0+1, y0+1)*tx)*ty
		}
	}
	v = blur(blur(v, w, h, 3), w, h, 3)
	nz := newNoise(r.Uint64())
	mat := make([]wave.Material, w*h)
	shape := make([]float32, w*h)
	for y := range h {
		for x := range w {
			n := nz.at(float64(x)/9, float64(y)/9)*0.22 + nz.at(float64(x)/3.5, float64(y)/3.5)*0.08
			sv := v[y*w+x] + n
			if x < 2 || y < 2 || x >= w-2 || y >= h-2 {
				sv = 1
			}
			shape[y*w+x] = float32(sv)
			if sv > 0.5 {
				mat[y*w+x] = wave.Rock
			}
		}
	}
	m := &Map{W: w, H: h, Mat: mat, Shape: shape}
	// 3. Keep the biggest open region; wall up the rest.
	if !m.keepLargest() {
		return nil
	}
	open := 0
	for _, c := range m.Mat {
		if c == wave.Air {
			open++
		}
	}
	if float64(open) < float64(w*h)*0.3 {
		return nil
	}
	// 4. Start in a roomy place near one end, exit as far away as it gets.
	m.Start = m.roomy(r, func(p P) float64 { return -p.X - p.Y*0.3 })
	m.Dist = m.walk(m.Start)
	far, best := m.Start, int32(0)
	for i, d := range m.Dist {
		p := P{float64(i % w), float64(i / w)}
		if d > best && m.space(p) >= 4 {
			far, best = p, d
		}
	}
	if best < int32(w) {
		return nil
	}
	m.Exit = far
	// 5. Three hearts spread out between the two, then the other crystals.
	for note := range 3 {
		c, ok := m.placeCrystal(r, note, true)
		if !ok {
			return nil
		}
		m.Crystals = append(m.Crystals, c)
	}
	for range s.Extra {
		if c, ok := m.placeCrystal(r, r.IntN(3), false); ok {
			m.Crystals = append(m.Crystals, c)
		}
	}
	// 6. Moss in patches, never on the start or the exit.
	for range s.Moss {
		m.placeMoss(r)
	}
	// 7. Crystals can wall off a pocket: fill those with rock.
	m.Dist = m.walk(m.Start)
	for i, c := range m.Mat {
		if !c.Solid() && m.Dist[i] < 0 {
			m.Mat[i] = wave.Rock
			m.Shape[i] = 1
		}
	}
	return m
}

// connect joins every open region of the sketch to the others with a
// wandering tunnel, so the cave is chambers and passages, not one hall.
func connect(r *rand.Rand, g []bool, cw, ch int) {
	for range 64 {
		label := make([]int, len(g))
		var cells [][]int
		for i := range g {
			if g[i] || label[i] != 0 {
				continue
			}
			id := len(cells) + 1
			var mine []int
			st := []int{i}
			label[i] = id
			for len(st) > 0 {
				c := st[len(st)-1]
				st = st[:len(st)-1]
				mine = append(mine, c)
				for _, j := range []int{c - 1, c + 1, c - cw, c + cw} {
					if j >= 0 && j < len(g) && !g[j] && label[j] == 0 {
						label[j] = id
						st = append(st, j)
					}
				}
			}
			cells = append(cells, mine)
		}
		if len(cells) <= 1 {
			return
		}
		// Join the smallest region to the nearest cell of any other.
		small := 0
		for i := range cells {
			if len(cells[i]) < len(cells[small]) {
				small = i
			}
		}
		if len(cells[small]) < 6 {
			for _, c := range cells[small] {
				g[c] = true // too small to be a chamber
			}
			continue
		}
		from := cells[small][r.IntN(len(cells[small]))]
		best, bd := -1, math.MaxInt
		for i := range g {
			if g[i] || label[i] == small+1 {
				continue
			}
			dx, dy := i%cw-from%cw, i/cw-from/cw
			if d := dx*dx + dy*dy; d < bd {
				best, bd = i, d
			}
		}
		x, y := from%cw, from/cw
		tx, ty := best%cw, best/cw
		for x != tx || y != ty {
			if r.Float64() < 0.25 { // wander a little
				if r.IntN(2) == 0 {
					y += r.IntN(3) - 1
				} else {
					x += r.IntN(3) - 1
				}
			} else if abs(tx-x) > abs(ty-y) {
				x += sign(tx - x)
			} else {
				y += sign(ty - y)
			}
			x, y = max(2, min(cw-3, x)), max(2, min(ch-3, y))
			g[y*cw+x] = false
			if r.Float64() < 0.5 { // tunnels one or two cells wide
				g[y*cw+min(cw-3, x+1)] = false
			}
		}
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func sign(a int) int {
	switch {
	case a > 0:
		return 1
	case a < 0:
		return -1
	}
	return 0
}

// blur is a box blur of radius rad, across then down.
func blur(v []float64, w, h, rad int) []float64 {
	t := make([]float64, len(v))
	o := make([]float64, len(v))
	k := 1 / float64(2*rad+1)
	for y := range h {
		for x := range w {
			s := 0.0
			for d := -rad; d <= rad; d++ {
				s += v[y*w+max(0, min(w-1, x+d))]
			}
			t[y*w+x] = s * k
		}
	}
	for y := range h {
		for x := range w {
			s := 0.0
			for d := -rad; d <= rad; d++ {
				s += t[max(0, min(h-1, y+d))*w+x]
			}
			o[y*w+x] = s * k
		}
	}
	return o
}

// fallback is a plain cave when the generator keeps failing: never in
// practice, but a game must always have a cave.
func fallback(s Spec) *Map {
	w, h := s.W, s.H
	mat := make([]wave.Material, w*h)
	for y := range h {
		for x := range w {
			if x < 10 || y < 10 || x >= w-10 || y >= h-10 {
				mat[y*w+x] = wave.Rock
			}
		}
	}
	m := &Map{W: w, H: h, Mat: mat, Start: P{20, 20}, Exit: P{float64(w - 20), float64(h - 20)}}
	for note := range 3 {
		x := float64(w) * float64(note+1) / 4
		m.Crystals = append(m.Crystals, Crystal{At: P{x, 11}, Radius: 3, Note: note, Heart: true})
		m.stamp(P{x, 11}, 3, wave.Crystal)
	}
	m.Dist = m.walk(m.Start)
	return m
}

func (m *Map) open(x, y int) bool {
	return x >= 0 && y >= 0 && x < m.W && y < m.H && !m.Mat[y*m.W+x].Solid()
}

// Open reports whether a point is out of the rock.
func (m *Map) Open(p P) bool { return m.open(int(math.Floor(p.X)), int(math.Floor(p.Y))) }

// space is how far a point is from the nearest rock, in cells, up to 12.
func (m *Map) space(p P) float64 {
	cx, cy := int(p.X), int(p.Y)
	for r := 0; r <= 12; r++ {
		for a := 0; a < 24; a++ {
			t := float64(a) / 24 * 2 * math.Pi
			if !m.open(cx+int(math.Round(math.Cos(t)*float64(r))), cy+int(math.Round(math.Sin(t)*float64(r)))) {
				return float64(r)
			}
		}
	}
	return 12
}

// keepLargest fills every open region but the biggest with rock.
func (m *Map) keepLargest() bool {
	w := m.W
	label := make([]int32, len(m.Mat))
	var sizes []int
	stack := []int{}
	for i := range m.Mat {
		if m.Mat[i].Solid() || label[i] != 0 {
			continue
		}
		id := int32(len(sizes) + 1)
		n := 0
		stack = append(stack[:0], i)
		label[i] = id
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n++
			for _, j := range []int{c - 1, c + 1, c - w, c + w} {
				if j >= 0 && j < len(m.Mat) && !m.Mat[j].Solid() && label[j] == 0 {
					label[j] = id
					stack = append(stack, j)
				}
			}
		}
		sizes = append(sizes, n)
	}
	if len(sizes) == 0 {
		return false
	}
	best := 0
	for i, n := range sizes {
		if n > sizes[best] {
			best = i
		}
	}
	for i := range m.Mat {
		if !m.Mat[i].Solid() && label[i] != int32(best+1) {
			m.Mat[i] = wave.Rock
			if m.Shape != nil {
				m.Shape[i] = 1
			}
		}
	}
	return true
}

// walk is the walking distance from p to every open cell (4 neighbours).
func (m *Map) walk(p P) []int32 {
	d := make([]int32, len(m.Mat))
	for i := range d {
		d[i] = -1
	}
	s := int(math.Floor(p.Y))*m.W + int(math.Floor(p.X))
	if s < 0 || s >= len(d) || m.Mat[s].Solid() {
		return d
	}
	q := []int{s}
	d[s] = 0
	for len(q) > 0 {
		c := q[0]
		q = q[1:]
		for _, j := range []int{c - 1, c + 1, c - m.W, c + m.W} {
			if j >= 0 && j < len(d) && d[j] < 0 && !m.Mat[j].Solid() {
				d[j] = d[c] + 1
				q = append(q, j)
			}
		}
	}
	return d
}

// roomy picks an open point with room round it that scores best.
func (m *Map) roomy(r *rand.Rand, score func(P) float64) P {
	best, bs := P{}, math.Inf(-1)
	for range 4000 {
		p := P{float64(r.IntN(m.W)), float64(r.IntN(m.H))}
		if !m.Open(p) || m.space(p) < 6 {
			continue
		}
		if s := score(p); s > bs {
			best, bs = p, s
		}
	}
	if math.IsInf(bs, -1) {
		for i, c := range m.Mat {
			if !c.Solid() {
				return P{float64(i % m.W), float64(i / m.W)}
			}
		}
	}
	return best
}

// placeCrystal grows a crystal cluster out of a wall that faces open space.
// Hearts keep away from the start, the exit and each other.
func (m *Map) placeCrystal(r *rand.Rand, note int, heart bool) (Crystal, bool) {
	for range 3000 {
		i := r.IntN(len(m.Mat))
		x, y := i%m.W, i/m.W
		if !m.open(x, y) || m.Dist[i] < 0 {
			continue
		}
		p := P{float64(x), float64(y)}
		sp := m.space(p)
		if sp < 2 || sp > 4 {
			continue // near a wall, not deep in a chamber
		}
		ok := true
		need := 30.0
		if heart {
			need = float64(m.W) / 5
		}
		if p.Dist(m.Start) < need || p.Dist(m.Exit) < need*0.6 {
			ok = false
		}
		for _, c := range m.Crystals {
			if c.At.Dist(p) < need {
				ok = false
			}
		}
		if !ok {
			continue
		}
		// Step into the wall to find its face, and grow the crystal there.
		at := m.wallward(p)
		rad := 2.5 + r.Float64()*1.5
		if heart {
			rad = 4
		}
		c := Crystal{At: at, Radius: rad, Note: note, Heart: heart}
		m.stamp(at, rad, wave.Crystal)
		m.Dist = m.walk(m.Start)
		if m.Dist[int(math.Floor(m.Exit.Y))*m.W+int(math.Floor(m.Exit.X))] < 0 {
			return Crystal{}, false
		}
		return c, true
	}
	return Crystal{}, false
}

// wallward is the nearest rock to p.
func (m *Map) wallward(p P) P {
	for r := 1.0; r < 12; r++ {
		for a := 0; a < 32; a++ {
			t := float64(a) / 32 * 2 * math.Pi
			q := P{p.X + math.Cos(t)*r, p.Y + math.Sin(t)*r}
			if !m.Open(q) {
				return q
			}
		}
	}
	return p
}

// stamp fills a round, slightly faceted shape with material mat. Crystals
// only take the place of rock and the open cells nearest the wall.
func (m *Map) stamp(c P, rad float64, mat wave.Material) {
	rr := int(math.Ceil(rad))
	for y := int(c.Y) - rr; y <= int(c.Y)+rr; y++ {
		for x := int(c.X) - rr; x <= int(c.X)+rr; x++ {
			if x < 2 || y < 2 || x >= m.W-2 || y >= m.H-2 {
				continue
			}
			dx, dy := float64(x)-c.X, float64(y)-c.Y
			// Facets: a hexagon's distance, not a circle's.
			d := max(math.Abs(dx)*0.866+math.Abs(dy)*0.5, math.Abs(dy))
			if d <= rad {
				m.Mat[y*m.W+x] = mat
			}
			if m.Shape != nil {
				i := y*m.W + x
				m.Shape[i] = max(m.Shape[i], float32(0.5+0.2*(rad-d)))
			}
		}
	}
}

// placeMoss lays a patch of moss in a hollow, away from the start and exit.
func (m *Map) placeMoss(r *rand.Rand) {
	for range 500 {
		i := r.IntN(len(m.Mat))
		x, y := i%m.W, i/m.W
		if m.Mat[i] != wave.Air {
			continue
		}
		p := P{float64(x), float64(y)}
		if p.Dist(m.Start) < 25 || p.Dist(m.Exit) < 20 {
			continue
		}
		rad := 5 + r.Float64()*7
		for yy := y - int(rad) - 2; yy <= y+int(rad)+2; yy++ {
			for xx := x - int(rad) - 2; xx <= x+int(rad)+2; xx++ {
				if !m.open(xx, yy) {
					continue
				}
				dx, dy := float64(xx-x), float64(yy-y)
				wob := 1 + 0.25*math.Sin(math.Atan2(dy, dx)*3+float64(i))
				if dx*dx+dy*dy <= rad*rad*wob*wob && m.Mat[yy*m.W+xx] == wave.Air {
					m.Mat[yy*m.W+xx] = wave.Moss
				}
			}
		}
		return
	}
}

// noise is smooth value noise.
type noise struct{ seed uint64 }

func newNoise(seed uint64) noise { return noise{seed} }

func (n noise) hash(x, y int) float64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ n.seed
	h ^= h >> 29
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 32
	return float64(h>>11)/(1<<53)*2 - 1
}

func (n noise) at(x, y float64) float64 {
	x0, y0 := math.Floor(x), math.Floor(y)
	tx, ty := x-x0, y-y0
	tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
	ix, iy := int(x0), int(y0)
	a := n.hash(ix, iy)*(1-tx) + n.hash(ix+1, iy)*tx
	b := n.hash(ix, iy+1)*(1-tx) + n.hash(ix+1, iy+1)*tx
	return a*(1-ty) + b*ty
}

// Clearance is, for each cell, how far it is from the nearest rock, in
// cells (0 in rock).
func (m *Map) Clearance() []float32 {
	w, h := m.W, m.H
	d := make([]float32, w*h)
	for i, c := range m.Mat {
		if c.Solid() {
			d[i] = 0
		} else {
			d[i] = 1e9
		}
	}
	const a, b = 1.0, 1.4142
	for y := range h {
		for x := range w {
			i := y*w + x
			if x > 0 {
				d[i] = min(d[i], d[i-1]+a)
			}
			if y > 0 {
				d[i] = min(d[i], d[i-w]+a)
				if x > 0 {
					d[i] = min(d[i], d[i-w-1]+b)
				}
				if x < w-1 {
					d[i] = min(d[i], d[i-w+1]+b)
				}
			}
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			i := y*w + x
			if x < w-1 {
				d[i] = min(d[i], d[i+1]+a)
			}
			if y < h-1 {
				d[i] = min(d[i], d[i+w]+a)
				if x < w-1 {
					d[i] = min(d[i], d[i+w+1]+b)
				}
				if x > 0 {
					d[i] = min(d[i], d[i+w-1]+b)
				}
			}
		}
	}
	return d
}

// Build makes a cave from materials laid out by hand (for tests and
// tutorials). Crystals are stamped into the rock where they are given.
func Build(w, h int, mat []wave.Material, start, exit P, crystals []Crystal) *Map {
	m := &Map{W: w, H: h, Mat: mat, Start: start, Exit: exit}
	for _, c := range crystals {
		m.stamp(c.At, c.Radius, wave.Crystal)
		m.Crystals = append(m.Crystals, c)
	}
	m.Dist = m.walk(start)
	return m
}
