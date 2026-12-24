//go:build esp32p4

// Package jc4880 runs tinywidget apps on the Guition JC4880P443C: an ESP32-P4
// with a 480x800 touchscreen.
//
// Build with targets/jc4880p443.json, from the folder that holds targets.
// TinyGo 0.45.0's own target corrupts the heap on this board's chip revision
// (tinygo-org/tinygo issue 6893).
package jc4880

import (
	"machine"

	"github.com/tinywidget/tinywidget/backend/internal/dsi"
	"github.com/tinywidget/tinywidget/backend/internal/p4"
	"github.com/tinywidget/tinywidget/backend/internal/st7701"
)

// Board is the display and the pointer of an app.
type Board = p4.Board

// Open starts the PSRAM, the display and touch. It takes over the whole PSRAM
// for the framebuffers and layers. For now it also sets the processor to
// 180 MHz, because at 360 this board can corrupt its memory.
func Open() (*Board, error) {
	return p4.Open(p4.Config{
		DSI:       dsi.JC4880P443,
		Init:      st7701.GuitionInit,
		Reset:     machine.GPIO5,
		Backlight: machine.GPIO23,
		TouchSDA:  machine.GPIO7,
		TouchSCL:  machine.GPIO8,
		SlowCPU:   true,
	})
}
