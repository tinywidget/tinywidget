//go:build esp32p4

// Package jc4880 runs tinywidget apps on the Guition JC4880P443C: an ESP32-P4
// with a 480x800 touchscreen.
//
// Build with targets/jc4880p443.json, from the folder that holds targets.
// TinyGo 0.45.0's own target corrupts the heap on this board's chip revision
// (tinygo-org/tinygo issue 6893).
package jc4880

import (
	"errors"
	"machine"
	"time"
	"unsafe"

	"github.com/tinywidget/tinywidget/backend/jc4880/internal/dsi"
	"github.com/tinywidget/tinywidget/backend/jc4880/internal/gt911"
	"github.com/tinywidget/tinywidget/backend/jc4880/internal/ppa"
	"github.com/tinywidget/tinywidget/backend/jc4880/internal/st7701"

	"github.com/tinywidget/tinywidget/paint"
)

const (
	width, height = 480, 800

	lcdReset     = machine.GPIO5
	lcdBacklight = machine.GPIO23
	touchSDA     = machine.GPIO7
	touchSCL     = machine.GPIO8
)

// Board is the display and the pointer of an app.
type Board struct {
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
func Open() (*Board, error) {
	if err := startPSRAM(); err != nil {
		return nil, err
	}
	ram := machine.PSRAM()
	all := unsafe.Slice((*uint16)(unsafe.Pointer(&ram[0])), len(ram)/2)
	pixels := all[:2*width*height]
	b := &Board{front: pixels[:width*height], back: pixels[width*height:], free: all[len(pixels):]}
	ppa.Configure()
	clear(pixels) // random after power-on
	writeBack(pixels)
	if err := b.startDisplay(); err != nil {
		return nil, err
	}
	err := machine.I2C0.Configure(machine.I2CConfig{SDA: touchSDA, SCL: touchSCL, Frequency: 400_000})
	if err != nil {
		return nil, err
	}
	b.touch, err = gt911.New(machine.I2C0)
	return b, err
}

//go:linkname runtimeStartPSRAM runtime.startPSRAM
func runtimeStartPSRAM()

// startPSRAM makes up for TinyGo 0.45.0 trying only once at boot: on this
// board the calibration often doesn't finish the first time.
func startPSRAM() error {
	for range 50 {
		if len(machine.PSRAM()) >= 2*2*width*height {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
		runtimeStartPSRAM()
	}
	return errors.New("jc4880: the PSRAM did not start")
}

func (b *Board) startDisplay() error {
	lcdBacklight.Configure(machine.PinConfig{Mode: machine.PinOutput})
	lcdBacklight.Low()
	lcdReset.Configure(machine.PinConfig{Mode: machine.PinOutput})
	if err := machine.LDOConfigure(machine.LDO3, 2500); err != nil {
		return err
	}
	bus, err := dsi.Open(dsi.JC4880P443)
	if err != nil {
		return err
	}
	if b.video, err = bus.NewVideo(b.front); err != nil {
		return err
	}
	lcdReset.Low()
	time.Sleep(10 * time.Millisecond)
	lcdReset.High()
	time.Sleep(120 * time.Millisecond)
	if err := st7701.Init(bus, st7701.GuitionInit, 0x00, st7701.RGB565); err != nil {
		return err
	}
	b.video.Start()
	if err := st7701.DisplayOn(bus); err != nil {
		return err
	}
	dsi.WaitFrame()
	lcdBacklight.High()
	return nil
}

func (b *Board) Size() (w, h int) { return width, height }
func (b *Board) Back() []uint16   { return b.back }

// Show moves what was drawn from the CPU's caches to the PSRAM, where the
// display reads it, and swaps the framebuffers at the start of a frame.
func (b *Board) Show(changed []paint.Rect) error {
	for _, r := range changed {
		writeBack(span(paint.Image{Pix: b.back, W: width, H: height}, r))
	}
	if err := b.video.Show(b.back); err != nil {
		return err
	}
	b.front, b.back = b.back, b.front
	return nil
}

// Read returns where the finger is.
func (b *Board) Read() (x, y int, down bool, err error) {
	r, err := b.touch.Read()
	if err != nil {
		return b.x, b.y, b.down, err
	}
	if r.Fresh {
		b.last, b.down = time.Now(), r.Down
		if r.Down {
			b.x, b.y = r.X*width/b.touch.XMax, r.Y*height/b.touch.YMax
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
