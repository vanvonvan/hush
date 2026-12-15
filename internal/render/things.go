package render

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/wave"
)

// Colours of the things in the cave.
var (
	boneC   = [3]float64{0.92, 0.88, 0.95} // hunters in the light of a wave
	bloodC  = [3]float64{1.00, 0.16, 0.20}
	warmC   = [3]float64{1.00, 0.86, 0.66} // the player
	stoneC  = [3]float64{0.85, 0.95, 1.00}
	threshC = [3]float64{0.80, 0.70, 1.00} // the way down
)

func scale3(c [3]float64, k float64) [3]float64 { return [3]float64{c[0] * k, c[1] * k, c[2] * k} }

// line draws a glowing line in scene pixels.
func (r *Renderer) line(x0, y0, x1, y1, w float64, c [3]float64, a float64) {
	if a <= 0.004 {
		return
	}
	var path vector.Path
	path.MoveTo(float32(x0), float32(y0))
	path.LineTo(float32(x1), float32(y1))
	so := &vector.StrokeOptions{Width: float32(w), LineCap: vector.LineCapRound}
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.Blend = ebiten.BlendLighter
	op.ColorScale.Scale(float32(c[0]*a), float32(c[1]*a), float32(c[2]*a), float32(a))
	vector.StrokePath(r.scene, &path, so, op)
}

// fieldGlow is how much sound light lies on a point now.
func fieldGlow(f *wave.Field, p cave.P) float64 {
	x, y := int(p.X), int(p.Y)
	if x < 0 || y < 0 || x >= f.W || y >= f.H {
		return 0
	}
	i := y*f.W + x
	return float64(f.Glow[0][i] + f.Glow[1][i] + f.Glow[2][i] + f.Glow[3][i] + f.Glow[4][i]*stepShow)
}

// drawThings draws everything in the cave but the rock: hearts, the way
// down, stones, the hunters and the player.
func (r *Renderer) drawThings(g *game.Game) {
	s := r.Scale()
	t := r.Time
	// Hearts: always faintly there, so you know where to go; brighter as
	// they gather, blazing awake.
	for _, c := range g.Crystals {
		if !c.Heart {
			continue
		}
		x, y := r.ToScreen(c.At)
		col := NoteColor(c.Note)
		pulse := 0.5 + 0.5*math.Sin(t*1.3+float64(c.Note)*2)
		if c.Awake {
			r.glowAt(x, y, s*16, col, 0.35+0.1*pulse)
			r.glowAt(x, y, s*5, col, 0.9)
		} else {
			r.glowAt(x, y, s*(9+8*c.Charge), col, 0.10+0.08*pulse+0.35*c.Charge)
			r.glowAt(x, y, s*2.5, col, 0.25+0.5*c.Charge)
		}
	}
	// The way down: a dim ring when shut, a slow vortex when open.
	{
		x, y := r.ToScreen(g.Map.Exit)
		known := fieldGlow(g.F, g.Map.Exit)
		if g.Open {
			r.glowAt(x, y, s*18, threshC, 0.35)
			for k := range 5 {
				a := t*1.4 + float64(k)*2*math.Pi/5
				rr := s * (3.5 + 1.2*math.Sin(t*2+float64(k)))
				r.glowAt(x+math.Cos(a)*rr, y+math.Sin(a)*rr, s*2.2, threshC, 0.7)
			}
			r.glowAt(x, y, s*2, [3]float64{1, 1, 1}, 0.9)
		} else {
			r.glowAt(x, y, s*6, threshC, math.Min(0.25, 0.04+known*0.4))
		}
	}
	// Stones lying about glint when sound touches them.
	for _, p := range g.Pebbles {
		x, y := r.ToScreen(p)
		k := math.Min(1, fieldGlow(g.F, p)*1.5)
		r.glowAt(x, y, s*1.2, stoneC, 0.08+0.8*k)
	}
	for _, st := range g.Stones {
		x, y := r.ToScreen(st.Pos)
		v := st.Vel.Unit()
		r.line(x, y, x-v.X*s*3, y-v.Y*s*3, s*0.5, stoneC, 0.6)
		r.glowAt(x, y, s*1.6, stoneC, 0.9)
	}
	for _, h := range g.Hunters {
		r.drawHunter(h, g)
	}
	r.drawPlayer(g)
}

// drawHunter draws a hunter as the sound shows it: pale, only where lit,
// fading after; with the tells that matter always showing a little.
func (r *Renderer) drawHunter(h *game.Hunter, g *game.Game) {
	s := r.Scale()
	t := r.Time
	x, y := r.ToScreen(h.Pos)
	if x < -200 || y < -200 || x > r.w+200 || y > r.h+200 {
		return
	}
	lit := h.Lit
	a := math.Min(1, lit*1.2)
	rad := h.Radius * s
	fx, fy := math.Cos(h.Face), math.Sin(h.Face)
	switch h.Kind {
	case game.Drifter:
		// A drifting veil: a pale bell, its long fringe waving behind.
		d := rad * 2.4
		r.glowAt(x, y, d*1.6, boneC, 0.22*a)
		for k := range 9 {
			ang := h.Face + (float64(k)-4)/4*1.4
			r.glowAt(x+math.Cos(ang)*d*0.55, y+math.Sin(ang)*d*0.55, d*0.45, boneC, 0.32*a)
		}
		r.glowAt(x+fx*d*0.2, y+fy*d*0.2, d*0.5, boneC, 0.7*a)
		for k := range 9 {
			off := (float64(k) - 4) / 4
			bx, by := x-fy*off*d*0.6-fx*d*0.2, y+fx*off*d*0.6-fy*d*0.2
			r.tendril(bx, by, -fx, -fy, d*(2.2+0.5*math.Cos(float64(k)*1.7)), d*0.18, t*3+float64(k)*0.8, s*0.3, boneC, 0.5*a)
		}
		if h.State == game.Hunt || h.State == game.Listen {
			r.glowAt(x+fx*d*0.25, y+fy*d*0.25, d*0.45, bloodC, 0.6*math.Max(a, 0.3))
		}
	case game.Sleeper:
		// A great dark mass that breathes. Awake, it shows its eyes.
		d := rad * 1.8
		br := 0.5 + 0.5*math.Sin(t*0.9)
		r.glowAt(x, y, d*2.2, boneC, (0.10+0.05*br)*a)
		for k := range 15 {
			ang := float64(k)/15*2*math.Pi + math.Sin(t*0.4+float64(k))*0.15
			rr := d * (0.75 + 0.2*math.Sin(t*0.9+float64(k)*1.7) + 0.15*math.Sin(float64(k)*2.9))
			r.glowAt(x+math.Cos(ang)*rr, y+math.Sin(ang)*rr, d*(0.35+0.15*math.Sin(float64(k)*1.3)), boneC, 0.3*a)
		}
		for k := range 6 { // ridges across its back
			ang := float64(k)/6*math.Pi + 0.3
			r.line(x+math.Cos(ang)*d*0.3, y+math.Sin(ang)*d*0.3, x+math.Cos(ang)*d*0.95, y+math.Sin(ang)*d*0.95, s*0.5, boneC, 0.35*a)
		}
		awake := h.State != game.Sleep
		ex, ey := -fy*d*0.3, fx*d*0.3
		if awake {
			for _, sg := range []float64{-1, 1} {
				r.glowAt(x+fx*d*0.6+ex*sg, y+fy*d*0.6+ey*sg, s*2.2, bloodC, 0.95)
			}
		} else {
			// Asleep: a slow, faint breath you can just make out.
			r.glowAt(x, y, d*1.7, [3]float64{0.45, 0.35, 0.6}, 0.05+0.06*br)
		}
	case game.Shrieker:
		// A star of spines round a hard core; red as it draws breath.
		d := rad * 1.9
		in := 0.0
		if h.State == game.Inhale {
			in = 1 - math.Max(0, h.Timer)
		}
		r.glowAt(x, y, d*1.3, boneC, 0.25*a)
		r.glowAt(x, y, d*0.55, boneC, 0.8*a)
		for k := range 13 {
			ang := float64(k)/13*2*math.Pi + t*0.25
			l := d * (1.5 + 0.6*math.Sin(float64(k)*2.3) + in*0.9)
			r.line(x+math.Cos(ang)*d*0.4, y+math.Sin(ang)*d*0.4, x+math.Cos(ang)*l, y+math.Sin(ang)*l, s*0.35, boneC, 0.7*a)
			r.glowAt(x+math.Cos(ang)*l, y+math.Sin(ang)*l, s*0.9, boneC, 0.5*a)
		}
		if in > 0 || h.State == game.Lunge {
			k := math.Max(in, 0.8*b2f(h.State == game.Lunge))
			r.glowAt(x, y, d*(1.2+2.5*k), bloodC, 0.25+0.6*k)
		}
	case game.Mimic:
		// A cluster of mirrors that takes on the colour of what it copies.
		d := rad * 2.2
		col := boneC
		if h.State == game.Echo {
			col = NoteColor(h.Note())
		}
		for k := range 8 {
			ang := float64(k)/8*2*math.Pi + 0.3*math.Sin(t*0.6+float64(k))
			l := d * (0.6 + 0.4*math.Sin(float64(k)*2.1))
			px, py := x+math.Cos(ang)*l*0.4, y+math.Sin(ang)*l*0.4
			qx, qy := x+math.Cos(ang)*l*1.3, y+math.Sin(ang)*l*1.3
			r.line(px, py, qx, qy, s*0.9, col, 0.55*a)
			r.glowAt(qx, qy, s*1.2, col, 0.6*a)
		}
		r.glowAt(x, y, d*1.2, col, 0.3*a)
	case game.Skitter:
		// Small, quick and many-legged.
		d := rad * 2.4
		r.glowAt(x, y, d*1.1, boneC, 0.75*a)
		r.glowAt(x-fx*d*0.7, y-fy*d*0.7, d*0.8, boneC, 0.5*a)
		for k := range 8 {
			side := float64(k%2*2 - 1)
			along := (float64(k/2) - 1.5) * 0.45
			step := math.Sin(t*20+float64(k)*1.3) * 0.35
			bx, by := x+fx*d*along, y+fy*d*along
			kx, ky := bx-fy*side*d*1.1+fx*d*(step+0.3), by+fx*side*d*1.1+fy*d*(step+0.3)
			r.line(bx, by, kx, ky, s*0.25, boneC, 0.6*a)
			r.line(kx, ky, kx-fy*side*d*0.5-fx*d*0.4, ky+fx*side*d*0.5-fy*d*0.4, s*0.2, boneC, 0.5*a)
		}
	}
}

// tendril draws a waving line from (x, y) along (dx, dy) for length l.
func (r *Renderer) tendril(x, y, dx, dy, l, wave, phase, w float64, c [3]float64, a float64) {
	const n = 7
	px, py := x, y
	for i := 1; i <= n; i++ {
		f := float64(i) / n
		off := math.Sin(phase+f*5) * wave * f
		qx, qy := x+dx*l*f-dy*off, y+dy*l*f+dx*off
		r.line(px, py, qx, qy, w*(1.2-f), c, a*(1-f*0.8))
		px, py = qx, qy
	}
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (r *Renderer) drawPlayer(g *game.Game) {
	x, y := r.ToScreen(g.P.Pos)
	s := r.Scale()
	breath := 0.85 + 0.15*math.Sin(r.Time*2.1)
	a := 1.0
	if g.P.Hurt > 0 {
		a = 0.45 + 0.55*b2f(math.Sin(r.Time*30) > 0)
		r.glowAt(x, y, s*6, bloodC, 0.4*g.P.Hurt/g.Kit.Rest)
	}
	r.glowAt(x, y, s*7*breath, warmC, 0.18*a)
	r.glowAt(x, y, s*2.6, warmC, 0.85*a)
	r.glowAt(x, y, s*1.1, [3]float64{1, 1, 1}, a)
	for n := range 3 {
		if h := g.P.Held[n]; h > 0 {
			k := g.Loudness(h)
			r.glowAt(x, y, s*(2+4*k), NoteColor(n), 0.25+0.5*k)
			// A ring that closes as the breath fills.
			rr := s * (8 - 5*math.Min(1, h/g.Kit.Breath))
			for j := range 24 {
				ang := float64(j) / 24 * 2 * math.Pi
				r.glowAt(x+math.Cos(ang)*rr, y+math.Sin(ang)*rr, s*0.5, NoteColor(n), 0.35*k)
			}
		}
	}
}
