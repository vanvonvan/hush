// Command e2e tests the finished program from the outside. It starts the real
// game without a window, plays it with keys, listens to the sound it makes,
// looks at what it draws, quits, and checks what was saved. The display must
// be awake.
//
//	go run ./tools/e2e
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/exp/vmhost"

	"github.com/vanvonvan/hush/internal/store"
)

const width, height = 1280, 800

type host struct {
	game   *vmhost.GuestSession
	stream *vmhost.GuestAudioStream
	screen *ebiten.Image
	shots  int
	err    error
}

func (h *host) wait(ticks int) { h.game.AdvanceTicks(ticks) }

func (h *host) key(k ebiten.Key) {
	h.game.PressKey(k)
	h.wait(2)
	h.game.ReleaseKey(k)
	h.wait(2)
}

// brightness draws a frame and measures how bright it is, 0 to 1.
func (h *host) brightness() (float64, error) {
	h.game.AdvanceFrame()
	if !h.game.WaitFrame() {
		return 0, fmt.Errorf("the game stopped: %w", h.game.Err())
	}
	if !h.game.CompositeFrame() {
		return 0, errors.New("the game drew nothing")
	}
	b := h.screen.Bounds()
	px := make([]byte, b.Dx()*b.Dy()*4)
	h.screen.ReadPixels(px)
	if dir := os.Getenv("E2E_FRAMES"); dir != "" {
		h.shots++
		img := &image.RGBA{Pix: px, Stride: b.Dx() * 4, Rect: b}
		if f, err := os.Create(filepath.Join(dir, fmt.Sprintf("e2e-%d.png", h.shots))); err == nil {
			png.Encode(f, img)
			f.Close()
		}
	}
	var sum float64
	for i := 0; i < len(px); i += 4 {
		sum += float64(px[i]) + float64(px[i+1]) + float64(px[i+2])
	}
	return sum / float64(len(px)/4) / 765, nil
}

// loudness plays on for a second of game time and measures its sound.
func (h *host) loudness() float64 {
	if h.stream == nil {
		return 0
	}
	buf := make([]byte, int(h.game.AudioSampleRate())/60*8)
	var sum float64
	var n int
	for range 60 {
		h.wait(1)
		got, err := h.stream.Read(buf)
		for i := 0; i+4 <= got; i += 4 {
			v := float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[i:])))
			sum += v * v
			n++
		}
		if err != nil {
			break
		}
	}
	if n == 0 {
		return 0
	}
	return math.Sqrt(sum / float64(n))
}

// settle lets sound already on its way to the speakers pass.
func (h *host) settle() { h.loudness() }

func (h *host) play() error {
	scale := ebiten.Monitor().DeviceScaleFactor()
	h.screen = ebiten.NewImage(int(width*scale), int(height*scale))
	if err := h.game.SetOutsideScreen(h.screen); err != nil {
		return err
	}
	h.wait(120)
	lit, err := h.brightness()
	if err != nil {
		return err
	}
	if lit < 0.01 {
		return fmt.Errorf("the title should show a cave behind it; brightness %.3f", lit)
	}
	for i := 0; h.stream == nil && i < 300; i++ {
		h.wait(1)
	}
	if h.stream == nil {
		return errors.New("the game made no sound stream")
	}
	h.settle()
	if title := h.loudness(); title < 0.001 {
		return fmt.Errorf("the cave's hum should be heard on the title; loudness %.4f", title)
	}
	h.key(ebiten.KeyEnter) // New run: the depth and what lives there
	h.wait(30)
	h.key(ebiten.KeyEnter) // Go down: the first dive opens with how to play
	h.wait(30)
	h.key(ebiten.KeyEnter) // and Enter goes on
	h.wait(30)
	dark, err := h.brightness()
	if err != nil {
		return err
	}
	// Walk about, then sing a low note: the cave lights up and is heard.
	h.game.PressKey(ebiten.KeyD)
	h.wait(40)
	h.game.ReleaseKey(ebiten.KeyD)
	h.game.PressKey(ebiten.KeyS)
	h.wait(30)
	h.game.ReleaseKey(ebiten.KeyS)
	h.settle()
	quiet := h.loudness()
	h.game.PressKey(ebiten.KeyJ)
	h.wait(70)
	h.game.ReleaseKey(ebiten.KeyJ)
	h.wait(20)
	sung, err := h.brightness()
	if err != nil {
		return err
	}
	if sung < dark*1.3 || sung < 0.01 {
		return fmt.Errorf("a low note should light the cave; brightness %.4f, before %.4f", sung, dark)
	}
	echo := h.loudness()
	if echo < quiet*1.5 || echo < 0.005 {
		return fmt.Errorf("a low note and its echo should be heard; loudness %.4f, before %.4f", echo, quiet)
	}
	// Throw a stone where the mouse points.
	h.game.MoveCursor(width*0.7, height*0.4)
	h.wait(2)
	h.game.PressMouseButton(ebiten.MouseButtonLeft)
	h.wait(2)
	h.game.ReleaseMouseButton(ebiten.MouseButtonLeft)
	h.wait(60)
	// The map, held.
	h.game.PressKey(ebiten.KeyTab)
	h.wait(30)
	if _, err := h.brightness(); err != nil {
		return err
	}
	h.game.ReleaseKey(ebiten.KeyTab)
	h.wait(20)
	// Pause: the cave goes quiet and far away.
	h.settle()
	playing := h.loudness()
	h.key(ebiten.KeyEscape)
	h.settle()
	h.settle()
	if paused := h.loudness(); paused > playing*0.8+0.001 {
		return fmt.Errorf("paused, the game should be quieter; loudness %.4f (playing %.4f)", paused, playing)
	}
	// Mute, which is saved.
	h.key(ebiten.KeyM)
	h.settle()
	if muted := h.loudness(); muted > 0.001 {
		return fmt.Errorf("muted, the game should be silent; loudness %.4f", muted)
	}
	if _, err := h.brightness(); err != nil {
		return err
	}
	// Quit the way people do on a Mac: the run is kept.
	h.game.PressKey(ebiten.KeyMeta)
	h.key(ebiten.KeyQ)
	h.game.ReleaseKey(ebiten.KeyMeta)
	h.wait(10)
	return nil
}

func (h *host) Update() error {
	h.err = h.play()
	if err := h.game.Close(); h.err == nil {
		h.err = err
	}
	return ebiten.Termination
}
func (h *host) Draw(*ebiten.Image)         {}
func (h *host) Layout(w, l int) (int, int) { return w, l }

func run() error {
	dir, err := os.MkdirTemp("", "hush") // short, because socket paths must be
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		return err
	}
	defer ln.Close()
	endpoint, err := vmhost.EndpointURLFromAddr(ln.Addr())
	if err != nil {
		return err
	}
	bin := filepath.Join(dir, "hush")
	if out, err := exec.Command("go", "build", "-tags", "ebitenginevmguest", "-o", bin, ".").CombinedOutput(); err != nil {
		return fmt.Errorf("building the game: %w\n%s", err, out)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "EBITENGINE_VM_ENDPOINT="+endpoint, "HUSH_DATA="+dir)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	defer cmd.Process.Kill()

	if err := ln.(*net.UnixListener).SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	conn, err := ln.Accept()
	if err != nil {
		return fmt.Errorf("the game didn't start: %w", err)
	}
	h := &host{}
	h.game, err = vmhost.NewGuestSession(conn, &vmhost.NewGuestSessionOptions{
		IdleTimeout:   20 * time.Second,
		OnAudioStream: func(s *vmhost.GuestAudioStream) { h.stream = s },
	})
	if err != nil {
		return err
	}
	ebiten.SetWindowVisible(false)
	if err := ebiten.RunGame(h); err != nil {
		return err
	}
	if h.err != nil {
		return h.err
	}
	select {
	case err := <-ended:
		if err != nil {
			return fmt.Errorf("the game ended badly: %w", err)
		}
	case <-time.After(15 * time.Second):
		return errors.New("the game doesn't end")
	}
	s, err := store.Open(filepath.Join(dir, "hush.json"))
	if err != nil {
		return err
	}
	if !s.Muted || !s.SeenHelp || s.Run == nil || s.Run.Depth != 0 || s.Run.HP != 3 {
		return fmt.Errorf("what was saved is wrong: %+v", s.Data)
	}
	return nil
}

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal("FAIL: ", err)
	}
	fmt.Println("ok: title and hum, a run, help, walked, sang and saw and heard it, threw, map, paused, muted, quit, saved")
}
