// Package st7701 sets up the Sitronix ST7701 panel controller over a DSI
// command link. It ports the IDF esp_lcd_st7701 driver's MIPI path, with the
// init table Guition ships for the JC4880P443C (4.3", 480x800).
//
// It only needs something that can send and read DCS commands, so it works
// with p4/dsi on the board and with a fake bus in tests.
package st7701

import (
	"errors"
	"time"
)

// Bus is the part of a DSI link this package uses.
type Bus interface {
	WriteDCS(cmd byte, params []byte) error
	ReadDCS(cmd byte, buf []byte) error
}

// Cmd is one entry of an init table: a command, its parameters, and how
// long to wait after it.
type Cmd struct {
	Cmd     byte
	Data    []byte
	DelayMS uint16
}

// Standard DCS commands, plus the ST7701's page-select command.
const (
	cmdReadID   = 0x04 // read display ID, 3 bytes
	cmdSleepOut = 0x11
	cmdDispOn   = 0x29
	cmdMADCTL   = 0x36 // memory access control: scan direction, RGB/BGR
	cmdCOLMOD   = 0x3A // interface pixel format
	cmdPageSel  = 0xFF // "command 2" bank select; last byte picks the page
)

// COLMOD values for 16, 18 and 24 bits per pixel.
const (
	RGB565 = 0x55
	RGB666 = 0x66
	RGB888 = 0x77
)

// page builds the bank-select parameters: 77 01 00 00 then the page.
// Pages 0x10-0x13 are "command 2" banks; 0x00 goes back to normal commands.
func page(p byte) []byte { return []byte{0x77, 0x01, 0x00, 0x00, p} }

// GuitionInit is the vendor_specific_init_default table from Guition's
// edited esp_lcd_st7701_mipi.c. Most of it is panel tuning (voltages, gamma,
// gate timing) that only the panel maker can explain; it is copied as is.
var GuitionInit = []Cmd{
	{cmdPageSel, page(0x13), 0},
	{0xEF, []byte{0x08}, 0},
	{cmdPageSel, page(0x10), 0},
	{0xC0, []byte{0x63, 0x00}, 0},
	{0xC1, []byte{0x0D, 0x02}, 0},
	{0xC2, []byte{0x10, 0x08}, 0},
	{0xCC, []byte{0x10}, 0},
	{0xB0, []byte{0x80, 0x09, 0x53, 0x0C, 0xD0, 0x07, 0x0C, 0x09, 0x09, 0x28, 0x06, 0xD4, 0x13, 0x69, 0x2B, 0x71}, 0},
	{0xB1, []byte{0x80, 0x94, 0x5A, 0x10, 0xD3, 0x06, 0x0A, 0x08, 0x08, 0x25, 0x03, 0xD3, 0x12, 0x66, 0x6A, 0x0D}, 0},
	{cmdPageSel, page(0x11), 0},
	{0xB0, []byte{0x5D}, 0},
	{0xB1, []byte{0x58}, 0},
	{0xB2, []byte{0x87}, 0},
	{0xB3, []byte{0x80}, 0},
	{0xB5, []byte{0x4E}, 0},
	{0xB7, []byte{0x85}, 0},
	{0xB8, []byte{0x21}, 0},
	{0xB9, []byte{0x10, 0x1F}, 0},
	{0xBB, []byte{0x03}, 0},
	{0xBC, []byte{0x00}, 0},
	{0xC1, []byte{0x78}, 0},
	{0xC2, []byte{0x78}, 0},
	{0xD0, []byte{0x88}, 0},
	{0xE0, []byte{0x00, 0x3A, 0x02}, 0},
	{0xE1, []byte{0x04, 0xA0, 0x00, 0xA0, 0x05, 0xA0, 0x00, 0xA0, 0x00, 0x40, 0x40}, 0},
	{0xE2, []byte{0x30, 0x00, 0x40, 0x40, 0x32, 0xA0, 0x00, 0xA0, 0x00, 0xA0, 0x00, 0xA0, 0x00}, 0},
	{0xE3, []byte{0x00, 0x00, 0x33, 0x33}, 0},
	{0xE4, []byte{0x44, 0x44}, 0},
	{0xE5, []byte{0x09, 0x2E, 0xA0, 0xA0, 0x0B, 0x30, 0xA0, 0xA0, 0x05, 0x2A, 0xA0, 0xA0, 0x07, 0x2C, 0xA0, 0xA0}, 0},
	{0xE6, []byte{0x00, 0x00, 0x33, 0x33}, 0},
	{0xE7, []byte{0x44, 0x44}, 0},
	{0xE8, []byte{0x08, 0x2D, 0xA0, 0xA0, 0x0A, 0x2F, 0xA0, 0xA0, 0x04, 0x29, 0xA0, 0xA0, 0x06, 0x2B, 0xA0, 0xA0}, 0},
	{0xEB, []byte{0x00, 0x00, 0x4E, 0x4E, 0x00, 0x00, 0x00}, 0},
	{0xEC, []byte{0x08, 0x01}, 0},
	{0xED, []byte{0xB0, 0x2B, 0x98, 0xA4, 0x56, 0x7F, 0xFF, 0xFF, 0xFF, 0xFF, 0xF7, 0x65, 0x4A, 0x89, 0xB2, 0x0B}, 0},
	{0xEF, []byte{0x08, 0x08, 0x08, 0x45, 0x3F, 0x54}, 0},
	{cmdPageSel, page(0x00), 0},
	// The vendor table sends these two with one zero parameter, so they go
	// out as one-parameter short writes. Kept identical to the IDF run.
	{cmdSleepOut, []byte{0x00}, 120},
	{cmdDispOn, []byte{0x00}, 20},
}

// sleep is a variable so tests can skip the real delays.
var sleep = time.Sleep

var ErrID = errors.New("st7701: panel ID read failed")

// ReadID returns the panel's 3-byte display ID. A reply at all proves both
// directions of the DSI link work; IDF logs it as "LCD ID".
func ReadID(bus Bus) (id [3]byte, err error) {
	if err := bus.ReadDCS(cmdReadID, id[:]); err != nil {
		return id, err
	}
	return id, nil
}

// Init runs panel_st7701_init: back to page 0, set scan direction and pixel
// format, then the vendor table. madctl 0 means RGB order, normal scan.
// Call it after a hardware reset; the display is on when it returns.
func Init(bus Bus, table []Cmd, madctl, colmod byte) error {
	steps := [...]Cmd{
		{cmdPageSel, page(0x00), 0},
		{cmdMADCTL, []byte{madctl}, 0},
		{cmdCOLMOD, []byte{colmod}, 0},
	}
	for _, c := range steps {
		if err := bus.WriteDCS(c.Cmd, c.Data); err != nil {
			return err
		}
	}
	for _, c := range table {
		if err := bus.WriteDCS(c.Cmd, c.Data); err != nil {
			return err
		}
		if c.DelayMS > 0 {
			sleep(time.Duration(c.DelayMS) * time.Millisecond)
		}
	}
	return nil
}

// DisplayOn is panel_st7701_disp_on_off(true): DCS 0x29 with no parameter.
func DisplayOn(bus Bus) error { return bus.WriteDCS(cmdDispOn, nil) }
