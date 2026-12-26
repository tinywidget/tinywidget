//go:build esp32

// Package s3248s035c runs tinywidget apps on the Sunton ESP32-3248S035C: an
// ESP32 without PSRAM, and a 320x480 touchscreen (ST7796 and GT911).
//
// There is no room for a whole picture, so the app paints it in bands; see
// tinywidget.BandDisplay. Build with targets/sunton-3248s035c.json, from the
// folder that holds targets.
package s3248s035c

import (
	"machine"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/internal/gt911"
	"github.com/tinywidget/tinywidget/backend/internal/st7796"
	"github.com/tinywidget/tinywidget/paint"
)

const (
	width, height = 320, 480

	sck, mosi, miso = machine.Pin(14), machine.Pin(13), machine.Pin(12)
	cs, dc          = machine.Pin(15), machine.Pin(2)
	backlight       = machine.Pin(27)

	sda, scl   = machine.Pin(33), machine.Pin(32)
	touchReset = machine.Pin(25)

	// bandRows is how many whole rows are painted at a time.
	bandRows = 24
)

// Board is the display and the pointer of an app.
type Board struct {
	panel *st7796.Device
	band  []uint16
	touch *gt911.Device // nil until it answers
	tried time.Time     // when it was last looked for
	x, y  int
	down  bool

	// Stats count since the start.
	Stats struct {
		Sent    int // pixels
		Sending time.Duration
	}
}

// Open starts the display and touch. Without an answer from the touch chip,
// such as when its cable is loose, the display works, and Read looks for the
// chip again every second.
func Open() (*Board, error) {
	for _, p := range [...]machine.Pin{cs, dc, backlight, touchReset} {
		p.Configure(machine.PinConfig{Mode: machine.PinOutput})
	}
	backlight.Low()
	b := &Board{band: make([]uint16, width*bandRows)}
	bus := bus{machine.SPI2}
	err := bus.spi.Configure(machine.SPIConfig{Frequency: 80_000_000, SCK: sck, SDO: mosi, SDI: miso})
	if err != nil {
		return nil, err
	}
	direct()
	b.panel, err = st7796.New(st7796.Config{
		Bus: bus, DC: dc, CS: cs, MADCTL: st7796.Portrait | st7796.BGR,
	})
	if err != nil {
		return nil, err
	}
	for y := 0; y < height; y += bandRows { // random after power-on
		if err := b.panel.Draw(b.band, paint.XYWH(0, y, width, bandRows)); err != nil {
			return nil, err
		}
	}
	if err := b.panel.On(); err != nil {
		return nil, err
	}
	backlight.High()

	if err := (touchBus{}).configure(); err != nil {
		return nil, err
	}
	if err := b.findTouch(); err != nil {
		println("s3248s035c: no touch yet:", err.Error())
	}
	return b, nil
}

// findTouch resets the touch chip and looks for it.
func (b *Board) findTouch() (err error) {
	touchReset.Low()
	time.Sleep(10 * time.Millisecond)
	touchReset.High()
	time.Sleep(60 * time.Millisecond)
	b.touch, err = gt911.New(touchBus{})
	b.tried = time.Now()
	return err
}

// HasTouch reports whether the touch chip has answered.
func (b *Board) HasTouch() bool { return b.touch != nil }

func (b *Board) Size() (w, h int) { return width, height }

// Sizes are for the screen's 165 pixels per inch.
func (b *Board) Sizes() *tw.Sizes { return &tw.Compact }

// Back and Show are for displays with a framebuffer. The app uses Band and
// ShowBand instead.
func (b *Board) Back() []uint16          { return nil }
func (b *Board) Show([]paint.Rect) error { return nil }

func (b *Board) Band() []uint16 { return b.band }

func (b *Board) ShowBand(pix []uint16, r paint.Rect) error {
	start := time.Now()
	err := b.panel.Draw(pix, r)
	b.Stats.Sent += len(pix)
	b.Stats.Sending += time.Since(start)
	return err
}

// Read returns where the finger is.
func (b *Board) Read() (x, y int, down bool, err error) {
	if b.touch == nil {
		if time.Since(b.tried) < time.Second {
			return 0, 0, false, nil
		}
		if err := b.findTouch(); err != nil {
			return 0, 0, false, err
		}
		println("s3248s035c: touch found")
	}
	rep, err := b.touch.Read()
	if err == nil && rep.Fresh {
		b.down = rep.Down
		if rep.Down {
			b.x, b.y = rep.X, rep.Y
		}
	}
	return b.x, b.y, b.down, err
}
