// Package fonts holds the Go font family at the sizes the default theme uses.
// A program only contains the sizes it refers to.
package fonts

import "github.com/tinywidget/tinywidget/paint"

//go:generate sh -c "cd ../../tools/genfont && go run . -o ../../paint/fonts"

var (
	Regular18 = paint.NewFont(regular18)
	Regular23 = paint.NewFont(regular23)
	Medium23  = paint.NewFont(medium23)
	Bold30    = paint.NewFont(bold30)
	Regular64 = paint.NewFont(regular64)
)
