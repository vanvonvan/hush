package wave

import "math"

// Resonator is a crystal: an oscillator tuned to one note, pushed by the
// field in the air round it and singing back into it. A note at its own pitch
// builds it up; others hardly move it.
type Resonator struct {
	X, Y  float64
	Omega float64 // its pitch, radians a step
	Q     float64 // how sharply tuned, and how long it rings
	Layer int     // where its own song goes
	Gain  float64 // how loud it sings back

	ring []int32 // the air round it
	x, v float64
}

// AddResonator tunes the crystal cells within radius of (x, y) to omega.
func (f *Field) AddResonator(x, y, radius, omega float64, layer int) *Resonator {
	r := &Resonator{X: x, Y: y, Omega: omega, Q: 40, Layer: layer, Gain: 0.35}
	rr := int(math.Ceil(radius)) + 2
	cx, cy := int(math.Floor(x)), int(math.Floor(y))
	seen := map[int32]bool{}
	for yy := cy - rr; yy <= cy+rr; yy++ {
		for xx := cx - rr; xx <= cx+rr; xx++ {
			if xx < 1 || yy < 1 || xx >= f.W-1 || yy >= f.H-1 {
				continue
			}
			i := yy*f.W + xx
			if f.Mat[i] != Crystal {
				continue
			}
			for _, j := range []int{i - 1, i + 1, i - f.W, i + f.W} {
				if !f.Mat[j].Solid() && !seen[int32(j)] {
					seen[int32(j)] = true
					r.ring = append(r.ring, int32(j))
				}
			}
		}
	}
	f.Res = append(f.Res, r)
	return r
}

// Level is how strongly it rings, about the size of the field that drives it.
func (r *Resonator) Level() float64 {
	if r.Omega == 0 {
		return 0
	}
	return math.Hypot(r.x, r.v/r.Omega) * r.Omega / r.Q * 2
}

// Excite rings it as if struck.
func (r *Resonator) Excite(a float64) { r.x += a * r.Q / r.Omega / 2 }

// step listens to the air round the crystal and sings back into it.
func (r *Resonator) step(f *Field) {
	if len(r.ring) == 0 {
		return
	}
	var drive float64
	for l := range Layers {
		u := f.U[l]
		for _, i := range r.ring {
			drive += float64(u[i])
		}
	}
	drive /= float64(len(r.ring))
	w := r.Omega
	r.v += -w*w*r.x - w/r.Q*r.v + w*drive
	r.x += r.v
	out := float32(r.Gain * r.x * w / r.Q / float64(len(r.ring)) * 4)
	u := f.U[r.Layer]
	for _, i := range r.ring {
		u[i] += out
	}
}

// Heard is the sound energy of one layer in the air round the crystal.
func (r *Resonator) Heard(f *Field, l int) float64 {
	if len(r.ring) == 0 {
		return 0
	}
	u, p := f.U[l], f.P[l]
	var e float64
	for _, i := range r.ring {
		v := float64(u[i] - p[i])
		e += float64(u[i])*float64(u[i]) + v*v/C2
	}
	return e / float64(len(r.ring))
}
