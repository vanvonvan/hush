// Package render draws Hush: the cave as the sound lights it, the creatures
// in it, and the bloom over everything.
package render

import (
	_ "embed"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/wave"
)

var (
	//go:embed cave.kage
	caveSrc []byte
	//go:embed post.kage
	postSrc []byte
	//go:embed bright.kage
	brightSrc []byte
)

// Colours of the voices, linear-ish RGB, and of what is remembered.
var (
	LowC    = [3]float64{0.62, 0.30, 1.00} // violet
	MidC    = [3]float64{1.00, 0.68, 0.25} // gold
	HighC   = [3]float64{0.35, 0.95, 1.00} // ice
	OtherC  = [3]float64{1.00, 0.18, 0.22} // crimson
	MemoryC = [3]float64{0.30, 0.42, 0.70}
)

// NoteColor is the colour of a note, for the screen.
func NoteColor(n int) [3]float64 {
	switch n {
	case wave.Low:
		return LowC
	case wave.Mid:
		return MidC
	case wave.High:
		return HighC
	}
	return OtherC
}

// ViewCells is how many cells high the view is.
const ViewCells = 100.0

// Renderer draws one cave.
type Renderer struct {
	cave, post, bright *ebiten.Shader

	m                 *cave.Map
	amp, glow, stat   *ebiten.Image
	ampPix, glowPix   []byte
	statPix           []byte
	scene, half       *ebiten.Image
	levels            []*ebiten.Image
	w, h              float64
	orb               *ebiten.Image
	Cam               cave.P // the cell at the middle of the screen
	Time              float64
	Fade              float64 // 0 black to 1
	Flash             [3]float64
	MaxPx             float64
	camSet            bool
}

// New makes a renderer.
func New() *Renderer {
	r := &Renderer{Fade: 1, MaxPx: 5.5e6}
	for _, s := range []struct {
		to  **ebiten.Shader
		src []byte
	}{{&r.cave, caveSrc}, {&r.post, postSrc}, {&r.bright, brightSrc}} {
		var err error
		if *s.to, err = ebiten.NewShader(s.src); err != nil {
			panic(err) // the shaders are part of the program
		}
	}
	r.orb = orbImage(64)
	return r
}

// orbImage is a soft round glow, white, brightest in the middle.
func orbImage(n int) *ebiten.Image {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	c := float64(n-1) / 2
	for y := range n {
		for x := range n {
			d := math.Hypot(float64(x)-c, float64(y)-c) / c
			v := math.Exp(-d*d*5) + 0.25*math.Exp(-d*d*1.2)*(1-d)
			v = math.Max(0, math.Min(1, v))
			b := uint8(v * 255)
			img.SetRGBA(x, y, color.RGBA{b, b, b, b})
		}
	}
	return ebiten.NewImageFromImage(img)
}

// Load prepares a cave: the shape of the rock never changes during a dive.
func (r *Renderer) Load(m *cave.Map) {
	if r.amp != nil {
		r.amp.Deallocate()
		r.glow.Deallocate()
		r.stat.Deallocate()
	}
	r.m = m
	n := m.W * m.H * 4
	r.amp = ebiten.NewImage(m.W, m.H)
	r.glow = ebiten.NewImage(m.W, m.H)
	r.stat = ebiten.NewImage(m.W, m.H)
	r.ampPix, r.glowPix, r.statPix = make([]byte, n), make([]byte, n), make([]byte, n)
	sd := signedDistance(m)
	note := make([]int, len(m.Mat))
	for _, c := range m.Crystals {
		rr := int(c.Radius) + 2
		for y := int(c.At.Y) - rr; y <= int(c.At.Y)+rr; y++ {
			for x := int(c.At.X) - rr; x <= int(c.At.X)+rr; x++ {
				if x >= 0 && y >= 0 && x < m.W && y < m.H && m.Mat[y*m.W+x] == wave.Crystal {
					note[y*m.W+x] = c.Note + 1
				}
			}
		}
	}
	for i, mt := range m.Mat {
		r.statPix[i*4] = uint8(math.Max(0, math.Min(255, 128+sd[i]*16)))
		r.statPix[i*4+1] = uint8(mt) * 60
		r.statPix[i*4+2] = uint8(note[i]) * 60
	}
	r.camSet = false
}

// signedDistance is, for each cell, how far it is from the other kind:
// positive in rock, negative in the open, crossing zero between them.
func signedDistance(m *cave.Map) []float64 {
	w, h := m.W, m.H
	in := make([]float64, w*h)
	out := make([]float64, w*h)
	for i, c := range m.Mat {
		if c.Solid() {
			in[i], out[i] = 1e9, 0
		} else {
			in[i], out[i] = 0, 1e9
		}
	}
	chamfer := func(d []float64) {
		const a, b = 1.0, 1.4142
		for y := range h {
			for x := range w {
				i := y*w + x
				if x > 0 {
					d[i] = math.Min(d[i], d[i-1]+a)
				}
				if y > 0 {
					d[i] = math.Min(d[i], d[i-w]+a)
					if x > 0 {
						d[i] = math.Min(d[i], d[i-w-1]+b)
					}
					if x < w-1 {
						d[i] = math.Min(d[i], d[i-w+1]+b)
					}
				}
			}
		}
		for y := h - 1; y >= 0; y-- {
			for x := w - 1; x >= 0; x-- {
				i := y*w + x
				if x < w-1 {
					d[i] = math.Min(d[i], d[i+1]+a)
				}
				if y < h-1 {
					d[i] = math.Min(d[i], d[i+w]+a)
					if x < w-1 {
						d[i] = math.Min(d[i], d[i+w+1]+b)
					}
					if x > 0 {
						d[i] = math.Min(d[i], d[i+w-1]+b)
					}
				}
			}
		}
	}
	chamfer(in)  // in rock: distance to the open
	chamfer(out) // in the open: distance to rock
	sd := make([]float64, w*h)
	for i := range sd {
		if m.Mat[i].Solid() {
			sd[i] = in[i] - 0.5
		} else {
			sd[i] = -(out[i] - 0.5)
		}
		// Near a wall, the smooth shape says exactly where it is.
		x, y := i%w, i/w
		if m.Shape != nil && math.Abs(sd[i]) < 2 && x > 0 && y > 0 && x < w-1 && y < h-1 {
			gx := float64(m.Shape[i+1]-m.Shape[i-1]) / 2
			gy := float64(m.Shape[i+w]-m.Shape[i-w]) / 2
			if g := math.Hypot(gx, gy); g > 0.04 {
				sd[i] = math.Max(-2, math.Min(2, (float64(m.Shape[i])-0.5)/g))
			}
		}
		sd[i] = math.Max(-7.9, math.Min(7.9, sd[i]))
	}
	return sd
}

// upload sends this tick's sound to the textures.
func (r *Renderer) upload(f *wave.Field) {
	enc := func(v float32, scale float32) uint8 {
		s := v / scale
		neg := s < 0
		if neg {
			s = -s
		}
		e := float32(math.Sqrt(float64(min(s, 1))))
		if neg {
			e = -e
		}
		return uint8(128 + e*127)
	}
	n := f.W * f.H
	for l := range wave.Layers {
		u, g := f.U[l], f.Glow[l]
		for i := range n {
			r.ampPix[i*4+l] = enc(u[i], 0.5)
			gv := min(g[i]/2, 1)
			r.glowPix[i*4+l] = uint8(math.Sqrt(float64(gv)) * 255)
		}
	}
	for i := range n {
		r.statPix[i*4+3] = uint8(f.Known[i] * 255)
	}
	r.amp.WritePixels(r.ampPix)
	r.glow.WritePixels(r.glowPix)
	r.stat.WritePixels(r.statPix)
}

// size makes the scene's images fit a screen of w × h pixels.
func (r *Renderer) size(w, h int) {
	k := 1.0
	if n := float64(w * h); n > r.MaxPx {
		k = math.Sqrt(r.MaxPx / n)
	}
	sw, sh := max(8, int(float64(w)*k)), max(8, int(float64(h)*k))
	if r.scene != nil && r.scene.Bounds().Dx() == sw && r.scene.Bounds().Dy() == sh {
		return
	}
	if r.scene != nil {
		r.scene.Deallocate()
		r.half.Deallocate()
		for _, l := range r.levels {
			l.Deallocate()
		}
	}
	r.scene = ebiten.NewImage(sw, sh)
	r.half = ebiten.NewImage((sw+1)/2, (sh+1)/2)
	r.levels = nil
	for d := 4; d <= 128; d *= 2 {
		r.levels = append(r.levels, ebiten.NewImage(max(1, (sw+d-1)/d), max(1, (sh+d-1)/d)))
	}
	r.w, r.h = float64(sw), float64(sh)
}

// Scale is the scene's pixels per cell.
func (r *Renderer) Scale() float64 { return r.h / ViewCells }

// ToScreen is where a cell is in the scene, in scene pixels.
func (r *Renderer) ToScreen(p cave.P) (float64, float64) {
	s := r.Scale()
	return (p.X-r.Cam.X)*s + r.w/2, (p.Y-r.Cam.Y)*s + r.h/2
}

// follow eases the camera towards the player, a little ahead of them.
func (r *Renderer) follow(g *game.Game) {
	want := cave.P{X: g.P.Pos.X + g.P.Vel.X*0.35, Y: g.P.Pos.Y + g.P.Vel.Y*0.35}
	if !r.camSet {
		r.Cam, r.camSet = want, true
	}
	r.Cam.X += (want.X - r.Cam.X) * 0.08
	r.Cam.Y += (want.Y - r.Cam.Y) * 0.08
}

func f3(v [3]float64) []float32 { return []float32{float32(v[0]), float32(v[1]), float32(v[2])} }

// Draw makes a whole frame.
func (r *Renderer) Draw(dst *ebiten.Image, g *game.Game) {
	if r.m != g.Map {
		r.Load(g.Map)
	}
	b := dst.Bounds()
	r.size(b.Dx(), b.Dy())
	r.follow(g)
	r.upload(g.F)
	r.drawCave()
	r.drawPlayer(g)
	r.finish(dst)
}

func (r *Renderer) drawCave() {
	s := r.Scale()
	x0, y0 := r.Cam.X-r.w/2/s, r.Cam.Y-r.h/2/s
	x1, y1 := r.Cam.X+r.w/2/s, r.Cam.Y+r.h/2/s
	w, h := float32(r.w), float32(r.h)
	vs := []ebiten.Vertex{
		{DstX: 0, DstY: 0, SrcX: float32(x0), SrcY: float32(y0)},
		{DstX: w, DstY: 0, SrcX: float32(x1), SrcY: float32(y0)},
		{DstX: 0, DstY: h, SrcX: float32(x0), SrcY: float32(y1)},
		{DstX: w, DstY: h, SrcX: float32(x1), SrcY: float32(y1)},
	}
	op := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy}
	op.Images[0], op.Images[1], op.Images[2] = r.amp, r.glow, r.stat
	op.Uniforms = map[string]any{
		"Time": float32(math.Mod(r.Time, 600)), "Cell": float32(s),
		"LowC": f3(LowC), "MidC": f3(MidC), "HighC": f3(HighC), "OtherC": f3(OtherC), "Memory": f3(MemoryC),
	}
	r.scene.DrawTrianglesShader(vs, []uint16{0, 1, 2, 1, 3, 2}, r.cave, op)
}

// glowAt draws a soft light of radius rad (scene pixels) at (x, y).
func (r *Renderer) glowAt(x, y, rad float64, c [3]float64, a float64) {
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
	k := rad * 2 / float64(r.orb.Bounds().Dx())
	op.GeoM.Translate(-float64(r.orb.Bounds().Dx())/2, -float64(r.orb.Bounds().Dy())/2)
	op.GeoM.Scale(k, k)
	op.GeoM.Translate(x, y)
	op.ColorScale.Scale(float32(c[0]*a), float32(c[1]*a), float32(c[2]*a), float32(a))
	r.scene.DrawImage(r.orb, op)
}

func (r *Renderer) drawPlayer(g *game.Game) {
	x, y := r.ToScreen(g.P.Pos)
	s := r.Scale()
	breath := 0.85 + 0.15*math.Sin(r.Time*2.1)
	warm := [3]float64{1, 0.86, 0.66}
	r.glowAt(x, y, s*7*breath, warm, 0.22)
	r.glowAt(x, y, s*2.6, warm, 0.9)
	r.glowAt(x, y, s*1.2, [3]float64{1, 1, 1}, 1)
	for n := range 3 {
		if h := g.P.Held[n]; h > 0 {
			k := game.Loudness(h)
			r.glowAt(x, y, s*(2+4*k), NoteColor(n), 0.25+0.5*k)
		}
		if src := g.P.Notes[n]; src != nil && !src.Done() {
			r.glowAt(x, y, s*5, NoteColor(n), 0.6)
		}
	}
}

// finish blooms the scene and puts it on the screen.
func (r *Renderer) finish(dst *ebiten.Image) {
	shrink := func(to, from *ebiten.Image) {
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendCopy}
		op.GeoM.Scale(float64(to.Bounds().Dx())/float64(from.Bounds().Dx()), float64(to.Bounds().Dy())/float64(from.Bounds().Dy()))
		to.DrawImage(from, op)
	}
	shrink(r.half, r.scene)
	lv := r.levels
	hb := r.half.Bounds()
	op := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy}
	op.Images[0] = r.half
	w, h := float32(lv[0].Bounds().Dx()), float32(lv[0].Bounds().Dy())
	sw, sh := float32(hb.Dx()), float32(hb.Dy())
	vs := []ebiten.Vertex{{}, {DstX: w, SrcX: sw}, {DstY: h, SrcY: sh}, {DstX: w, DstY: h, SrcX: sw, SrcY: sh}}
	lv[0].DrawTrianglesShader(vs, []uint16{0, 1, 2, 1, 3, 2}, r.bright, op)
	for i := 1; i < len(lv); i++ {
		shrink(lv[i], lv[i-1])
	}
	for i := len(lv) - 1; i > 0; i-- {
		o := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
		o.GeoM.Scale(float64(lv[i-1].Bounds().Dx())/float64(lv[i].Bounds().Dx()), float64(lv[i-1].Bounds().Dy())/float64(lv[i].Bounds().Dy()))
		o.ColorScale.Scale(0.72, 0.72, 0.72, 1)
		lv[i-1].DrawImage(lv[i], o)
	}
	b := dst.Bounds()
	po := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy}
	po.Images[0], po.Images[1] = r.scene, lv[0]
	po.Uniforms = map[string]any{
		"Time": float32(math.Mod(r.Time, 100)), "Split": float32(0.0010), "Bloom": float32(0.75),
		"Fade": float32(r.Fade), "Flash": f3(r.Flash),
	}
	dw, dh := float32(b.Dx()), float32(b.Dy())
	pv := []ebiten.Vertex{{}, {DstX: dw, SrcX: float32(r.w)}, {DstY: dh, SrcY: float32(r.h)}, {DstX: dw, DstY: dh, SrcX: float32(r.w), SrcY: float32(r.h)}}
	dst.DrawTrianglesShader(pv, []uint16{0, 1, 2, 1, 3, 2}, r.post, po)
}
