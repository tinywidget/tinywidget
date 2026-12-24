//go:build esp32p4

// Package bench runs an app on the board: as it is, or, with -tags=demo, with
// a simulated finger and timing on USB serial.
package bench

import (
	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/internal/bench"
	"github.com/tinywidget/tinywidget/backend/jc4880"
)

// Main shows root and doesn't return.
func Main(name string, root tw.Widget) {
	bench.Main(name, root, func() (bench.Board, error) { return jc4880.Open() })
}
