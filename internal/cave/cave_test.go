package cave

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"testing"

	"github.com/vanvonvan/hush/internal/wave"
)

var spec = Spec{W: 360, H: 240, Open: 0.5, Moss: 6, Extra: 4}

func TestSameSeedSameCave(t *testing.T) {
	a, b := Generate(7, spec), Generate(7, spec)
	for i := range a.Mat {
		if a.Mat[i] != b.Mat[i] {
			t.Fatal("one seed gave two caves")
		}
	}
	c := Generate(8, spec)
	same := 0
	for i := range a.Mat {
		if a.Mat[i] == c.Mat[i] {
			same++
		}
	}
	if same == len(a.Mat) {
		t.Fatal("two seeds gave the same cave")
	}
}

func TestEveryCaveIsPlayable(t *testing.T) {
	for seed := uint64(1); seed <= 60; seed++ {
		m := Generate(seed, spec)
		at := func(p P) int { return int(math.Floor(p.Y))*m.W + int(math.Floor(p.X)) }
		if !m.Open(m.Start) || !m.Open(m.Exit) {
			t.Fatalf("seed %d: start or exit in rock", seed)
		}
		if m.Dist[at(m.Exit)] < int32(m.W)/2 {
			t.Fatalf("seed %d: the way down is only %d cells from the start", seed, m.Dist[at(m.Exit)])
		}
		hearts := 0
		for _, c := range m.Crystals {
			if !c.Heart {
				continue
			}
			hearts |= 1 << c.Note
			if m.Mat[at(c.At)] != wave.Crystal {
				t.Fatalf("seed %d: a heart isn't crystal", seed)
			}
			// Reachable: an open cell next to it is walkable from the start.
			near := false
			for dy := -8; dy <= 8 && !near; dy++ {
				for dx := -8; dx <= 8; dx++ {
					x, y := int(c.At.X)+dx, int(c.At.Y)+dy
					if x > 0 && y > 0 && x < m.W && y < m.H && m.Dist[y*m.W+x] >= 0 {
						near = true
						break
					}
				}
			}
			if !near {
				t.Fatalf("seed %d: a heart can't be reached", seed)
			}
		}
		if hearts != 7 {
			t.Fatalf("seed %d: hearts for notes %b, want all three", seed, hearts)
		}
		if m.space(m.Start) < 4 {
			t.Fatalf("seed %d: the start is cramped", seed)
		}
		for i, c := range m.Mat {
			if c == wave.Air && m.Dist[i] < 0 {
				t.Fatalf("seed %d: an open cell can't be reached", seed)
			}
		}
	}
}

func TestFallbackIsPlayable(t *testing.T) {
	m := fallback(spec)
	if !m.Open(m.Start) || !m.Open(m.Exit) || len(m.Crystals) != 3 {
		t.Fatal("the fallback cave isn't playable")
	}
}

// TestPicture writes a few caves as pictures when HUSH_PICTURES names a folder.
func TestPicture(t *testing.T) {
	dir := os.Getenv("HUSH_PICTURES")
	if dir == "" {
		t.Skip("set HUSH_PICTURES to a folder to see the caves")
	}
	for seed := uint64(1); seed <= 4; seed++ {
		m := Generate(seed, spec)
		img := image.NewRGBA(image.Rect(0, 0, m.W, m.H))
		for i, c := range m.Mat {
			col := color.RGBA{20, 20, 24, 255}
			switch c {
			case wave.Rock:
				col = color.RGBA{90, 90, 100, 255}
			case wave.Moss:
				col = color.RGBA{30, 90, 50, 255}
			case wave.Crystal:
				col = color.RGBA{200, 120, 255, 255}
			}
			img.Set(i%m.W, i/m.W, col)
		}
		for _, p := range []P{m.Start, m.Exit} {
			for d := -2; d <= 2; d++ {
				img.Set(int(p.X)+d, int(p.Y), color.RGBA{255, 220, 0, 255})
				img.Set(int(p.X), int(p.Y)+d, color.RGBA{255, 220, 0, 255})
			}
		}
		f, _ := os.Create(dir + "/cave" + string(rune('0'+seed)) + ".png")
		png.Encode(f, img)
		f.Close()
	}
}
