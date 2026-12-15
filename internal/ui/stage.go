package ui

import (
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/store"
)

// Stages are the screens Stage can set, for pictures.
var Stages = []string{"title", "pick", "help", "brief", "play", "sing", "hunted", "map", "pause",
	"settings", "controls", "cleared", "caught", "gifts", "end", "won"}

// Stage draws one screen as the game would, after really playing up to it.
func Stage(name string, img *ebiten.Image) error {
	st := store.Fresh("")
	st.SeenHelp = true
	st.Played = 1
	a := newApp(st, nil)
	f := a.f
	f.now = func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) }
	f.seed = func() uint64 { return 3 }
	b := img.Bounds()
	f.w, f.h = float64(b.Dx()), float64(b.Dy())
	none := Keys{Focused: true}
	ticks := func(n int) {
		for range n {
			a.advance(none)
			if n > 1 && f.screen == scPlay {
				// Draw now and then, so the camera and screen size are real.
			}
		}
	}
	bot := game.NewBot(1, 1)
	play := func(secs float64, until func(g *game.Game) bool) bool {
		for range int(secs * 60) {
			if f.screen != scPlay {
				return false
			}
			k := none
			k.Play = bot.Play(f.g)
			a.advance(k)
			if until != nil && until(f.g) {
				return true
			}
		}
		return until == nil
	}
	dive := func(depth int) {
		f.newRun(false)
		f.run.Depth = depth
		f.startDive()
		a.Draw(img)
	}
	ok := true
	switch name {
	case "title":
		ticks(300)
	case "pick":
		f.show(scPick)
		f.sel = 2
		ticks(100)
	case "help":
		dive(0)
		f.back = scPlay
		f.show(scHelp)
		ticks(60)
	case "brief":
		f.newRun(false)
		f.run.Depth = 2
		f.run.Gifts[game.GiftSoles], f.run.Gifts[game.GiftPouch] = 1, 2
		f.run.HP = 2
		ticks(120)
	case "play":
		dive(0)
		ok = play(14, nil)
	case "sing":
		dive(1)
		ok = play(30, nil)
		for range 50 {
			k := none
			k.Play.Sing[0] = true
			a.advance(k)
		}
		ticks(28)
	case "hunted":
		dive(3)
		ok = play(200, func(g *game.Game) bool {
			for _, h := range g.Hunters {
				if h.State == game.Hunt && h.Lit > 0.5 && h.Pos.Dist(g.P.Pos) < 22 {
					return true
				}
			}
			return false
		})
	case "map":
		dive(1)
		ok = play(70, nil)
		for range 30 {
			k := none
			k.Map = true
			a.advance(k)
		}
	case "pause":
		dive(2)
		ok = play(20, nil)
		k := none
		k.Back = true
		a.advance(k)
		ticks(30)
	case "settings", "controls":
		f.back = scTitle
		f.show(scSettings)
		if name == "controls" {
			f.show(scControls)
			f.sel = 10
		}
		ticks(30)
	case "cleared", "caught":
		dive(1)
		ok = play(60, nil)
		g := f.g
		if name == "cleared" {
			g.Won, g.Over = true, true
		} else {
			g.Over, g.Cause = true, "Shrieker"
			g.P.HP = 0
		}
		ticks(200)
	case "gifts":
		f.newRun(false)
		r := f.run
		g := r.Start()
		g.Won, g.Over = true, true
		r.Finish(g, 1)
		r.Offer = [3]game.Gift{game.GiftSoles, game.GiftArm, game.GiftLinger}
		r.Gifts[game.GiftArm] = 1
		f.show(scGifts)
		f.sel = 1
		ticks(120)
	case "end", "won":
		for i := range 5 {
			f.st.AddRun(store.Result{Score: 300 + i*240, Depth: i + 1, Date: fmt.Sprintf("2026-12-1%d", i)})
		}
		f.newRun(false)
		r := f.run
		r.Depth, r.Score, r.Time, r.Hits = 4, 1640, 812, 5
		r.Done = true
		if name == "won" {
			r.Depth, r.Won, r.Score = game.Depths-1, true, 4120
		}
		f.topped = true
		f.show(scEnd)
		ticks(120)
	default:
		return fmt.Errorf("no screen %q; they are %v", name, Stages)
	}
	if !ok {
		return fmt.Errorf("%s: never got there", name)
	}
	a.Draw(img)
	return nil
}
