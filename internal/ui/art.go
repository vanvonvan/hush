package ui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/store"
)

// Arts are the pictures PaintArt can make.
var Arts = []string{"icon", "banner", "social-preview"}

// sung is a cave a moment after a note was sung in it.
func sung(note, ticks int) *game.Game {
	g := game.New(cave.Generate(11, game.CaveSpec(2)), 2, game.DefaultKit())
	g.Hunters = nil
	for t := range 40 + ticks {
		var in game.Input
		in.Sing[note] = t < 40
		g.Step(in)
	}
	return g
}

// PaintArt makes the icon, the banner or the social preview with the game's
// own renderer.
func PaintArt(name string, img *ebiten.Image) {
	a := newApp(store.Fresh(""), nil)
	b := img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	a.f.w, a.f.h = w, h
	if name == "icon" {
		// A note sung in the dark, in a rounded square with the margin
		// macOS expects.
		const m = 100
		side := b.Dx() - 2*m
		pic := ebiten.NewImage(side, side)
		pic.Fill(color.NRGBA{4, 4, 9, 255})
		c := float64(side) / 2
		k := float64(side) / 824
		// Rings of the three notes, broken where the sound met rock.
		for n, rad := range []float64{150, 250, 345} {
			col := noteC(2 - n)
			for i := range 64 {
				a0 := float64(i) / 64 * 2 * math.Pi
				a1 := a0 + 2*math.Pi/64*1.04
				gap := math.Sin(a0*float64(3+n)+float64(n)*1.7) > 0.55
				if gap {
					continue
				}
				for _, g := range []struct{ w, a float64 }{{44, 0.025}, {30, 0.04}, {18, 0.08}, {10, 0.25}, {6, 0.9}} {
					vector.StrokeLine(pic, float32(c+math.Cos(a0)*rad*k), float32(c+math.Sin(a0)*rad*k),
						float32(c+math.Cos(a1)*rad*k), float32(c+math.Sin(a1)*rad*k), float32(g.w*k*(1-0.25*float64(n))), alpha(col, g.a), true)
				}
			}
		}
		for i := 40; i >= 0; i-- {
			r := 12 + float64(i)*3.2
			disc(pic, c, c, r*k, alpha(warm, 0.02+0.5*math.Exp(-float64(i)*0.18)*0.3))
		}
		disc(pic, c, c, 9*k, white)
		var p vector.Path
		r, s := float32(side)*0.225, float32(side)
		p.MoveTo(r, 0)
		p.ArcTo(s, 0, s, s, r)
		p.ArcTo(s, s, 0, s, r)
		p.ArcTo(0, s, 0, 0, r)
		p.ArcTo(0, 0, s, 0, r)
		p.Close()
		mask := ebiten.NewImage(side, side)
		vector.FillPath(mask, &p, nil, &vector.DrawPathOptions{AntiAlias: true})
		mask.DrawImage(pic, &ebiten.DrawImageOptions{Blend: ebiten.BlendSourceIn})
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(m, m)
		img.DrawImage(mask, op)
		return
	}
	g := sung(0, 30)
	a.r.Draw(img, g) // once to know the screen
	a.r.Cam.X -= w / a.r.Scale() * 0.22 * float64(b.Dy()) / h
	a.r.Draw(img, g)
	shade(img, 0, 0, w*0.7, h, 0.92, 0, false)
	size := h * 0.46
	if name == "social-preview" {
		size = h * 0.34
	}
	x, base := w*0.06, h*0.58
	a.t = 0.5
	for i, r := range "hush" {
		c := alpha(white, 0.7+0.3*float64(i%2))
		soft(img, string(r), x-4, base, size, thin, left, c)
		x += textWidth(string(r), size, thin) + size*0.05
	}
	soft(img, "Sing in the dark. Something is listening.", w*0.06, base+h*0.14, h*0.06, light, left, pale)
}
