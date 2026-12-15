// Hush is a game about singing in the dark: sound is the only light, and
// something is always listening.
package main

import (
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/hush/internal/sound"
	"github.com/vanvonvan/hush/internal/speaker"
	"github.com/vanvonvan/hush/internal/store"
	"github.com/vanvonvan/hush/internal/ui"
)

// Version is set by the build.
var Version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Println("Hush", Version)
		return
	}
	var st *store.Store
	var startErr error
	if path, err := store.Path(); err != nil {
		st = store.Fresh("")
		startErr = fmt.Errorf("Hush can't find a place to save your records, so nothing will be saved this time.")
	} else {
		st, startErr = store.Open(path)
	}
	eng := sound.New(1)
	var p ui.Player = eng
	if err := speaker.Start(eng, sound.Rate, "Hush"); err != nil {
		p = nil // no sound device: play silently
	}
	if err := ebiten.RunGame(ui.NewApp(st, p, startErr)); err != nil {
		fmt.Fprintln(os.Stderr, "Hush stopped:", err)
		os.Exit(1)
	}
}
