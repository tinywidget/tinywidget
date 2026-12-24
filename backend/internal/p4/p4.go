//go:build esp32p4

// Package p4 is the common part of the ESP32-P4 boards that have a MIPI-DSI
// display with an ST7701 and touch with a GT911.
package p4

import (
	"errors"
	"machine"
	"time"
	"unsafe"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/internal/dsi"
	"github.com/tinywidget/tinywidget/backend/internal/gt911"
	"github.com/tinywidget/tinywidget/backend/internal/ppa"
	"github.com/tinywidget/tinywidget/backend/internal/st7701"
	"github.com/tinywidget/tinywidget/paint"
)

// Config is what differs between the boards.
type Config struct {
	DSI          dsi.Config
	Init         []st7701.Cmd // the panel's settings
	Reset        machine.Pin
	Backlight    machine.Pin
	BacklightLow bool // the pin is low for full light
	TouchSDA     machine.Pin
	TouchSCL     machine.Pin
	SlowCPU      bool // run at 180 MHz; see slowCPU
}

// Board is the display and the pointer of an app.
type Board struct {
	cfg         Config
	w, h        int
	video       *dsi.Video
	front, back []uint16
	free        []uint16 // PSRAM not handed out yet

	touch *gt911.Device
	x, y  int
	down  bool
	last  time.Time // of the last report from the touch chip
}

// Open starts the PSRAM, the display and touch. It takes over the whole PSRAM
// for the framebuffers and layers.
func Open(cfg Config) (*Board, error) {
	if cfg.SlowCPU { // before the display is on
		slowCPU()
	}
	w, h := int(cfg.DSI.Timing.HActive), int(cfg.DSI.Timing.VActive)
	if err := startPSRAM(2 * 2 * w * h); err != nil {
		return nil, err
	}
	ram := machine.PSRAM()
	all := unsafe.Slice((*uint16)(unsafe.Pointer(&ram[0])), len(ram)/2)
	pixels := all[:2*w*h]
	b := &Board{cfg: cfg, w: w, h: h, front: pixels[:w*h], back: pixels[w*h:], free: all[len(pixels):]}
	ppa.Configure()
	clear(pixels) // random after power-on
	writeBack(pixels)
	if err := b.startDisplay(); err != nil {
		return nil, err
	}
	err := machine.I2C0.Configure(machine.I2CConfig{SDA: cfg.TouchSDA, SCL: cfg.TouchSCL, Frequency: 400_000})
	if err != nil {
		return nil, err
	}
	b.touch, err = gt911.New(machine.I2C0)
	return b, err
}

//go:linkname runtimeStartPSRAM runtime.startPSRAM
func runtimeStartPSRAM()

// startPSRAM makes up for TinyGo 0.45.0 trying only once at boot: on the
// JC4880P443C the calibration often doesn't finish the first time.
func startPSRAM(need int) error {
	for range 50 {
		if len(machine.PSRAM()) >= need {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
		runtimeStartPSRAM()
	}
	return errors.New("p4: the PSRAM did not start")
}

func (b *Board) startDisplay() error {
	b.cfg.Backlight.Configure(machine.PinConfig{Mode: machine.PinOutput})
	b.cfg.Backlight.Set(b.cfg.BacklightLow) // off
	reset := b.cfg.Reset
	reset.Configure(machine.PinConfig{Mode: machine.PinOutput})
	if err := machine.LDOConfigure(machine.LDO3, 2500); err != nil {
		return err
	}
	bus, err := dsi.Open(b.cfg.DSI)
	if err != nil {
		return err
	}
	if b.video, err = bus.NewVideo(b.front); err != nil {
		return err
	}
	reset.Low()
	time.Sleep(10 * time.Millisecond)
	reset.High()
	time.Sleep(120 * time.Millisecond)
	if err := st7701.Init(bus, b.cfg.Init, 0x00, st7701.RGB565); err != nil {
		return err
	}
	b.video.Start()
	if err := st7701.DisplayOn(bus); err != nil {
		return err
	}
	dsi.WaitFrame()
	b.cfg.Backlight.Set(!b.cfg.BacklightLow)
	return nil
}

func (b *Board) Size() (w, h int) { return b.w, b.h }
func (b *Board) Sizes() *tw.Sizes { return &tw.Regular }
func (b *Board) Back() []uint16   { return b.back }

// Show moves what was drawn from the CPU's caches to the PSRAM, where the
// display reads it, and swaps the framebuffers at the start of a frame.
func (b *Board) Show(changed []paint.Rect) error {
	for _, r := range changed {
		writeBack(span(paint.Image{Pix: b.back, W: b.w, H: b.h}, r))
	}
	if err := b.video.Show(b.back); err != nil {
		return err
	}
	b.front, b.back = b.back, b.front
	return nil
}

// Hold calls f, which may turn interrupts off for up to half a second, such as
// to erase flash. Without Hold, that spoils the picture for a moment. Call it
// on the app's goroutine, and don't draw in f.
func (b *Board) Hold(f func()) { b.video.Hold(f) }

// Read returns where the finger is.
func (b *Board) Read() (x, y int, down bool, err error) {
	r, err := b.touch.Read()
	if err != nil {
		return b.x, b.y, b.down, err
	}
	if r.Fresh {
		b.last, b.down = time.Now(), r.Down
		if r.Down {
			b.x, b.y = r.X*b.w/b.touch.XMax, r.Y*b.h/b.touch.YMax
		}
	}
	// The chip reports all the time while touched, so silence means that the
	// release got lost.
	if b.down && time.Since(b.last) > 150*time.Millisecond {
		b.down = false
	}
	return b.x, b.y, b.down, nil
}

// NewLayer takes memory from the PSRAM. The app keeps layers for later use, so
// nothing is ever given back.
func (b *Board) NewLayer(w, h int) []uint16 {
	const line = 32 // pixels in a cache line, which no two layers may share
	n := (w*h + line - 1) &^ (line - 1)
	if n > len(b.free) {
		return nil
	}
	pix := b.free[:w*h]
	b.free = b.free[n:]
	return pix
}

// Flush moves what the CPU drew to the PSRAM, for the DMA to find.
func (b *Board) Flush(img paint.Image, r paint.Rect) { writeBack(span(img, r)) }

// Copy copies with the 2D-DMA, which goes past the CPU's caches. So whatever
// the CPU drew there before has to leave the caches first: it would overwrite
// the copy later, or hide it from the CPU.
func (b *Board) Copy(dst paint.Image, x, y int, src paint.Image, from paint.Rect) error {
	under := span(dst, paint.XYWH(x, y, from.W(), from.H()))
	writeBack(under)
	machine.CacheInvalidate(uintptr(unsafe.Pointer(&under[0])), uintptr(len(under)*2))
	return ppa.Copy(ppa.DMA, ppa.Image(dst), x, y, ppa.Image(src), from.X0, from.Y0, from.W(), from.H())
}

// span is the memory from the first to the last pixel of r.
func span(img paint.Image, r paint.Rect) []uint16 {
	return img.Pix[r.Y0*img.W+r.X0 : (r.Y1-1)*img.W+r.X1]
}

func writeBack(pix []uint16) {
	machine.CacheWriteBack(uintptr(unsafe.Pointer(&pix[0])), uintptr(len(pix)*2))
}

// Stats returns how many frames the display has shown, and how many times it
// ran out of pixels in the middle of one.
func (b *Board) Stats() (frames, underruns uint32) { return dsi.Stats() }
