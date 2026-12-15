package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/vanvonvan/hush/internal/cave"
	"github.com/vanvonvan/hush/internal/game"
	"github.com/vanvonvan/hush/internal/store"
)

type screen int

const (
	scTitle    screen = iota
	scPick            // practice: which depth
	scHelp            // how to play
	scBrief           // before a dive: the depth and what lives there
	scPlay            // in the dark
	scPause           // paused
	scCleared         // the way down was taken: the cave as remembered
	scCaught          // the last hit: the cave as remembered
	scGifts           // choose a gift
	scEnd             // the run is over
	scSettings        // volume and such
	scControls        // the keys
)

// mode is what kind of dive is on.
type mode int

const (
	modeRun      mode = iota // eight dives, gifts between
	modeDaily                // the same eight dives for everyone today
	modePractice             // one dive at any depth, nothing kept
)

// Keys is one tick's input.
type Keys struct {
	Up, Down, Left, Right bool
	Confirm, Back, Mute   bool
	Full, Click, Moved    bool
	MX, MY                float64
	Number                int
	Pressed               []string
	Focused               bool
	Play                  game.Input
	Map                   bool // the map is held
	AimAt                 bool // Play.Aim should be set from MX, MY
}

// entry is a line of a menu.
type entry struct {
	label  string
	note   string
	value  string
	do     func()
	change func(d int)
}

// toast is a line of text in the middle of a dive.
type toast struct {
	text, sub string
	age, life float64
	tone      int // 0 plain, 1 alarm, 2 good
}

// The creatures, as the brief and the help tell of them.
var creatures = [5]struct{ name, what string }{
	game.Drifter:  {"Drifters", "Drift towards any sound they hear. They can't hear you creep."},
	game.Sleeper:  {"Sleepers", "Sleep by the hearts. A low note wakes them; high ones don't."},
	game.Shrieker: {"Shriekers", "Shriek, and hear the echo off you. Hide in moss when one draws breath."},
	game.Mimic:    {"Mimics", "Sing your notes back, louder, and bring others to them."},
	game.Skitter:  {"Skitters", "Small, quick, in packs. They hear even soft steps."},
}

// flow is everything but the drawing: which screen, and what keys do.
type flow struct {
	st    *store.Store
	now   func() time.Time
	seed  func() uint64
	binds binds

	screen, back screen
	ticks        int // on this screen
	sel          int
	w, h         float64
	quit         bool
	fullWant     bool
	saveErr      string

	demo    *game.Game // the cave behind the menus
	demoBot *game.Bot
	g       *game.Game
	run     *game.Run
	mode    mode
	depth   int // practice depth
	hits    int // this dive
	stepped bool
	opened  bool // a dive has just been set up
	mapK    float64

	toasts  []toast
	told    map[string]bool // first-dive lessons given
	topped  bool            // the run was the best yet
	capture int             // which control is waiting for a key; -1 for none
	clicked bool            // something was chosen this tick
	moved   bool            // the menu selection moved this tick
	hunted  float64         // 0 to 1: something is hunting the player
}

func newFlow(st *store.Store, now func() time.Time, seed func() uint64) *flow {
	f := &flow{st: st, now: now, seed: seed, binds: loadBinds(st.Controls), fullWant: st.Fullscreen, capture: -1, w: 1440, h: 900}
	f.setDemo()
	return f
}

// setDemo lets a bot wander a cave behind the menus.
func (f *flow) setDemo() {
	m := cave.Generate(11, game.CaveSpec(2))
	f.demo = game.New(m, 2, game.DefaultKit())
	f.demoBot = game.NewBot(7, 1)
	f.demo.P.HP = 99
	for range 60 * 6 {
		f.demo.Step(f.demoBot.Play(f.demo))
	}
}

func (f *flow) save() {
	f.st.Controls = f.binds.save()
	if err := f.st.Save(); err != nil {
		f.saveErr = "Your records couldn't be saved. The disk may be full."
	}
}

func (f *flow) volume() float64 {
	if f.st.Muted {
		return 0
	}
	return f.st.Volume
}

func (f *flow) show(s screen) {
	f.screen, f.ticks, f.sel, f.capture = s, 0, 0, -1
}

// shown is the game being drawn.
func (f *flow) shown() *game.Game {
	switch f.screen {
	case scPlay, scPause, scCleared, scCaught:
		if f.g != nil {
			return f.g
		}
	case scSettings, scControls, scHelp:
		if f.back == scPause && f.g != nil {
			return f.g
		}
	}
	return f.demo
}

func (f *flow) today() string { return store.Today(f.now()) }

// startDive begins the current dive.
func (f *flow) startDive() {
	f.toasts, f.hits, f.mapK, f.hunted = nil, 0, 0, 0
	f.told = map[string]bool{}
	switch f.mode {
	case modePractice:
		m := cave.Generate(f.seed(), game.CaveSpec(f.depth))
		f.g = game.New(m, f.depth, game.DefaultKit())
	default:
		f.g = f.run.Start()
	}
	f.opened = true
	f.show(scPlay)
	if !f.st.SeenHelp {
		f.st.SeenHelp = true
		f.save()
		f.back = scPlay
		f.show(scHelp)
	}
}

func (f *flow) newRun(daily bool) {
	if daily {
		f.run = game.NewRun(game.DailySeed(f.today()))
		f.run.Daily = f.today()
		f.mode = modeDaily
	} else {
		f.run = game.NewRun(f.seed())
		f.mode = modeRun
	}
	f.keepRun()
	f.show(scBrief)
}

func (f *flow) keepRun() {
	if f.run.Done {
		f.st.Run = nil
	} else {
		r := *f.run
		f.st.Run = &r
	}
	f.save()
}

func (f *flow) resumeRun() {
	r := *f.st.Run
	f.run = &r
	f.mode = modeRun
	if r.Daily != "" {
		f.mode = modeDaily
	}
	if r.Choose {
		f.g = nil
		f.show(scGifts)
		return
	}
	f.show(scBrief)
}

// diveOver takes the finished dive to wherever it counts.
func (f *flow) diveOver() {
	g := f.g
	if f.mode == modePractice {
		if g.Won {
			f.show(scCleared)
		} else {
			f.show(scCaught)
		}
		return
	}
	f.run.Finish(g, f.hits)
	if f.run.Done {
		res := store.Result{Score: f.run.Score, Depth: f.run.Depth, Won: f.run.Won, Daily: f.run.Daily != "",
			Date: f.today(), Seconds: int(f.run.Time), Cause: f.run.Cause}
		if f.run.Won {
			res.Depth = game.Depths
		}
		f.topped = f.st.AddRun(res)
		if f.run.Daily != "" && f.run.Daily == f.today() {
			f.st.AddDaily(f.today(), f.run.Score)
		}
	}
	f.keepRun()
	if g.Won {
		f.show(scCleared)
	} else {
		f.show(scCaught)
	}
}

func (f *flow) toast(t toast) {
	if t.life == 0 {
		t.life = 4
	}
	f.toasts = append(f.toasts, t)
	if len(f.toasts) > 3 {
		f.toasts = f.toasts[1:]
	}
}

// lesson gives a first-dive lesson once.
func (f *flow) lesson(id, text, sub string) {
	if f.told[id] {
		return
	}
	f.told[id] = true
	f.toast(toast{text: text, sub: sub, life: 6})
}

func clock(s float64) string {
	n := int(math.Max(0, s))
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

// update plays one tick.
func (f *flow) update(k Keys) {
	f.ticks++
	f.stepped, f.clicked, f.moved = false, false, false
	if k.Full {
		f.fullWant = !f.fullWant
		f.st.Fullscreen = f.fullWant
		f.save()
		return
	}
	if k.Mute && f.capture < 0 {
		f.st.Muted = !f.st.Muted
		f.save()
	}
	if f.shown() == f.demo {
		f.demo.Step(f.demoBot.Play(f.demo))
		f.demo.P.HP = 99
		if f.demo.Over {
			f.setDemo()
		}
	}
	switch f.screen {
	case scPlay:
		f.play(k)
	case scCleared, scCaught:
		f.g.Step(game.Input{})
		f.stepped = true
		f.mapK = min(1, f.mapK+1.0/70)
		f.menu(k)
	case scHelp:
		if f.ticks > 20 && (k.Confirm || k.Back || k.Click) {
			f.clicked = true
			f.show(f.back)
		}
	default:
		f.mapK = max(0, f.mapK-1.0/20)
		f.menu(k)
	}
}

// play plays a tick in the dark.
func (f *flow) play(k Keys) {
	if k.Back || !k.Focused {
		f.back = scPlay
		f.show(scPause)
		return
	}
	g := f.g
	g.Step(k.Play)
	f.stepped = true
	if k.Map {
		f.mapK = min(1, f.mapK+1.0/14)
	} else {
		f.mapK = max(0, f.mapK-1.0/10)
	}
	for i := range f.toasts {
		f.toasts[i].age += game.Dt
	}
	for len(f.toasts) > 0 && f.toasts[0].age > f.toasts[0].life {
		f.toasts = f.toasts[1:]
	}
	hunted := false
	for _, h := range g.Hunters {
		if (h.State == game.Hunt || h.State == game.Lunge || h.State == game.Inhale) && h.Pos.Dist(g.P.Pos) < 45 {
			hunted = true
		}
	}
	if hunted {
		f.hunted = min(1, f.hunted+game.Dt*1.5)
	} else {
		f.hunted = max(0, f.hunted-game.Dt*0.4)
	}
	for _, e := range g.Events {
		switch e.Kind {
		case game.Hurt:
			f.hits++
			left := g.P.HP
			sub := fmt.Sprintf("%d more and it's over", left)
			if left == 1 {
				sub = "One more and it's over"
			}
			f.toast(toast{text: "Caught", sub: sub, tone: 1, life: 2.5})
		case game.Heart:
			n := 0
			for _, c := range g.Crystals {
				if c.Heart && c.Awake {
					n++
				}
			}
			sub := fmt.Sprintf("%d of 3 awake", n)
			if n == 3 {
				sub = "The way down is open"
			}
			f.toast(toast{text: [3]string{"The low heart wakes", "The middle heart wakes", "The high heart wakes"}[min(max(e.Note, 0), 2)], sub: sub, tone: 2, life: 3})
		case game.Opened:
			f.lesson("open", "The way down is open", "Find the turning light")
		case game.Spotted:
			f.lesson("shriek", "It heard you", "Moss swallows sound. Hide in it when a shrieker draws breath.")
		}
	}
	f.teach()
	if g.Over && g.Time-g.EndedAt() > endWait(g) {
		f.diveOver()
	}
}

// endWait is how long a finished dive lingers before its screen.
func endWait(g *game.Game) float64 {
	if g.Won {
		return 1.2
	}
	return 1.6
}

// teach gives the lessons of the first dive, each when it is needed.
func (f *flow) teach() {
	g := f.g
	if g.Depth > 0 || f.mode == modePractice && f.st.Played > 0 {
		return
	}
	b := f.binds
	switch {
	case g.Time > 1 && g.Time < 2:
		f.lesson("dark", "Down here you are blind", "Sound is how you see. Your steps show a little; a song shows more.")
	case g.Time > 7:
		f.lesson("sing", "Hold "+b.short(actLow)+", "+b.short(actMid)+" or "+b.short(actHigh)+" to draw breath, and let go to sing",
			"Low notes go far and round corners. High ones stop at walls.")
	}
	for _, c := range g.Crystals {
		if c.Heart && !c.Awake && c.At.Dist(g.P.Pos) < 30 && f.told["sing"] {
			f.lesson("heart", "A heart. Sing its own note at it", "Three hearts wake, and the way down opens")
		}
	}
	for _, h := range g.Hunters {
		if h.Lit > 0.4 && h.Pos.Dist(g.P.Pos) < 40 && g.Time > 3 {
			f.lesson("drifter", "Something drifts towards sound", "Hold "+b.short(actCreep)+" to creep: it can't hear that")
		}
	}
	if f.told["drifter"] && f.told["heart"] && g.P.Stones > 0 {
		f.lesson("stone", b.short(actThrow)+" throws a stone", "Its clatter draws them away from you")
	}
	if f.told["stone"] {
		f.lesson("map", "Hold "+b.short(actMap)+" for the map", "Only what you have lit is on it")
	}
}

// entries are the lines of the screen's menu.
func (f *flow) entries() []entry {
	switch f.screen {
	case scTitle:
		var out []entry
		if r := f.st.Run; r != nil {
			what := "Run"
			if r.Daily != "" {
				what = "Today's run"
			}
			out = append(out, entry{label: "Go on", note: fmt.Sprintf("%s, depth %d of %d, %d %s", what, r.Depth+1, game.Depths, r.HP, plural(r.HP, "wound left", "wounds left")), do: f.resumeRun})
		}
		today := "Eight caves, the same for everyone today."
		if s, ok := f.st.Daily[f.today()]; ok {
			today = fmt.Sprintf("Your best today: %d.", s)
		}
		return append(out,
			entry{label: "New run", note: "Eight caves down. A gift after each one.", do: func() { f.newRun(false) }},
			entry{label: "Today's caves", note: today, do: func() { f.newRun(true) }},
			entry{label: "Practice", note: "One cave at any depth. Nothing is kept.", do: func() { f.show(scPick) }},
			entry{label: "How to play", do: func() { f.back = scTitle; f.show(scHelp) }},
			entry{label: "Settings", do: func() { f.back = scTitle; f.show(scSettings) }},
			entry{label: "Quit", do: func() { f.quit = true }},
		)
	case scPick:
		var out []entry
		for d := range game.Depths {
			out = append(out, entry{label: fmt.Sprintf("Depth %d", d+1), note: depthNote(d), do: func() {
				f.mode, f.depth = modePractice, d
				f.startDive()
			}})
		}
		return append(out, entry{label: "Back", do: f.goBack})
	case scBrief:
		return []entry{
			{label: "Go down", do: f.startDive},
			{label: "Save and leave", do: f.home},
		}
	case scPause:
		leave := "Give up the run"
		if f.mode == modePractice {
			leave = "Leave"
		}
		return []entry{
			{label: "Carry on", do: f.goBack},
			{label: "How to play", do: func() { f.back = scPause; f.show(scHelp) }},
			{label: "Settings", do: func() { f.back = scPause; f.show(scSettings) }},
			{label: leave, do: f.leave},
		}
	case scSettings:
		onOff := func(b bool) string {
			if b {
				return "On"
			}
			return "Off"
		}
		vol := fmt.Sprintf("%d%%", int(math.Round(f.st.Volume*100)))
		if f.st.Muted {
			vol = "Muted"
		}
		return []entry{
			{label: "Volume", value: vol, change: func(d int) {
				f.st.Muted = false
				f.st.Volume = min(1, max(0, math.Round(f.st.Volume*10+float64(d))/10))
			}},
			{label: "Full screen", value: onOff(f.fullWant), change: func(int) { f.fullWant = !f.fullWant; f.st.Fullscreen = f.fullWant }},
			{label: "Flashes", value: onOff(!f.st.Calm), change: func(int) { f.st.Calm = !f.st.Calm }},
			{label: "Controls", do: func() { f.show(scControls) }},
			{label: "Back", do: f.goBack},
		}
	case scControls:
		var out []entry
		for a := range numActions {
			for s := range 2 {
				out = append(out, entry{label: actionLabels[a], value: bindLabel(f.binds[a][s]), do: func() { f.capture = int(a)*2 + s }})
			}
		}
		return append(out,
			entry{label: "Put back the usual keys", do: func() { f.binds = defaultBinds(); f.save() }},
			entry{label: "Back", do: f.goBack})
	case scCleared:
		switch {
		case f.mode == modePractice:
			return []entry{{label: "Another cave", do: f.startDive}, {label: "Leave", do: f.home}}
		case f.run.Done:
			return []entry{{label: "Go on", do: func() { f.show(scEnd) }}}
		}
		return []entry{{label: "Choose a gift", do: func() { f.show(scGifts) }}}
	case scCaught:
		if f.mode == modePractice {
			return []entry{{label: "Try again", do: f.startDive}, {label: "Leave", do: f.home}}
		}
		return []entry{{label: "Go on", do: func() { f.show(scEnd) }}}
	case scGifts:
		var out []entry
		for i, gift := range f.run.Offer {
			info := game.Gifts[gift]
			note := ""
			if n := f.run.Gifts[gift]; n > 0 {
				note = fmt.Sprintf("You have %d", n)
			}
			out = append(out, entry{label: info.Name, value: info.What, note: note, do: func() {
				f.run.Pick(i)
				f.keepRun()
				f.show(scBrief)
			}})
		}
		return out
	case scEnd:
		return []entry{{label: "New run", do: func() { f.newRun(false) }}, {label: "Leave", do: f.home}}
	}
	return nil
}

// depthNote says what lives at a depth.
func depthNote(d int) string {
	seen := map[game.Kind]bool{}
	var names []string
	for _, k := range game.Roster(d) {
		if !seen[k] {
			seen[k] = true
			names = append(names, creatures[k].name)
		}
	}
	s := ""
	for i, n := range names {
		switch {
		case i == 0:
			s = n
		case i == len(names)-1:
			s += " and " + lower(n)
		default:
			s += ", " + lower(n)
		}
	}
	return s + "."
}

func lower(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]+'a'-'A') + s[1:]
}

// newAt is the creature first met at a depth, if any.
func newAt(d int) (game.Kind, bool) {
	before := map[game.Kind]bool{}
	if d > 0 {
		for _, k := range game.Roster(d - 1) {
			before[k] = true
		}
	}
	for _, k := range game.Roster(d) {
		if !before[k] {
			return k, true
		}
	}
	return 0, false
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (f *flow) home() {
	f.g = nil
	f.show(scTitle)
}

// leave gives up the dive, and the run with it.
func (f *flow) leave() {
	if f.mode == modePractice || f.g == nil {
		f.home()
		return
	}
	f.g.Over, f.g.Cause = true, "gave up"
	f.g.P.HP = 0
	f.run.Finish(f.g, f.hits)
	f.topped = f.st.AddRun(store.Result{Score: f.run.Score, Depth: f.run.Depth, Daily: f.run.Daily != "",
		Date: f.today(), Seconds: int(f.run.Time), Cause: "gave up"})
	f.keepRun()
	f.show(scEnd)
}

// goBack leaves a screen for the one before.
func (f *flow) goBack() {
	switch f.screen {
	case scControls:
		f.show(scSettings)
	case scSettings, scHelp:
		f.save()
		f.show(f.back)
		if f.back == scPause {
			f.back = scPlay
		}
	case scPause:
		f.show(scPlay)
	case scPick:
		f.home()
	case scTitle, scGifts, scCleared, scCaught, scEnd:
	default:
		f.home()
	}
}

// menu moves through a menu and does what is chosen.
func (f *flow) menu(k Keys) {
	es := f.entries()
	if f.capture >= 0 {
		f.captureKey(k)
		return
	}
	if len(es) == 0 {
		return
	}
	f.sel = min(max(f.sel, 0), len(es)-1)
	was := f.sel
	n := len(es)
	grid := f.screen == scControls
	cards := f.screen == scGifts
	step := func(d int) { f.sel = ((f.sel+d)%n + n) % n }
	switch {
	case grid && k.Up:
		if f.sel >= n-1 {
			f.sel--
		} else {
			f.sel = max(0, f.sel-2)
		}
	case grid && k.Down:
		if f.sel == n-2 {
			f.sel++
		} else {
			f.sel = min(n-2, f.sel+2)
		}
	case grid && (k.Left || k.Right) && f.sel < n-2:
		f.sel ^= 1
	case cards && (k.Left || k.Up):
		step(-1)
	case cards && (k.Right || k.Down):
		step(1)
	case k.Up:
		step(-1)
	case k.Down:
		step(1)
	}
	over := -1
	for i := range es {
		x, y, w, h := f.box(i, n)
		if k.MX >= x && k.MX < x+w && k.MY >= y && k.MY < y+h {
			over = i
		}
	}
	if over >= 0 && k.Moved {
		f.sel = over
	}
	f.moved = f.sel != was
	// A moment before a screen takes a choice, so a key held in the dark
	// doesn't make it. Going back always works.
	wait := f.screen == scCleared || f.screen == scCaught || f.screen == scGifts || f.screen == scEnd
	ready := !wait || f.ticks > 45
	if k.Back {
		f.clicked = true
		f.goBack()
		return
	}
	if !ready {
		return
	}
	choose := -1
	if k.Confirm {
		choose = f.sel
	}
	if k.Click && over >= 0 {
		choose = over
	}
	if cards && k.Number >= 1 && k.Number <= n {
		choose = k.Number - 1
	}
	if choose >= 0 {
		f.sel = choose
		e := es[choose]
		f.clicked = true
		switch {
		case e.do != nil:
			e.do()
		case e.change != nil:
			d := 1
			if k.Click {
				x, _, w, _ := f.box(choose, n)
				if k.MX < x+w*0.72 && e.label == "Volume" {
					d = -1
				}
			}
			e.change(d)
			f.save()
		}
		return
	}
	if !grid && !cards && (k.Left || k.Right) && es[f.sel].change != nil {
		d := 1
		if k.Left {
			d = -1
		}
		es[f.sel].change(d)
		f.clicked = true
		f.save()
	}
}

// captureKey waits for the key to give an action.
func (f *flow) captureKey(k Keys) {
	a, s := action(f.capture/2), f.capture%2
	for _, name := range k.Pressed {
		if name == "Escape" {
			f.capture = -1
			return
		}
		if name == "Backspace" || name == "Delete" {
			f.binds.clear(a, s)
			f.capture = -1
			f.save()
			return
		}
		if validBind(name) {
			f.binds.set(a, s, name)
			f.capture = -1
			f.clicked = true
			f.save()
			return
		}
	}
}

// u is a unit of size: one at 1440 × 900.
func (f *flow) u() float64 { return math.Max(0.5, math.Min(f.w/1440, f.h/900)) }

// box is where menu line i of n is on the screen.
func (f *flow) box(i, n int) (x, y, w, h float64) {
	u := f.u()
	switch f.screen {
	case scControls:
		h = 40 * u
		top := f.h/2 - 250*u
		x = f.w/2 - 330*u
		if i >= n-2 {
			return x, top + (float64(i-(n-2))+float64(numActions)+0.6)*h, 600 * u, h
		}
		return f.w/2 + (float64(i%2)*170-10)*u, top + float64(i/2)*h, 160 * u, h
	case scGifts:
		w, h = 320*u, 300*u
		gap := 28 * u
		x = f.w/2 - (3*w+2*gap)/2 + float64(i)*(w+gap)
		return x, f.h/2 - 110*u, w, h
	case scCleared, scCaught:
		return f.w/2 - 190*u, f.h - (130-float64(i)*52)*u, 380 * u, 50 * u
	case scEnd:
		return f.w * 0.07, f.h - (150-float64(i)*52)*u, 380 * u, 50 * u
	case scPause, scSettings:
		return f.w/2 - 220*u, f.h/2 + (float64(i)-float64(n)/2)*56*u + 30*u, 440 * u, 54 * u
	}
	// Down the left, ending a little above the bottom.
	row := 50 * u
	if n > 8 {
		row = 44 * u
	}
	return f.w * 0.07, f.h - 100*u - float64(n-i)*row, 400 * u, row
}
