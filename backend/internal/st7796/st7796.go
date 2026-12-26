// Package st7796 drives 320x480 displays with an ST7796 controller over SPI.
// The controller has memory of its own, so only what changed is sent.
package st7796

import (
	"errors"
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

// Config is how a panel is connected.
type Config struct {
	Bus    Bus
	DC, CS Pin
	MADCTL byte
}

// For MADCTL: which way the picture is turned, and the order of the colours.
const (
	Portrait        = 0x40
	PortraitFlipped = 0x80
	BGR             = 0x08
)

const (
	cmdSWRESET = 0x01
	cmdSLPOUT  = 0x11
	cmdNORON   = 0x13
	cmdINVOFF  = 0x20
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
	for _, s := range [...]struct {
		cmd  byte
		args []byte
		wait time.Duration
	}{
		{cmdSWRESET, nil, 150 * time.Millisecond},
		{cmdSLPOUT, nil, 120 * time.Millisecond},
		{cmdCOLMOD, []byte{0x55}, 0}, // RGB565
		{cmdMADCTL, []byte{cfg.MADCTL}, 0},
		{cmdINVOFF, nil, 0},
		{cmdNORON, nil, 10 * time.Millisecond},
	} {
		cfg.CS.Set(false)
		err := d.send(s.cmd, s.args)
		cfg.CS.Set(true)
		if err != nil {
			return nil, err
		}
		sleep(s.wait)
	}
	return d, nil
}

// On makes the picture visible.
func (d *Device) On() error {
	d.cfg.CS.Set(false)
	defer d.cfg.CS.Set(true)
	return d.send(cmdDISPON, nil)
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

// Draw puts pix at r. The rows of r follow each other without a gap.
func (d *Device) Draw(pix []uint16, r paint.Rect) error {
	if r.Empty() {
		return nil
	}
	if len(pix) != r.Area() {
		return errors.New("st7796: the pixels don't fit the rectangle")
	}
	d.cfg.CS.Set(false)
	defer d.cfg.CS.Set(true)
	if err := d.span(cmdCASET, r.X0, r.X1); err != nil {
		return err
	}
	if err := d.span(cmdRASET, r.Y0, r.Y1); err != nil {
		return err
	}
	if err := d.send(cmdRAMWR, nil); err != nil {
		return err
	}
	return d.cfg.Bus.WritePixels(pix)
}
