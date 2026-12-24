// Package st7789 drives displays with an ST7789 controller over SPI. The
// controller has memory of its own, so only what changed is sent.
package st7789

import (
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

// Bus is an SPI bus to the display.
type Bus interface {
	Write(data []byte) error
	WritePixels(pix []uint16) error // high byte first
}

// Pin is an output; machine.Pin fits.
type Pin interface {
	Set(high bool)
}

// Config is how a panel is connected, and which part of the controller's
// 240x320 pixels it shows.
type Config struct {
	Bus           Bus
	DC, CS, Reset Pin
	W, H          int // as the picture is drawn, so after turning it
	X, Y          int // where the picture starts in the controller's memory
	MADCTL        byte
	Inverted      bool // most IPS panels need this
}

// For MADCTL: which way the picture is turned, and the order of the colours.
const (
	Portrait         = 0x00
	Landscape        = 0x60
	PortraitFlipped  = 0xC0
	LandscapeFlipped = 0xA0
	BGR              = 0x08
)

const (
	cmdSWRESET = 0x01
	cmdSLPOUT  = 0x11
	cmdNORON   = 0x13
	cmdINVOFF  = 0x20
	cmdINVON   = 0x21
	cmdDISPON  = 0x29
	cmdCASET   = 0x2A
	cmdRASET   = 0x2B
	cmdRAMWR   = 0x2C
	cmdMADCTL  = 0x36
	cmdCOLMOD  = 0x3A
)

// Device is one display.
type Device struct {
	cfg  Config
	cmd  [1]byte
	args [4]byte
}

// sleep is a variable so that tests can skip the real delays.
var sleep = time.Sleep

// New resets the display and sets it up. It stays dark until On.
func New(cfg Config) (*Device, error) {
	d := &Device{cfg: cfg}
	cfg.CS.Set(true)
	cfg.Reset.Set(true)
	sleep(10 * time.Millisecond)
	cfg.Reset.Set(false)
	sleep(10 * time.Millisecond)
	cfg.Reset.Set(true)
	sleep(120 * time.Millisecond)
	invert := byte(cmdINVOFF)
	if cfg.Inverted {
		invert = cmdINVON
	}
	for _, s := range [...]struct {
		cmd  byte
		args []byte
		wait time.Duration
	}{
		{cmdSWRESET, nil, 150 * time.Millisecond},
		{cmdSLPOUT, nil, 120 * time.Millisecond},
		{cmdCOLMOD, []byte{0x55}, 0}, // RGB565
		{cmdMADCTL, []byte{cfg.MADCTL}, 0},
		{invert, nil, 0},
		{cmdNORON, nil, 10 * time.Millisecond},
	} {
		if err := d.command(s.cmd, s.args); err != nil {
			return nil, err
		}
		sleep(s.wait)
	}
	return d, nil
}

// On makes the picture visible.
func (d *Device) On() error { return d.command(cmdDISPON, nil) }

func (d *Device) command(cmd byte, args []byte) error {
	d.cfg.CS.Set(false)
	defer d.cfg.CS.Set(true)
	return d.send(cmd, args)
}

// send needs the display to be selected.
func (d *Device) send(cmd byte, args []byte) error {
	d.cmd[0] = cmd
	d.cfg.DC.Set(false)
	err := d.cfg.Bus.Write(d.cmd[:])
	d.cfg.DC.Set(true)
	if err != nil || len(args) == 0 {
		return err
	}
	return d.cfg.Bus.Write(args)
}

func (d *Device) span(cmd byte, from, to int) error {
	d.args = [4]byte{byte(from >> 8), byte(from), byte((to - 1) >> 8), byte(to - 1)}
	return d.send(cmd, d.args[:])
}

// Draw sends the pixels in r. pix is the whole picture, row after row.
func (d *Device) Draw(pix []uint16, r paint.Rect) error {
	r = r.Intersect(paint.Rect{X1: d.cfg.W, Y1: d.cfg.H})
	if r.Empty() {
		return nil
	}
	d.cfg.CS.Set(false)
	defer d.cfg.CS.Set(true)
	if err := d.span(cmdCASET, d.cfg.X+r.X0, d.cfg.X+r.X1); err != nil {
		return err
	}
	if err := d.span(cmdRASET, d.cfg.Y+r.Y0, d.cfg.Y+r.Y1); err != nil {
		return err
	}
	if err := d.send(cmdRAMWR, nil); err != nil {
		return err
	}
	w := d.cfg.W
	if r.X0 == 0 && r.X1 == w { // whole rows, in one go
		return d.cfg.Bus.WritePixels(pix[r.Y0*w : r.Y1*w])
	}
	for y := r.Y0; y < r.Y1; y++ {
		if err := d.cfg.Bus.WritePixels(pix[y*w+r.X0 : y*w+r.X1]); err != nil {
			return err
		}
	}
	return nil
}
