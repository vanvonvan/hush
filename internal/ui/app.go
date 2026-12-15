// Package ui is the window: input, screens, sound, and the dive between
// them.
package ui

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/render"
	"github.com/vanvonvan/hush/internal/sound"
	"github.com/vanvonvan/hush/internal/store"
	"github.com/vanvonvan/hush/internal/wave"
)

// Player plays the sound: the speaker, or nothing.
type Player interface {
	Play(sound.Event)
	SetMood(sound.Mood)
	SetMaster(float64)
}

type silent struct{}

func (silent) Play(sound.Event)   {}
func (silent) SetMood(sound.Mood) {}
func (silent) SetMaster(float64)  {}

// App is the whole program as Ebitengine sees it.
type App struct {
	f            *flow
	r            *render.Renderer
	ears         Player
	lastX, lastY float64
	mouseAt      float64 // when the mouse last moved, for the aim mark
	full         bool
	shown        *game.Game
	t            float64
}

// NewApp opens the game. st holds settings and records; p plays the sound,
// or is nil for silence. startErr, if any, is shown on the title.
func NewApp(st *store.Store, p Player, startErr error) *App {
	ebiten.SetWindowTitle("Hush")
	w, h := 1440, 900
	if st.Width > 0 && st.Height > 0 {
		w, h = st.Width, st.Height
	}
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowSizeLimits(900, 560, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)
	a := newApp(st, p)
	if startErr != nil {
		a.f.saveErr = startErr.Error()
	}
	a.full = st.Fullscreen
	ebiten.SetFullscreen(a.full)
	return a
}

func newApp(st *store.Store, p Player) *App {
	if p == nil {
		p = silent{}
	}
	return &App{f: newFlow(st, time.Now, rand.Uint64), r: render.New(), ears: p, mouseAt: -9}
}

func pressed(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if ebiten.IsKeyPressed(k) {
			return true
		}
	}
	return false
}

func justPressed(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if inpututil.IsKeyJustPressed(k) {
			return true
		}
	}
	return false
}

// cursor is where the mouse is, in screen pixels: LayoutF gives every
// device pixel, and so does the cursor. Tests replace it.
var cursor = ebiten.CursorPositionF

// keys reads this tick's input.
func (a *App) keys() Keys {
	mx, my := cursor()
	playing := a.f.screen == scPlay
	k := Keys{
		Up:      justPressed(ebiten.KeyArrowUp, ebiten.KeyW),
		Down:    justPressed(ebiten.KeyArrowDown, ebiten.KeyS),
		Left:    justPressed(ebiten.KeyArrowLeft, ebiten.KeyA),
		Right:   justPressed(ebiten.KeyArrowRight, ebiten.KeyD),
		Confirm: justPressed(ebiten.KeyEnter, ebiten.KeyNumpadEnter) || !playing && justPressed(ebiten.KeySpace),
		Back:    justPressed(ebiten.KeyEscape) || playing && justPressed(ebiten.KeyP),
		Mute:    justPressed(ebiten.KeyM),
		Full: justPressed(ebiten.KeyF11) || pressed(ebiten.KeyAlt) && justPressed(ebiten.KeyEnter) ||
			pressed(ebiten.KeyMeta) && pressed(ebiten.KeyControl) && justPressed(ebiten.KeyF),
		Click:   inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		MX:      mx,
		MY:      my,
		Moved:   mx != a.lastX || my != a.lastY,
		Pressed: justPressedNames(),
		Focused: ebiten.IsFocused(),
	}
	a.lastX, a.lastY = mx, my
	for i, key := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3} {
		if justPressed(key) {
			k.Number = i + 1
		}
	}
	b := a.f.binds
	if b.held(actRight) {
		k.Play.MoveX++
	}
	if b.held(actLeft) {
		k.Play.MoveX--
	}
	if b.held(actDown) {
		k.Play.MoveY++
	}
	if b.held(actUp) {
		k.Play.MoveY--
	}
	k.Play.Creep = b.held(actCreep)
	k.Play.Sing = [3]bool{b.held(actLow), b.held(actMid), b.held(actHigh)}
	k.Play.Throw = b.hit(actThrow)
	k.AimAt = b.byMouse(actThrow)
	k.Map = b.held(actMap)
	return k
}

// Update reads the keys and plays one tick.
func (a *App) Update() error {
	if ebiten.IsWindowBeingClosed() || pressed(ebiten.KeyMeta) && justPressed(ebiten.KeyQ) {
		a.close()
		return ebiten.Termination
	}
	// The green window button changes full screen too: follow it.
	if full := ebiten.IsFullscreen(); full != a.full {
		a.full = full
		a.f.fullWant, a.f.st.Fullscreen = full, full
		a.f.save()
	}
	a.advance(a.keys())
	if a.f.quit {
		a.close()
		return ebiten.Termination
	}
	if a.f.fullWant != a.full {
		a.full = a.f.fullWant
		ebiten.SetFullscreen(a.full)
	}
	if a.f.screen == scPlay {
		ebiten.SetCursorMode(ebiten.CursorModeHidden)
	} else {
		ebiten.SetCursorMode(ebiten.CursorModeVisible)
	}
	return nil
}

// advance plays one tick with the given input.
func (a *App) advance(k Keys) {
	f := a.f
	prev := f.screen
	if k.Moved {
		a.mouseAt = a.t
	}
	if k.AimAt && f.g != nil {
		k.Play.Aim = a.r.ToCell(k.MX, k.MY)
	}
	f.update(k)
	a.t += game.Dt
	g := f.shown()
	if f.opened || g != a.shown {
		f.opened = false
		a.r.Reset()
		a.shown = g
	}
	a.r.Overview = f.mapK
	a.r.Frame = [4]float64{}
	if f.screen == scCleared || f.screen == scCaught {
		u := f.u()
		a.r.Frame = [4]float64{0.05, 230 * u / f.h, 0.9, 1 - (230+250)*u/f.h}
	}
	a.r.Time = a.t
	a.r.Fade = 1
	if g == f.demo {
		a.r.Fade = 0.85
	}
	if f.screen == scCaught && f.g != nil {
		// Out of the dark, slowly.
		a.r.Fade = 0.3 + 0.7*min(1, float64(f.ticks)/90)
	}
	a.hear(g, prev)
}

// hear turns what happened into sound.
func (a *App) hear(g *game.Game, prev screen) {
	f := a.f
	a.ears.SetMaster(f.volume())
	if f.clicked {
		k := sound.Choose
		if prev == scControls || prev == scSettings {
			k = sound.Tick
		}
		a.ears.Play(sound.Event{Kind: k})
	} else if f.moved {
		a.ears.Play(sound.Event{Kind: sound.Tick, Gain: 0.6})
	}
	var m sound.Mood
	m.Drone = 0.55
	m.Muffle = 0.75
	if g != f.demo {
		m.Drone, m.Muffle = 1, 0
		if f.screen == scPause || f.screen == scSettings || f.screen == scControls || f.screen == scHelp {
			m.Muffle = 0.85
		}
	}
	// The cave as it reaches each ear: the field a step to either side.
	p := g.P.Pos
	ear := func(e float64) float64 { return min(1, math.Pow(math.Sqrt(e)/0.15, 0.7)) }
	for n := range 3 {
		l, _, _ := g.F.Hear(p.X-2.5, p.Y, 1<<n)
		r, _, _ := g.F.Hear(p.X+2.5, p.Y, 1<<n)
		m.Ears[n] = [2]float64{ear(l), ear(r)}
	}
	d, _, _ := g.F.Hear(p.X, p.Y, 1<<wave.Other)
	m.Dark = ear(d) * 0.7
	held, which := 0.0, 0
	for n, h := range g.P.Held {
		if h > held {
			held, which = h, n
		}
	}
	m.Breath, m.Note = min(1, held/g.Kit.Breath), which
	if g == f.g {
		m.Danger = f.hunted
	}
	if g == f.g && !f.stepped {
		// Paused: the cave holds its breath.
		m.Ears, m.Dark, m.Breath = [3][2]float64{}, 0, 0
		m.Drone, m.Danger = 0.4, m.Danger*0.4
	}
	if g == f.demo {
		for n := range m.Ears {
			m.Ears[n][0] *= 0.25
			m.Ears[n][1] *= 0.25
		}
		m.Dark *= 0.3
		m.Breath = 0
	}
	a.ears.SetMood(m)
	if f.stepped && g == f.g {
		for _, e := range g.Events {
			a.sound(g, e)
		}
	}
}

// sound plays one event, from where it happened.
func (a *App) sound(g *game.Game, e game.Event) {
	d := e.At.Dist(g.P.Pos)
	s := sound.Event{Gain: 1, Note: e.Note, Pan: min(1, max(-1, (e.At.X-g.P.Pos.X)/30))}
	far := 1 / (1 + d/16)
	switch e.Kind {
	case game.Step:
		s.Kind, s.Gain, s.Pan = sound.Step, 0.25+0.75*e.Gain, 0
	case game.Breathe:
		s.Kind, s.Pan = sound.Breathe, 0
	case game.Sing:
		s.Kind, s.Gain, s.Pan = sound.Sing, 0.6+0.4*e.Gain, 0
	case game.Throw:
		s.Kind, s.Pan = sound.Throw, 0
	case game.Clack:
		s.Kind, s.Gain = sound.Clack, far*1.4
	case game.Pickup:
		s.Kind = sound.Pickup
	case game.Ring:
		s.Kind, s.Gain = sound.Ring, far*min(1, e.Gain)
	case game.Heart:
		s.Kind, s.Gain = sound.Heart, max(0.5, far)
	case game.Opened:
		s.Kind, s.Pan = sound.Opened, 0
	case game.Hurt:
		s.Kind, s.Pan = sound.Hurt, 0
	case game.Died:
		s.Kind, s.Pan = sound.Died, 0
	case game.Down:
		s.Kind, s.Pan = sound.Down, 0
	case game.Woke:
		s.Kind, s.Gain = sound.Woke, max(0.3, far)
	case game.Roar:
		s.Kind, s.Gain = sound.Roar, max(0.35, far)
	case game.Inhaling:
		s.Kind, s.Gain = sound.Inhale, far
	case game.Shriek:
		s.Kind, s.Gain = sound.Shriek, max(0.3, far)
	case game.Spotted:
		s.Kind = sound.Spotted
	case game.Click:
		s.Kind, s.Gain = sound.Click, far*0.9
		if d > 80 {
			return
		}
	default:
		return
	}
	a.ears.Play(s)
}

// close remembers the window size before the program ends.
func (a *App) close() {
	if !a.full {
		a.f.st.Width, a.f.st.Height = ebiten.WindowSize()
	}
	a.f.save()
}

// Draw paints the cave and the screen on top of it.
func (a *App) Draw(screen *ebiten.Image) {
	b := screen.Bounds()
	a.f.w, a.f.h = float64(b.Dx()), float64(b.Dy())
	g := a.f.shown()
	a.r.Draw(screen, g)
	a.drawScreen(screen, g)
}

// LayoutF asks for every pixel the display has.
func (a *App) LayoutF(w, h float64) (float64, float64) {
	s := ebiten.Monitor().DeviceScaleFactor()
	return w * s, h * s
}

// Layout is not used: LayoutF is.
func (a *App) Layout(int, int) (int, int) { panic("LayoutF is used instead") }
