//go:build esp32p4

// Package p4lcd43 runs tinywidget apps on the Waveshare
// ESP32-P4-WIFI6-Touch-LCD-4.3: an ESP32-P4 with a 480x800 touchscreen.
//
// The settings are from Waveshare's own program and schematic, and the driver
// is the one that runs on the Guition JC4880P443C, which has the same kind of
// display. Flash the board through its "USB TO UART" port.
//
// Build with targets/waveshare-p4lcd43.json, from the folder that holds
// targets.
package p4lcd43

import (
	"machine"

	"github.com/tinywidget/tinywidget/backend/internal/dsi"
	"github.com/tinywidget/tinywidget/backend/internal/p4"
	"github.com/tinywidget/tinywidget/backend/internal/st7701"
)

// Board is the display and the pointer of an app.
type Board = p4.Board

// Open starts the PSRAM, the display and touch. It takes over the whole PSRAM
// for the framebuffers and layers.
func Open() (*Board, error) {
	return p4.Open(p4.Config{
		DSI:       dsi.WaveshareP4LCD43,
		Init:      st7701.WaveshareInit,
		Reset:     machine.GPIO27,
		Backlight: machine.GPIO26,
		// The pin pushes up the feedback voltage of the backlight's
		// converter, so high makes it dark.
		BacklightLow: true,
		TouchSDA:     machine.GPIO7,
		TouchSCL:     machine.GPIO8,
	})
}
