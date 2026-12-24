package tft76x284

import (
	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/fonts"
)

// Sizes are for the screen's 130 pixels per inch, and smaller than a finger
// would need.
var Sizes = tw.Sizes{
	Scale: 0.5,
	Fonts: [...]*paint.Font{
		tw.BodyMedium: fonts.Regular14, tw.BodySmall: fonts.Regular14, tw.LabelLarge: fonts.Regular14,
		tw.TitleLarge: fonts.Medium17, tw.DisplayLarge: fonts.Regular48,
	},
	IconSize: 24, Grid: 2,
	AppBarHeight: 24, ButtonHeight: 28, ButtonPad: 12, TouchSlop: 4,
	DragSlop: 8, TileHeight: 25, TilePad: 10, FieldHeight: 36,
	ControlSize: 24, SwitchHeight: 20, KnobOn: 7, KnobOff: 5, Outline: 2,
	KeyRowHeight: 19, KeyGap: 1,
	ButtonRadius: 200, CardRadius: 8, FieldRadius: 3, DialogRadius: 8,
	FieldPad: 8, DialogPad: 6,
}
