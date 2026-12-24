//go:build esp32s3

// Package s3lcd35b runs tinywidget apps on the Waveshare
// ESP32-S3-Touch-LCD-3.5B: an ESP32-S3 with a 320x480 touchscreen.
//
// Build with targets/waveshare-s3lcd35b.json, from the folder that holds
// targets.
package s3lcd35b

import (
	"errors"
	"machine"
	"time"
	"unsafe"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/internal/axs15231b"
	"github.com/tinywidget/tinywidget/backend/internal/qspi"
	"github.com/tinywidget/tinywidget/paint"
)

const (
	width, height = 320, 480

	backlight = machine.GPIO6
	sda, scl  = machine.GPIO8, machine.GPIO7

	expander = 0x20 // TCA9554 on the I2C bus
	lcdReset = 1 << 1

	// frame is the shortest time between two pictures.
	frame = 16 * time.Millisecond
)

// Board is the display and the pointer of an app.
type Board struct {
	bus         *qspi.Bus
	front, back []uint16
	free        []uint16 // PSRAM not handed out yet
	touch       *axs15231b.Touch
	last        time.Time // when the last picture started
	shown       uint32
}

// Open starts the display and touch. It takes over the whole PSRAM for the
// framebuffers and layers.
func Open() (*Board, error) {
	ram := machine.PSRAM()
	if len(ram) < 2*2*width*height {
		return nil, errors.New("s3lcd35b: no PSRAM")
	}
	all := unsafe.Slice((*uint16)(unsafe.Pointer(&ram[0])), len(ram)/2)
	const n = width * height
	b := &Board{front: all[:n], back: all[n : 2*n], free: all[2*n:]}
	clear(all[:2*n]) // random after power-on

	backlight.Configure(machine.PinConfig{Mode: machine.PinOutput})
	backlight.Low()
	err := machine.I2C0.Configure(machine.I2CConfig{SDA: sda, SCL: scl, Frequency: 400_000})
	if err != nil {
		return nil, err
	}
	if err := resetDisplay(); err != nil {
		return nil, err
	}
	b.bus, err = qspi.Open(qspi.Config{
		CS: machine.GPIO12, SCK: machine.GPIO5,
		D0: machine.GPIO1, D1: machine.GPIO2, D2: machine.GPIO3, D3: machine.GPIO4,
		Frequency: 40_000_000,
	})
	if err != nil {
		return nil, err
	}
	if err := axs15231b.Init(b.bus, axs15231b.WaveshareInit, width); err != nil {
		return nil, err
	}
	if err := b.bus.Send(axs15231b.RAMWR, b.front); err != nil {
		return nil, err
	}
	if err := b.bus.Wait(); err != nil {
		return nil, err
	}
	backlight.High()
	b.touch = axs15231b.NewTouch(machine.I2C0, width, height)
	return b, nil
}

// resetDisplay pulses the reset of the display and touch, which is on the I/O
// expander.
func resetDisplay() error {
	const output, config = 1, 3 // registers; a 0 in config makes an output
	set := func(reg, bits, value byte) error {
		var was [1]byte
		if err := machine.I2C0.Tx(expander, []byte{reg}, was[:]); err != nil {
			return err
		}
		return machine.I2C0.Tx(expander, []byte{reg, was[0]&^bits | value}, nil)
	}
	for _, s := range [...]struct {
		reg, value byte
		wait       time.Duration
	}{
		{output, lcdReset, 0},
		{config, 0, 10 * time.Millisecond},
		{output, 0, 20 * time.Millisecond},
		{output, lcdReset, 200 * time.Millisecond},
	} {
		if err := set(s.reg, lcdReset, s.value); err != nil {
			return err
		}
		time.Sleep(s.wait)
	}
	return nil
}

func (b *Board) Size() (w, h int) { return width, height }

// Sizes are for the screen's 165 pixels per inch.
func (b *Board) Sizes() *tw.Sizes { return &tw.Compact }

func (b *Board) Back() []uint16 { return b.back }

// Show sends the picture from the top down to the last row that changed; the
// display can't start further down. It goes out while the app draws the next
// one.
func (b *Board) Show(changed []paint.Rect) error {
	end := 0
	for _, r := range changed {
		end = max(end, r.Y1)
	}
	if err := b.bus.Wait(); err != nil {
		return err
	}
	if wait := frame - time.Since(b.last); wait > 0 {
		time.Sleep(wait)
	}
	b.last = time.Now()
	b.shown++
	b.front, b.back = b.back, b.front
	return b.bus.Send(axs15231b.RAMWR, b.front[:end*width])
}

// Read returns where the finger is.
func (b *Board) Read() (x, y int, down bool, err error) { return b.touch.Read() }

// NewLayer takes memory from the PSRAM. The app keeps layers for later use, so
// nothing is ever given back.
func (b *Board) NewLayer(w, h int) []uint16 {
	const block = qspi.Block / 2 // pixels
	n := (w*h + block - 1) &^ (block - 1)
	if n > len(b.free) {
		return nil
	}
	pix := b.free[:w*h]
	b.free = b.free[n:]
	return pix
}

// Flush moves what the CPU drew to the PSRAM, for the DMA to find.
func (b *Board) Flush(img paint.Image, r paint.Rect) {
	qspi.WriteBack(img.Pix[r.Y0*img.W+r.X0 : (r.Y1-1)*img.W+r.X1])
}

// Copy copies whole rows by DMA, such as for a list that scrolls, and
// anything else with the CPU.
func (b *Board) Copy(dst paint.Image, x, y int, src paint.Image, from paint.Rect) error {
	w, h := from.W(), from.H()
	if x == 0 && from.X0 == 0 && w == dst.W && w == src.W {
		to, pix := dst.Pix[y*w:][:w*h], src.Pix[from.Y0*w:][:w*h]
		if qspi.Aligned(to) && qspi.Aligned(pix) {
			return qspi.CopyBlock(to, pix)
		}
	}
	for i := range h {
		qspi.CopyRow(dst.Pix[(y+i)*dst.W+x:][:w], src.Pix[(from.Y0+i)*src.W+from.X0:][:w])
	}
	return nil
}

// Stats returns how many pictures were sent.
func (b *Board) Stats() (frames, underruns uint32) { return b.shown, 0 }
