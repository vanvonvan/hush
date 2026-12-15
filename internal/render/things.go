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
	return float64(f.Glow[0][i] + f.Glow[1][i] + f.Glow[2][i] + f.Glow[3][i])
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
		// A drifting veil: a pale bell, its fringe trailing behind.
		r.glowAt(x, y, rad*2.4, boneC, 0.35*a)
		r.glowAt(x, y, rad*1.1, boneC, 0.8*a)
		for k := range 7 {
			off := (float64(k) - 3) / 3
			px, py := -fy*off*rad*0.9, fx*off*rad*0.9
			wob := math.Sin(t*4+float64(k)*0.9) * rad * 0.35
			l := rad * (1.6 + 0.4*math.Cos(float64(k)))
			r.line(x+px, y+py, x+px-fx*l+(-fy)*wob, y+py-fy*l+fx*wob, s*0.35, boneC, 0.55*a)
		}
		if h.State == game.Hunt || h.State == game.Listen {
			r.glowAt(x+fx*rad*0.4, y+fy*rad*0.4, rad*0.7, bloodC, 0.5*math.Max(a, 0.25))
		}
	case game.Sleeper:
		// A great dark mass that breathes. Awake, it shows its eyes.
		br := 0.5 + 0.5*math.Sin(t*0.9)
		r.glowAt(x, y, rad*2.2, boneC, (0.18+0.06*br)*a)
		r.glowAt(x, y, rad*1.3, [3]float64{0.5, 0.45, 0.6}, 0.35*a)
		for k := range 9 {
			ang := float64(k)/9*2*math.Pi + math.Sin(t*0.5+float64(k))*0.2
			rr := rad * (1.0 + 0.12*math.Sin(t*0.9+float64(k)*1.7))
			r.glowAt(x+math.Cos(ang)*rr, y+math.Sin(ang)*rr, rad*0.5, boneC, 0.3*a)
		}
		awake := h.State != game.Sleep
		ex, ey := -fy*rad*0.35, fx*rad*0.35
		if awake {
			for _, sg := range []float64{-1, 1} {
				r.glowAt(x+fx*rad*0.55+ex*sg, y+fy*rad*0.55+ey*sg, s*1.4, bloodC, 0.95)
			}
		} else {
			// Asleep: a slow, faint breath you can just make out.
			r.glowAt(x, y, rad*1.6, [3]float64{0.4, 0.35, 0.55}, 0.05+0.05*br)
		}
	case game.Shrieker:
		// A star of spines round a hard core; red as it draws breath.
		in := 0.0
		if h.State == game.Inhale {
			in = 1 - math.Max(0, h.Timer)
		}
		r.glowAt(x, y, rad*1.2, boneC, 0.7*a)
		for k := range 11 {
			ang := float64(k)/11*2*math.Pi + t*0.3
			l := rad * (1.7 + 0.5*math.Sin(float64(k)*2.3) + in*0.8)
			r.line(x+math.Cos(ang)*rad*0.6, y+math.Sin(ang)*rad*0.6, x+math.Cos(ang)*l, y+math.Sin(ang)*l, s*0.3, boneC, 0.6*a)
		}
		if in > 0 || h.State == game.Lunge {
			k := math.Max(in, 0.8*b2f(h.State == game.Lunge))
			r.glowAt(x, y, rad*(1.5+2*k), bloodC, 0.25+0.6*k)
		}
	case game.Mimic:
		// A cluster of mirrors that takes on the colour of what it copies.
		col := boneC
		if h.State == game.Echo {
			col = NoteColor(h.Note())
		}
		for k := range 6 {
			ang := float64(k)/6*2*math.Pi + 0.4*math.Sin(t*0.7)
			px, py := x+math.Cos(ang)*rad*0.7, y+math.Sin(ang)*rad*0.7
			r.line(px, py, px+math.Cos(ang+1.2)*rad*0.9, py+math.Sin(ang+1.2)*rad*0.9, s*0.45, col, 0.7*a)
		}
		r.glowAt(x, y, rad*1.6, col, 0.35*a)
	case game.Skitter:
		// Small and many-legged.
		r.glowAt(x, y, rad*1.6, boneC, 0.7*a)
		for k := range 6 {
			side := float64(k%2*2 - 1)
			along := (float64(k/2) - 1) * 0.6
			step := math.Sin(t*18+float64(k)) * 0.3
			bx, by := x+fx*rad*along, y+fy*rad*along
			r.line(bx, by, bx-fy*side*rad*1.8+fx*rad*step, by+fx*side*rad*1.8+fy*rad*step, s*0.2, boneC, 0.6*a)
		}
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
