// Command shot runs the real renderer without a visible window and saves
// pictures.
//
//	go run ./tools/shot -out build/shots              every scene
//	go run ./tools/shot -perf low                     time a frame
//	go run ./tools/shot -w 2880 -h 1800 low           at Retina size
//
// A scene is a short scripted play of the first cave: "low", "mid", "high",
// "walk", or one of the screens. Add "@TICKS" to stop at another moment,
// "~SEED" for another cave and "^DEPTH" for a deeper one. "bot" lets the
// test bot play. "ui:NAME" draws one of the game's screens (ui.Stages);
// "ui" alone draws them all.
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/render"
	"github.com/vanvonvan/hush/internal/ui"
)

var scenes = []string{"low", "mid", "high", "walk", "chord"}

type host struct {
	out  string
	w, h int
	perf bool
	only []string
	done bool
}

// play runs a scene's script and returns the game at its end.
func play(r *render.Renderer, name string) *game.Game {
	seed, stop, depth := uint64(1), 0, 0
	// Suffixes: ~SEED, @TICKS, ^DEPTH, in any order.
	for {
		i := strings.LastIndexAny(name, "~@^")
		if i < 0 {
			break
		}
		v, _ := strconv.Atoi(name[i+1:])
		switch name[i] {
		case '~':
			seed = uint64(v)
		case '@':
			stop = v
		case '^':
			depth = v
		}
		name = name[:i]
	}
	g := game.New(cave.Generate(seed, game.CaveSpec(depth)), depth, game.DefaultKit())
	if strings.HasPrefix(name, "meet-") {
		// One hunter of a kind, 18 cells off, and a middle note sung at it.
		k := map[string]game.Kind{"drifter": game.Drifter, "sleeper": game.Sleeper, "shrieker": game.Shrieker, "mimic": game.Mimic, "skitter": game.Skitter}[name[5:]]
		g.Hunters = nil
		at := g.P.Pos
		for _, a := range []float64{0, 0.8, -0.8, 1.6, -1.6, 2.4, 3.1} {
			q := cave.P{X: at.X + 18*math.Cos(a), Y: at.Y + 18*math.Sin(a)}
			if g.Map.Open(q) {
				at = q
				break
			}
		}
		h := game.NewHunter(k, at)
		h.Face = math.Atan2(g.P.Pos.Y-at.Y, g.P.Pos.X-at.X)
		g.Hunters = append(g.Hunters, h)
		if stop == 0 {
			stop = 50
		}
		for t := range stop {
			var in game.Input
			in.Sing[1] = t >= 5 && t < 30
			g.Step(in)
			h.Pos = at
			r.Time += game.Dt
		}
		return g
	}
	if name == "bot" {
		b := game.NewBot(1, 0.7)
		for range stop {
			g.Step(b.Play(g))
			r.Time += game.Dt
		}
		return g
	}
	script := func(t int) game.Input {
		in := game.Input{}
		switch name {
		case "low", "mid", "high":
			n := map[string]int{"low": 0, "mid": 1, "high": 2}[name]
			in.Sing[n] = t >= 20 && t < 50
		case "walk":
			in.MoveX, in.MoveY = 1, 0.3
		case "chord":
			in.Sing = [3]bool{t < 40, t > 20 && t < 60, t > 40 && t < 80}
			in.MoveX = 0.5
		}
		return in
	}
	if stop == 0 {
		stop = map[string]int{"low": 85, "mid": 80, "high": 72, "walk": 150, "chord": 120}[name]
	}
	for t := range stop {
		g.Step(script(t))
		r.Time += game.Dt
	}
	return g
}

func (h *host) Update() error {
	if h.done {
		return ebiten.Termination
	}
	h.done = true
	for _, name := range h.only {
		if strings.HasPrefix(name, "art:") {
			w, ht := h.w, h.h
			switch name[4:] {
			case "icon":
				w, ht = 1024, 1024
			case "banner":
				w, ht = 1600, 500
			case "social-preview":
				w, ht = 1280, 640
			}
			img := ebiten.NewImage(w, ht)
			ui.PaintArt(name[4:], img)
			h.save(img, name[4:])
			continue
		}
		if strings.HasPrefix(name, "ui:") {
			img := ebiten.NewImage(h.w, h.h)
			if err := ui.Stage(name[3:], img); err != nil {
				log.Fatal(err)
			}
			h.save(img, name[3:])
			img.Deallocate()
			continue
		}
		r := render.New()
		img := ebiten.NewImage(h.w, h.h)
		g := play(r, name)
		if h.perf {
			px := make([]byte, 4)
			sync := func() { img.SubImage(image.Rect(0, 0, 1, 1)).(*ebiten.Image).ReadPixels(px) }
			r.Draw(img, g)
			sync()
			const n = 40
			start := time.Now()
			for range n {
				g.Step(game.Input{})
			}
			sim := time.Since(start)
			start = time.Now()
			for range n {
				r.Draw(img, g)
			}
			cpu := time.Since(start)
			sync()
			log.Printf("%s at %dx%d: drawing %.2f ms (CPU %.2f), a tick of sound %.2f ms", name, h.w, h.h,
				float64(time.Since(start).Microseconds())/1000/n, float64(cpu.Microseconds())/1000/n, float64(sim.Microseconds())/1000/n)
			continue
		}
		r.Draw(img, g)
		h.save(img, strings.NewReplacer("@", "-", "~", "-s", "^", "-d").Replace(name))
		img.Deallocate()
	}
	return ebiten.Termination
}

func (h *host) save(img *ebiten.Image, name string) {
	pix := image.NewRGBA(img.Bounds())
	img.ReadPixels(pix.Pix)
	path := filepath.Join(h.out, name+".png")
	os.MkdirAll(h.out, 0o755)
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, pix); err != nil {
		log.Fatal(err)
	}
}

func (h *host) Draw(*ebiten.Image)          {}
func (h *host) Layout(w, h2 int) (int, int) { return w, h2 }

func main() {
	h := &host{}
	flag.StringVar(&h.out, "out", "build/shots", "folder for the pictures")
	flag.IntVar(&h.w, "w", 1600, "width in pixels")
	flag.IntVar(&h.h, "h", 1000, "height in pixels")
	flag.BoolVar(&h.perf, "perf", false, "time drawing instead of saving pictures")
	flag.Parse()
	h.only = flag.Args()
	if len(h.only) == 1 && h.only[0] == "ui" {
		h.only = nil
		for _, s := range ui.Stages {
			h.only = append(h.only, "ui:"+s)
		}
	}
	if len(h.only) == 0 {
		h.only = scenes
	}
	ebiten.SetWindowVisible(false)
	if err := ebiten.RunGame(h); err != nil {
		log.Fatal(err)
	}
}
