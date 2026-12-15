package ui

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/render"
)

var (
	white = color.NRGBA{255, 255, 255, 255}
	pale  = color.NRGBA{208, 214, 232, 255}
	dim   = color.NRGBA{140, 148, 172, 255}
	blood = color.NRGBA{255, 70, 84, 255}
	good  = color.NRGBA{150, 240, 255, 255}
	warm  = color.NRGBA{255, 214, 160, 255}
)

func alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(float64(c.A) * min(1, max(0, a)))
	return c
}

func of(c [3]float64) color.NRGBA {
	return color.NRGBA{uint8(255 * min(1, c[0])), uint8(255 * min(1, c[1])), uint8(255 * min(1, c[2])), 255}
}

// noteC is a note's colour.
func noteC(n int) color.NRGBA { return of(render.NoteColor(n)) }

func rect(dst *ebiten.Image, x, y, w, h float64, c color.NRGBA) {
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), c, true)
}

func stroke(dst *ebiten.Image, x0, y0, x1, y1, w float64, c color.NRGBA) {
	vector.StrokeLine(dst, float32(x0), float32(y0), float32(x1), float32(y1), float32(w), c, true)
}

func disc(dst *ebiten.Image, x, y, r float64, c color.NRGBA) {
	vector.FillCircle(dst, float32(x), float32(y), float32(r), c, true)
}

func ring(dst *ebiten.Image, x, y, r, w float64, c color.NRGBA) {
	vector.StrokeCircle(dst, float32(x), float32(y), float32(r), float32(w), c, true)
}

var shadeImg = func() *ebiten.Image {
	i := ebiten.NewImage(3, 3)
	i.Fill(color.White)
	return i
}()

// shade darkens the picture, from alpha l on one side to r on the other.
func shade(dst *ebiten.Image, x, y, w, h float64, l, r float32, down bool) {
	v := func(px, py float64, al float32) ebiten.Vertex {
		return ebiten.Vertex{DstX: float32(px), DstY: float32(py), SrcX: 1, SrcY: 1, ColorA: al}
	}
	tr, bl := r, l
	if down {
		tr, bl = l, r
	}
	dst.DrawTriangles([]ebiten.Vertex{v(x, y, l), v(x+w, y, tr), v(x, y+h, bl), v(x+w, y+h, r)}, []uint16{0, 1, 2, 1, 3, 2}, shadeImg, nil)
}

// soft draws text with a shadow, to be read over anything.
func soft(dst *ebiten.Image, s string, x, y, size float64, f font, al align, c color.NRGBA) {
	sh := color.NRGBA{0, 0, 0, uint8(float64(c.A) * 0.6)}
	o := max(1, min(size*0.045, 1+size*0.012))
	drawText(dst, s, x+o, y+o, size, f, al, sh)
	drawText(dst, s, x-o*0.6, y+o, size, f, al, sh)
	drawText(dst, s, x, y, size, f, al, c)
}

// fit is the largest size, up to size, at which s is no wider than w.
func fit(s string, size float64, f font, w float64) float64 {
	if tw := textWidth(s, size, f); tw > w {
		return size * w / tw
	}
	return size
}

// drawScreen paints whatever goes over the picture.
func (a *App) drawScreen(dst *ebiten.Image, g *game.Game) {
	f := a.f
	u := f.u()
	in := min(1, float64(f.ticks)/18)
	switch f.screen {
	case scTitle:
		shade(dst, 0, 0, f.w*0.62, f.h, 0.82, 0, false)
		a.wordmark(dst, f.w*0.07-6*u, f.h-100*u-float64(len(f.entries()))*50*u-110*u, 190*u)
		soft(dst, "Sing in the dark. Something is listening.", f.w*0.07, f.h-100*u-float64(len(f.entries()))*50*u-62*u, 28*u, light, left, alpha(pale, in))
		a.list(dst, in)
		if f.saveErr != "" {
			for i, l := range wrap(f.saveErr, 18*u, medium, f.w*0.5) {
				soft(dst, l, f.w*0.07, (44+float64(i)*24)*u, 18*u, medium, left, blood)
			}
		}
	case scPick:
		shade(dst, 0, 0, f.w*0.62, f.h, 0.85, 0, false)
		_, y, _, _ := f.box(0, len(f.entries()))
		soft(dst, "Practice", f.w*0.07, y-34*u, 84*u, thin, left, white)
		a.list(dst, in)
	case scBrief:
		a.brief(dst, in)
	case scPlay:
		a.hud(dst, g)
	case scPause:
		a.hud(dst, g)
		a.dim(dst, 0.62*in)
		a.panel(dst, "Paused", in)
	case scSettings:
		a.dim(dst, 0.66)
		a.panel(dst, "Settings", 1)
	case scControls:
		a.controls(dst)
	case scHelp:
		a.help(dst)
	case scCleared, scCaught:
		a.after(dst, g)
	case scGifts:
		a.gifts(dst, in)
	case scEnd:
		a.end(dst, in)
	}
}

func (a *App) dim(dst *ebiten.Image, k float64) {
	rect(dst, 0, 0, a.f.w, a.f.h, color.NRGBA{1, 1, 4, uint8(255 * min(1, k))})
}

// wordmark is the game's name, lit by a ring of sound passing through it.
func (a *App) wordmark(dst *ebiten.Image, x, base, size float64) {
	u := a.f.u()
	for i, r := range "hush" {
		wave := math.Sin(a.t*1.6 - float64(i)*0.9)
		c := alpha(white, 0.55+0.45*math.Max(0, wave))
		soft(dst, string(r), x, base, size, thin, left, c)
		x += textWidth(string(r), size, thin) + 10*u
	}
}

// marker is the mark beside the chosen line: three short bars, the notes.
func marker(dst *ebiten.Image, x, y, h, u float64) {
	for n := range 3 {
		bh := h * [3]float64{0.5, 0.75, 0.38}[n]
		rect(dst, x+float64(n)*5*u, y+h/2-bh/2, 2.5*u, bh, noteC(n))
	}
}

// list draws the menu down the left.
func (a *App) list(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	es := f.entries()
	for i, e := range es {
		x, y, _, h := f.box(i, len(es))
		base := y + h*0.68
		c, fn := alpha(pale, 0.72*in), light
		if i == f.sel {
			c, fn = white, medium
			marker(dst, x-30*u, y+h*0.24, h*0.52, u)
		}
		soft(dst, e.label, x, base, 30*u, fn, left, c)
	}
	if f.sel < len(es) && es[f.sel].note != "" {
		x, _, _, _ := f.box(0, len(es))
		soft(dst, es[f.sel].note, x, f.h-52*u, fit(es[f.sel].note, 22*u, light, f.w*0.86), light, left, pale)
	}
}

// panel is a menu in the middle.
func (a *App) panel(dst *ebiten.Image, title string, in float64) {
	f := a.f
	u := f.u()
	es := f.entries()
	x, y, w, _ := f.box(0, len(es))
	soft(dst, title, x, y-34*u, 84*u, thin, left, alpha(white, in))
	for i, e := range es {
		_, y, _, h := f.box(i, len(es))
		base := y + h*0.66
		c, fn := alpha(pale, 0.72*in), light
		if i == f.sel {
			c, fn = white, medium
			marker(dst, x-30*u, y+h*0.24, h*0.52, u)
		}
		drawText(dst, e.label, x, base, 30*u, fn, left, c)
		if e.value != "" {
			drawText(dst, e.value, x+w, base, 30*u, fn, right, c)
			if i == f.sel && e.label == "Volume" {
				drawText(dst, "‹", x+w*0.70, base, 30*u, light, center, dim)
				drawText(dst, "›", x+w+16*u, base, 30*u, light, center, dim)
			}
		}
	}
}

// brief is the screen before a dive.
func (a *App) brief(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	r := f.run
	shade(dst, 0, 0, f.w*0.72, f.h, 0.88, 0, false)
	x := f.w * 0.07
	_, top, _, _ := f.box(0, 2)
	d := fmt.Sprint(r.Depth + 1)
	y := top - 250*u
	soft(dst, "Depth", x, y-150*u, 30*u, light, left, alpha(pale, in))
	soft(dst, d, x-6*u, y, 200*u, thin, left, alpha(white, in))
	soft(dst, fmt.Sprintf("of %d", game.Depths), x+textWidth(d, 200*u, thin)+8*u, y, 34*u, light, left, alpha(pale, in))
	ty := y + 56*u
	if k, ok := newAt(r.Depth); ok {
		c := creatures[k]
		soft(dst, "New down here: "+strings.ToLower(c.name), x, ty, 28*u, medium, left, alpha(warm, in))
		soft(dst, c.what, x, ty+34*u, fit(c.what, 25*u, light, f.w*0.6), light, left, alpha(pale, in))
		ty += 80 * u
	}
	if also := alsoHere(r.Depth); also != "" {
		soft(dst, also, x, ty, fit(also, 23*u, light, f.w*0.55), light, left, alpha(dim, in))
	}
	// Wounds left.
	k := r.Kit()
	px := x
	for i := range k.MaxHP {
		c := alpha(warm, in)
		if i >= r.HP {
			c = alpha(dim, 0.35*in)
		}
		disc(dst, px+8*u, top-30*u, 7*u, c)
		px += 24 * u
	}
	soft(dst, fmt.Sprintf("%d of %d left", r.HP, k.MaxHP), px+6*u, top-22*u, 22*u, light, left, alpha(pale, in))
	// What has been given.
	var gifts []string
	for gift, n := range r.Gifts {
		if n > 0 {
			s := game.Gifts[gift].Name
			if n > 1 {
				s += fmt.Sprintf(" ×%d", n)
			}
			gifts = append(gifts, s)
		}
	}
	if len(gifts) > 0 {
		line := strings.Join(gifts, ", ")
		soft(dst, line, x, f.h-52*u, fit(line, 22*u, light, f.w*0.86), light, left, pale)
	}
	if r.Daily != "" {
		soft(dst, "Today's caves", f.w-x, 70*u, 26*u, medium, right, alpha(pale, in))
	}
	a.list(dst, in)
}

// hud is what is shown in the dark.
func (a *App) hud(dst *ebiten.Image, g *game.Game) {
	f := a.f
	u := f.u()
	m := 40 * u
	shade(dst, 0, 0, f.w, 120*u, 0.45, 0, true)

	// Hurt: the edges go red and fade.
	if g.P.Hurt > 0 && !f.st.Calm {
		k := math.Min(1, g.P.Hurt/g.Kit.Rest) * 0.55
		shade(dst, 0, 0, 160*u, f.h, 0, 0, false)
		for i := range 8 {
			w := float64(8-i) * 22 * u
			c := alpha(blood, k*0.09)
			rect(dst, 0, 0, w, f.h, c)
			rect(dst, f.w-w, 0, w, f.h, c)
			rect(dst, 0, 0, f.w, w*0.6, c)
			rect(dst, 0, f.h-w*0.6, f.w, w*0.6, c)
		}
	}

	// Top left: the depth, and the three hearts.
	soft(dst, fmt.Sprint(g.Depth+1), m, m+58*u, 80*u, thin, left, white)
	dx := m + textWidth(fmt.Sprint(g.Depth+1), 80*u, thin) + 12*u
	soft(dst, "depth", dx, m+24*u, 22*u, light, left, pale)
	hx := dx + 4*u
	for _, c := range g.Crystals {
		if !c.Heart {
			continue
		}
		a.heartGlyph(dst, hx+10*u, m+44*u, 10*u, c)
		hx += 30 * u
	}

	// Top right: wounds and stones.
	x := f.w - m
	for i := g.Kit.MaxHP - 1; i >= 0; i-- {
		c := warm
		if i >= g.P.HP {
			c = alpha(dim, 0.3)
		}
		disc(dst, x-8*u, m+18*u, 7*u, c)
		x -= 24 * u
	}
	x = f.w - m
	for i := g.Kit.MaxStones - 1; i >= 0; i-- {
		c := alpha(pale, 0.9)
		if i >= g.P.Stones {
			c = alpha(dim, 0.25)
		}
		vector.FillCircle(dst, float32(x-8*u), float32(m+48*u), float32(5*u), c, true)
		x -= 20 * u
	}

	if f.screen != scPlay {
		return
	}
	// Where the hearts are, and the way down once it is open.
	if f.mapK < 0.3 {
		for _, c := range g.Crystals {
			if c.Heart && !c.Awake {
				a.edgeMark(dst, c.At, noteC(c.Note), 0.75)
			}
		}
		if g.Open {
			a.edgeMark(dst, g.Map.Exit, white, 0.5+0.5*math.Sin(a.t*4))
		}
	}
	if f.mapK > 0.05 {
		soft(dst, "What you have lit", f.w/2, m+30*u, 30*u, light, center, alpha(pale, f.mapK))
	}

	// The aim, while the mouse is in use.
	if a.t-a.mouseAt < 2.5 && f.binds.uses(mouseLeft) && g.P.Stones > 0 && f.mapK < 0.2 {
		k := math.Min(1, 2.5-(a.t-a.mouseAt))
		mx, my := a.lastX, a.lastY
		ring(dst, mx, my, 9*u, 1.5*u, alpha(white, 0.55*k))
		disc(dst, mx, my, 2*u, alpha(white, 0.8*k))
	}

	// The keys, quiet at the bottom.
	b := f.binds
	hint := b.short(actLow) + " " + b.short(actMid) + " " + b.short(actHigh) + "  sing     " +
		b.short(actCreep) + "  creep     " + b.short(actThrow) + "  throw     " + b.short(actMap) + "  map"
	ka := 0.55
	if g.Time > 40 && g.Depth > 0 {
		ka = 0.28
	}
	soft(dst, hint, f.w/2, f.h-30*u, 20*u, light, center, alpha(pale, ka))

	// One message at a time.
	for i := len(f.toasts) - 1; i >= 0; i-- {
		t := f.toasts[i]
		k := min(1, t.age*4) * min(1, (t.life-t.age)*2)
		c := white
		switch t.tone {
		case 1:
			c = blood
		case 2:
			c = good
		}
		y := f.h * 0.22
		soft(dst, t.text, f.w/2, y, fit(t.text, 46*u, light, f.w*0.9), light, center, alpha(c, k))
		if t.sub != "" {
			soft(dst, t.sub, f.w/2, y+36*u, fit(t.sub, 24*u, light, f.w*0.9), light, center, alpha(pale, k))
		}
		break
	}
}

// heartGlyph is a heart crystal's mark: a diamond in its colour, filling.
func (a *App) heartGlyph(dst *ebiten.Image, x, y, r float64, c *game.Crystal) {
	col := noteC(c.Note)
	pts := [4][2]float64{{0, -1.3}, {1, 0}, {0, 1.3}, {-1, 0}}
	var p vector.Path
	for i, q := range pts {
		if i == 0 {
			p.MoveTo(float32(x+q[0]*r), float32(y+q[1]*r))
		} else {
			p.LineTo(float32(x+q[0]*r), float32(y+q[1]*r))
		}
	}
	p.Close()
	fill := alpha(col, 0.15)
	if c.Awake {
		fill = col
	}
	vector.FillPath(dst, &p, &vector.FillOptions{}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: scaleOf(fill)})
	if !c.Awake && c.Charge > 0 {
		// Filling from the bottom.
		h := 2.6 * r * c.Charge
		var q vector.Path
		q.MoveTo(float32(x), float32(y+1.3*r))
		k := math.Min(1, c.Charge*2)
		top := y + 1.3*r - h
		q.LineTo(float32(x+r*k), float32(math.Max(top, y)))
		if c.Charge > 0.5 {
			q.LineTo(float32(x+r*(1-(c.Charge-0.5)*2)), float32(top))
			q.LineTo(float32(x-r*(1-(c.Charge-0.5)*2)), float32(top))
		}
		q.LineTo(float32(x-r*k), float32(math.Max(top, y)))
		q.Close()
		vector.FillPath(dst, &q, &vector.FillOptions{}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: scaleOf(alpha(col, 0.7))})
	}
	vector.StrokePath(dst, &p, &vector.StrokeOptions{Width: float32(1.5 * a.f.u())}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: scaleOf(col)})
}

func scaleOf(c color.NRGBA) ebiten.ColorScale {
	var s ebiten.ColorScale
	s.ScaleWithColor(c)
	return s
}

// edgeMark points from the edge of the screen to something off it.
func (a *App) edgeMark(dst *ebiten.Image, at cave.P, c color.NRGBA, k float64) {
	f := a.f
	u := f.u()
	x, y := a.r.OnScreen(at)
	pad := 36 * u
	if x > pad && x < f.w-pad && y > pad+80*u && y < f.h-pad {
		return
	}
	// Inside a frame clear of the depth at the top and the keys at the bottom.
	top, bottom := 110*u, f.h-64*u
	cx, cy := f.w/2, (top+bottom)/2
	dx, dy := x-cx, y-cy
	s := math.Min((f.w/2-pad)/math.Max(1e-6, math.Abs(dx)), ((bottom-top)/2)/math.Max(1e-6, math.Abs(dy)))
	ex, ey := cx+dx*s, cy+dy*s
	ang := math.Atan2(dy, dx)
	l := 18 * u
	for _, side := range []float64{-1, 1} {
		stroke(dst, ex, ey, ex-math.Cos(ang+side*0.5)*l, ey-math.Sin(ang+side*0.5)*l, 3*u, alpha(c, k))
	}
	disc(dst, ex-math.Cos(ang)*l*1.4, ey-math.Sin(ang)*l*1.4, 4*u, alpha(c, k*0.8))
}

// help says how to play, with the player's own keys.
func (a *App) help(dst *ebiten.Image) {
	f := a.f
	u := f.u()
	a.dim(dst, 0.86)
	b := f.binds
	x := f.w/2 - 430*u
	y := f.h/2 - 300*u
	drawText(dst, "How to play", x, y, 84*u, thin, left, white)
	y += 46 * u
	for _, l := range wrap("You are blind in a cave, and sound is the only light. Each cave has three hearts: crystals that wake to their own note. Wake all three and the way down opens. Everything you sing, something else hears.", 25*u, light, 860*u) {
		drawText(dst, l, x, y, 25*u, light, left, pale)
		y += 33 * u
	}
	y += 18 * u
	move := b.short(actUp) + b.short(actLeft) + b.short(actDown) + b.short(actRight)
	if len([]rune(move)) != 4 {
		move = b.label(actUp) + ", " + b.label(actLeft) + ", " + b.label(actDown) + ", " + b.label(actRight)
	}
	rows := [][2]string{
		{move, "Move. Your steps make a little light, and a little noise."},
		{b.label(actCreep), "Creep. Slow and silent."},
		{b.short(actLow) + "  " + b.short(actMid) + "  " + b.short(actHigh), "Hold to draw breath, let go to sing: low, middle, high."},
		{"", "Low goes far and round corners. High stops at walls."},
		{b.label(actThrow), "Throw a stone where you point. Its clatter is a lure."},
		{b.label(actMap), "Hold for the map of what you have lit."},
		{"Esc", "Pause"},
	}
	for _, r := range rows {
		drawText(dst, r[0], x+250*u, y, fit(r[0], 25*u, medium, 265*u), medium, right, white)
		drawText(dst, r[1], x+280*u, y, fit(r[1], 25*u, light, f.w-x-300*u), light, left, pale)
		y += 38 * u
	}
	y += 14 * u
	for _, k := range []game.Kind{game.Drifter, game.Sleeper, game.Shrieker, game.Mimic, game.Skitter} {
		c := creatures[k]
		drawText(dst, c.name, x+250*u, y, 22*u, medium, right, warm)
		drawText(dst, c.what, x+280*u, y, fit(c.what, 22*u, light, f.w-x-300*u), light, left, dim)
		y += 30 * u
	}
	if math.Sin(a.t*4) > -0.4 {
		what := "Press Enter"
		if f.back == scPlay {
			what = "Press Enter to go down"
		}
		drawText(dst, what, f.w/2, y+40*u, 28*u, medium, center, white)
	}
}

func (a *App) controls(dst *ebiten.Image) {
	f := a.f
	u := f.u()
	a.dim(dst, 0.8)
	es := f.entries()
	n := len(es)
	x := f.w/2 - 330*u
	_, top, _, _ := f.box(0, n)
	drawText(dst, "Controls", x, top-30*u, 84*u, thin, left, white)
	for i, e := range es {
		bx, by, bw, bh := f.box(i, n)
		base := by + bh*0.68
		on := i == f.sel
		if i >= n-2 {
			c, fn := alpha(pale, 0.75), light
			if on {
				c, fn = white, medium
				marker(dst, bx-30*u, by+bh*0.24, bh*0.52, u)
			}
			drawText(dst, e.label, bx, base, 26*u, fn, left, c)
			continue
		}
		if i%2 == 0 {
			drawText(dst, e.label, x, base, 25*u, light, left, pale)
		}
		bg := color.NRGBA{255, 255, 255, 18}
		if on {
			bg = color.NRGBA{255, 255, 255, 52}
		}
		rect(dst, bx, by+4*u, bw, bh-8*u, bg)
		v, c := e.value, white
		if f.capture == i {
			v, c = "Press a key", good
		}
		drawText(dst, v, bx+bw/2, base, fit(v, 23*u, medium, bw-12*u), medium, center, c)
	}
	hint := "Enter or click to change. Esc, F11, Enter, M and P are taken."
	if f.capture >= 0 {
		hint = "Press a key or mouse button. Backspace clears it, Esc leaves it."
	}
	_, by, _, bh := f.box(n-1, n)
	drawText(dst, hint, x, by+bh+34*u, 21*u, light, left, dim)
}

// after is the screen when a dive ends: the cave as it was lit.
func (a *App) after(dst *ebiten.Image, g *game.Game) {
	f := a.f
	u := f.u()
	in := min(1, max(0, float64(f.ticks-30)/30))
	shade(dst, 0, f.h*0.6, f.w, f.h*0.4, 0, 0.9, true)
	shade(dst, 0, 0, f.w, 240*u, 0.9, 0, true)
	head, line := "", ""
	c := pale
	if f.screen == scCleared {
		head = fmt.Sprintf("Depth %d", g.Depth+1)
		line, c = "Three hearts woke, and you went down.", good
		if f.mode != modePractice && f.run.Won {
			head, line = "The bottom", "Eight caves, and nothing caught you for good."
		}
	} else {
		head = "Caught"
		line = "By a " + strings.ToLower(strings.TrimSuffix(creatures[kindNamed(g.Cause)].name, "s")) + fmt.Sprintf(", at depth %d.", g.Depth+1)
		if g.Cause == "gave up" || g.Cause == "" {
			line = fmt.Sprintf("At depth %d.", g.Depth+1)
		}
		c = blood
	}
	soft(dst, head, f.w/2, 140*u, 110*u, thin, center, alpha(white, in))
	soft(dst, line, f.w/2, 186*u, 28*u, medium, center, alpha(c, in))
	lit := 0.0
	open := 0
	for i, m := range g.Map.Mat {
		if !m.Solid() {
			open++
			lit += float64(min(1, g.F.Seen[i]*3))
		}
	}
	stats := [][2]string{{clock(g.Time), "in the dark"}, {fmt.Sprintf("%d%%", int(100*lit/math.Max(1, float64(open)))), "of the cave lit"}, {fmt.Sprint(g.P.Sung), plural(g.P.Sung, "note sung", "notes sung")}}
	if f.mode != modePractice && f.screen == scCleared {
		stats = append(stats, [2]string{fmt.Sprint(f.run.Score), "points"})
	}
	gap := 200 * u
	x := f.w/2 - gap*float64(len(stats)-1)/2
	for _, s := range stats {
		soft(dst, s[0], x, f.h-210*u, 42*u, light, center, alpha(white, in))
		soft(dst, s[1], x, f.h-180*u, 21*u, light, center, alpha(pale, in))
		x += gap
	}
	es := f.entries()
	for i, e := range es {
		bx, by, bw, bh := f.box(i, len(es))
		cc, fn := alpha(pale, 0.72*in), light
		if i == f.sel {
			cc, fn = alpha(white, in), medium
			tw := textWidth(e.label, 30*u, medium)
			marker(dst, bx+bw/2-tw/2-30*u, by+bh*0.24, bh*0.52, u)
		}
		soft(dst, e.label, bx+bw/2, by+bh*0.66, 30*u, fn, center, cc)
	}
}

// kindNamed is the kind of creature with a name.
func kindNamed(s string) game.Kind {
	for k := range creatures {
		if strings.HasPrefix(creatures[k].name, s) {
			return game.Kind(k)
		}
	}
	return game.Drifter
}

func (a *App) gifts(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	a.dim(dst, 0.66)
	_, top, _, _ := f.box(0, 3)
	soft(dst, "Choose a gift", f.w/2, top-62*u, 96*u, thin, center, white)
	soft(dst, fmt.Sprintf("Next: depth %d of %d", f.run.Depth+1, game.Depths), f.w/2, top-22*u, 25*u, light, center, pale)
	for i, e := range f.entries() {
		x, y, w, h := f.box(i, 3)
		slide := (1 - min(1, max(0, float64(f.ticks)/16-float64(i)*0.35))) * 40 * u
		y += slide
		on := i == f.sel
		rect(dst, x, y, w, h, color.NRGBA{6, 7, 14, 215})
		col := noteC(i)
		if on {
			rect(dst, x, y, w, 4*u, col)
			rect(dst, x, y, w, h, color.NRGBA{255, 255, 255, 14})
		}
		glyph(dst, f.run.Offer[i], x+58*u, y+74*u, 30*u, col)
		drawText(dst, e.label, x+28*u, y+156*u, fit(e.label, 40*u, light, w-56*u), light, left, white)
		ly := y + 194*u
		for _, l := range wrap(e.value, 23*u, light, w-56*u) {
			drawText(dst, l, x+28*u, ly, 23*u, light, left, pale)
			ly += 29 * u
		}
		drawText(dst, fmt.Sprint(i+1), x+w-24*u, y+40*u, 24*u, light, right, dim)
		if e.note != "" {
			drawText(dst, e.note, x+28*u, y+h-20*u, 20*u, light, left, dim)
		}
	}
}

// glyph is a small drawing for each gift.
func glyph(dst *ebiten.Image, gift game.Gift, x, y, r float64, c color.NRGBA) {
	l := func(x0, y0, x1, y1 float64) { stroke(dst, x+x0*r, y+y0*r, x+x1*r, y+y1*r, r*0.09, c) }
	o := func(cx, cy, k float64) { ring(dst, x+cx*r, y+cy*r, k*r, r*0.09, c) }
	dot := func(cx, cy, k float64) { disc(dst, x+cx*r, y+cy*r, k*r, c) }
	switch gift {
	case game.GiftSoles:
		for i := range 3 {
			dot(-0.6+float64(i)*0.6, 0.3-float64(i%2)*0.5, 0.18)
		}
		l(-1, 0.8, 1, 0.8)
	case game.GiftLungs:
		o(-0.45, 0, 0.45)
		o(0.45, 0, 0.45)
		l(0, -1, 0, -0.3)
	case game.GiftPouch:
		o(0, 0.2, 0.7)
		l(-0.4, -0.5, 0.4, -0.5)
		dot(-0.2, 0.2, 0.15)
		dot(0.25, 0.35, 0.15)
	case game.GiftHide:
		l(-0.8, -0.7, 0.8, -0.7)
		l(-0.8, -0.7, -0.6, 0.4)
		l(0.8, -0.7, 0.6, 0.4)
		l(-0.6, 0.4, 0, 1)
		l(0.6, 0.4, 0, 1)
	case game.GiftArm:
		dot(-0.8, 0.6, 0.18)
		for i := range 5 {
			t := float64(i) / 4
			dot(-0.8+t*1.8, 0.6-math.Sin(t*math.Pi)*1.1, 0.06)
		}
		dot(1, 0.6, 0.18)
	case game.GiftLinger:
		o(0, 0, 0.3)
		o(0, 0, 0.6)
		o(0, 0, 0.9)
	case game.GiftStill:
		l(-0.9, 0, 0.9, 0)
		l(-0.6, -0.4, 0.6, -0.4)
		l(-0.3, -0.8, 0.3, -0.8)
	case game.GiftMend:
		l(-0.8, 0, 0.8, 0)
		l(0, -0.8, 0, 0.8)
	case game.GiftRest:
		o(0, 0, 0.9)
		l(0, 0, 0, -0.65)
		l(0, 0, 0.45, 0.2)
	case game.GiftSight:
		o(0, 0, 0.5)
		l(-1, 0, -0.5, 0)
		l(0.5, 0, 1, 0)
		dot(0, 0, 0.18)
	case game.GiftHeart:
		l(0, -1.1, 0.8, 0)
		l(0.8, 0, 0, 1.1)
		l(0, 1.1, -0.8, 0)
		l(-0.8, 0, 0, -1.1)
		dot(0, 0, 0.2)
	}
}

func (a *App) end(dst *ebiten.Image, in float64) {
	f := a.f
	u := f.u()
	r := f.run
	shade(dst, 0, 0, f.w*0.75, f.h, 0.9, 0.05, false)
	x := f.w * 0.07
	head, line := "Lost", fmt.Sprintf("You got as deep as %d of %d.", r.Depth+1, game.Depths)
	if r.Won {
		head, line = "The bottom", "All eight caves. You came through the dark."
	}
	_, by, _, _ := f.box(0, 2)
	y := min(by-300*u, f.h*0.30)
	soft(dst, head, x-6*u, y, 168*u, thin, left, alpha(white, in))
	soft(dst, line, x, y+48*u, 28*u, light, left, alpha(pale, in))
	soft(dst, fmt.Sprint(r.Score), x, y+120*u, 60*u, light, left, alpha(white, in))
	pts := "points"
	if f.topped {
		pts = "points, your best run"
	}
	soft(dst, pts, x+textWidth(fmt.Sprint(r.Score), 60*u, light)+12*u, y+120*u, 26*u, light, left, alpha(pale, in))
	soft(dst, fmt.Sprintf("%s in the dark, caught %d %s", clock(r.Time), r.Hits, plural(r.Hits, "time", "times")), x, y+158*u, 24*u, light, left, alpha(dim, in))
	a.list(dst, in)
	if len(f.st.Runs) > 1 {
		ry := y + 220*u
		soft(dst, "Best runs", x, ry, 26*u, medium, left, white)
		for i, rr := range f.st.Runs {
			ly := ry + float64(i+1)*32*u
			if i > 4 || ly > by-20*u {
				break
			}
			what := fmt.Sprintf("depth %d", rr.Depth+1)
			if rr.Won {
				what = "the bottom"
			}
			if rr.Daily {
				what += ", today's caves"
			}
			soft(dst, fmt.Sprint(rr.Score), x+64*u, ly, 24*u, medium, right, white)
			soft(dst, rr.Date+", "+what, x+80*u, ly, 24*u, light, left, pale)
		}
	}
}

// alsoHere names what else lives at a depth, besides what is new there.
func alsoHere(d int) string {
	nk, isNew := newAt(d)
	seen := map[game.Kind]bool{}
	var names []string
	for _, k := range game.Roster(d) {
		if !seen[k] && !(isNew && k == nk) {
			seen[k] = true
			names = append(names, strings.ToLower(creatures[k].name))
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return "Also here: " + names[0] + "."
	}
	return "Also here: " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + "."
}
