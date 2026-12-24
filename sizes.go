package tinywidget

import (
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/fonts"
)

// Sizes are how big the widgets are, in pixels. A set of them suits screens
// with about the same number of pixels per inch; the board picks it.
type Sizes struct {
	Scale        float32 // for Px: an app's own sizes, compared to Regular
	Fonts        [textRoles]*paint.Font
	IconSize     int
	Grid         int // small gaps, margins and round corners are multiples of it
	AppBarHeight int
	ButtonHeight int
	ButtonPad    int // left and right of a button's label
	TouchSlop    int // how far outside a button a finger still counts
	DragSlop     int // how far a finger moves before it scrolls instead of taps
	TileHeight   int // of a ListTile and of a ListView's rows
	TilePad      int
	FieldHeight  int // of a TextField
	ControlSize  int // a Checkbox's place, a Switch's height, a progress circle
	SwitchHeight int // of the part that one sees
	KnobOn       int // the radius of a Switch's knob
	KnobOff      int
	Outline      int // how thick the line around a Checkbox or Switch is
	KeyRowHeight int // the keyboard has four rows
	KeyGap       int // on each side of a key
}

// Regular suits about 220 pixels per inch, such as 480x800 on 4.3 inches.
var Regular = Sizes{
	Scale: 1,
	Fonts: [textRoles]*paint.Font{
		BodyMedium: fonts.Regular23, BodySmall: fonts.Regular18, LabelLarge: fonts.Medium23,
		TitleLarge: fonts.Bold30, DisplayLarge: fonts.Regular64,
	},
	IconSize: 32, Grid: 4,
	AppBarHeight: 80, ButtonHeight: 64, ButtonPad: 32, TouchSlop: 24,
	DragSlop: 10, TileHeight: 72, TilePad: 20, FieldHeight: 76,
	ControlSize: 64, SwitchHeight: 42, KnobOn: 16, KnobOff: 11, Outline: 3,
	KeyRowHeight: 72, KeyGap: 3,
}

// Compact suits about 165 pixels per inch, such as 320x480 on 3.5 inches.
// Everything is as big as with Regular when measured with a ruler.
var Compact = Sizes{
	Scale: 0.75,
	Fonts: [textRoles]*paint.Font{
		BodyMedium: fonts.Regular17, BodySmall: fonts.Regular14, LabelLarge: fonts.Medium17,
		TitleLarge: fonts.Bold22, DisplayLarge: fonts.Regular48,
	},
	IconSize: 24, Grid: 3,
	AppBarHeight: 60, ButtonHeight: 48, ButtonPad: 24, TouchSlop: 18,
	DragSlop: 8, TileHeight: 54, TilePad: 15, FieldHeight: 57,
	ControlSize: 48, SwitchHeight: 32, KnobOn: 12, KnobOff: 8, Outline: 2,
	KeyRowHeight: 54, KeyGap: 2,
}

// Px converts a size that suits Regular, such as an app's own margin, to this
// set of sizes. A Builder has the theme to call it on.
func (s *Sizes) Px(n int) int { return int(float32(n)*s.Scale + 0.5) }

// Icon returns the version of an icon that suits these sizes.
func (s *Sizes) Icon(i *paint.Icon) *paint.Icon {
	if i.Small != nil && s.IconSize <= i.Small.Size {
		return i.Small
	}
	return i
}

// numbers are all whole numbers in s.
func (s *Sizes) numbers() [17]*int {
	return [...]*int{
		&s.IconSize, &s.Grid, &s.AppBarHeight, &s.ButtonHeight, &s.ButtonPad, &s.TouchSlop,
		&s.DragSlop, &s.TileHeight, &s.TilePad, &s.FieldHeight, &s.ControlSize, &s.SwitchHeight,
		&s.KnobOn, &s.KnobOff, &s.Outline, &s.KeyRowHeight, &s.KeyGap,
	}
}

// fill takes what s doesn't set from another set.
func (s *Sizes) fill(from *Sizes) {
	if s.Scale == 0 {
		s.Scale = from.Scale
	}
	for i, f := range from.Fonts {
		if s.Fonts[i] == nil {
			s.Fonts[i] = f
		}
	}
	theirs := from.numbers()
	for i, n := range s.numbers() {
		if *n == 0 {
			*n = *theirs[i]
		}
	}
}
