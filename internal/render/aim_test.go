package render

import (
	"math"
	"testing"

	"github.com/vanvonvan/hush/internal/cave"
)

// The cell under the mouse is the cell drawn there, whatever the screen's
// size and however much smaller the scene is drawn than the screen.
func TestAimIsExactOnEveryScreen(t *testing.T) {
	m := &cave.Map{W: 300, H: 200}
	for _, sc := range []struct{ dw, dh, sw, sh float64 }{
		{1440, 900, 1440, 900},
		{2880, 1800, 2966, 1854}, // Retina, the scene shrunk to its pixel limit
		{5120, 2880, 3128, 1760},
		{1000, 1600, 1000, 1600}, // tall
	} {
		r := &Renderer{m: m, w: sc.sw, h: sc.sh, dw: sc.dw, dh: sc.dh, Cam: cave.P{X: 120.3, Y: 77.8}}
		for _, ov := range []float64{0, 0.5, 1} {
			r.Overview = ov
			for _, p := range []cave.P{{X: 120.3, Y: 77.8}, {X: 100, Y: 60}, {X: 150.25, Y: 95.5}} {
				x, y := r.OnScreen(p)
				q := r.ToCell(x, y)
				if math.Abs(q.X-p.X) > 1e-9 || math.Abs(q.Y-p.Y) > 1e-9 {
					t.Fatalf("%v overview %v: %v drawn at %.1f,%.1f, but the mouse there means %v", sc, ov, p, x, y, q)
				}
			}
			// The middle of the screen is the camera.
			if ov == 0 {
				if q := r.ToCell(sc.dw/2, sc.dh/2); math.Abs(q.X-r.Cam.X) > 1e-9 || math.Abs(q.Y-r.Cam.Y) > 1e-9 {
					t.Fatalf("%v: the middle is %v, not the camera", sc, q)
				}
			}
		}
	}
}
