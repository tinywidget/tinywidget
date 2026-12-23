package tinywidget

import (
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/fonts"
)

// ColorScheme names colours by their use, like Flutter's. "On" colours are
// for text on top of the colour they are named after.
type ColorScheme struct {
	Primary, OnPrimary          paint.Color
	Surface, OnSurface          paint.Color
	SurfaceContainer            paint.Color
	OnSurfaceVariant            paint.Color // less important text
	PrimaryPressed              paint.Color
	SurfacePressed              paint.Color
	DisabledSurface, OnDisabled paint.Color
	OutlineVariant              paint.Color // thin lines
	ScrollBar                   paint.Color
	SurfaceContainerHighest     paint.Color // text fields
	Error                       paint.Color
	Key, KeySpecial             paint.Color // the keyboard's keys
	Dialog                      paint.Color
	InverseSurface              paint.Color // snack bars
	OnInverseSurface            paint.Color
	Outline                     paint.Color // of an empty checkbox or a switch
}

// TextRole picks one of the theme's fonts.
type TextRole uint8

const (
	BodyMedium TextRole = iota
	BodySmall
	LabelLarge // on buttons
	TitleLarge
	DisplayLarge
	textRoles
)

// Theme is the look of an app. Sizes are in pixels.
type Theme struct {
	Colors       ColorScheme
	Fonts        [textRoles]*paint.Font
	AppBarHeight int
	ButtonHeight int
	ButtonPad    int // left and right of a button's label
	TouchSlop    int // how far outside a button a finger still counts
	DragSlop     int // how far a finger moves before it scrolls instead of taps
	TileHeight   int // of a ListTile and of a ListView's rows
	TilePad      int
	FieldHeight  int // of a TextField
}

// The sizes of both themes suit about 220 pixels per inch.
var defaultFonts = [textRoles]*paint.Font{
	BodyMedium:   fonts.Regular23,
	BodySmall:    fonts.Regular18,
	LabelLarge:   fonts.Medium23,
	TitleLarge:   fonts.Bold30,
	DisplayLarge: fonts.Regular64,
}

// Light and Dark use Material 3's default colours.
var Light = Theme{
	Colors: ColorScheme{
		Primary: paint.Hex(0x6750A4), OnPrimary: paint.Hex(0xFFFFFF),
		Surface: paint.Hex(0xFEF7FF), OnSurface: paint.Hex(0x1D1B20),
		SurfaceContainer: paint.Hex(0xF3EDF7), OnSurfaceVariant: paint.Hex(0x49454F),
		PrimaryPressed: paint.Hex(0x4F378B), SurfacePressed: paint.Hex(0xE8DEF8),
		DisabledSurface: paint.Hex(0xE3DEE6), OnDisabled: paint.Hex(0xA29DA6),
		OutlineVariant: paint.Hex(0xDDD6E0), ScrollBar: paint.Hex(0xA8A2AD),
		SurfaceContainerHighest: paint.Hex(0xE6E0E9), Error: paint.Hex(0xB3261E),
		Key: paint.Hex(0xFFFFFF), KeySpecial: paint.Hex(0xE0D8EA),
		Dialog: paint.Hex(0xECE6F0), InverseSurface: paint.Hex(0x322F35), OnInverseSurface: paint.Hex(0xF5EFF7),
		Outline: paint.Hex(0x79747E),
	},
	Fonts:        defaultFonts,
	AppBarHeight: 80, ButtonHeight: 64, ButtonPad: 32, TouchSlop: 24,
	DragSlop: 10, TileHeight: 72, TilePad: 20, FieldHeight: 76,
}

var Dark = Theme{
	Colors: ColorScheme{
		Primary: paint.Hex(0xD0BCFF), OnPrimary: paint.Hex(0x381E72),
		Surface: paint.Hex(0x141218), OnSurface: paint.Hex(0xE6E0E9),
		SurfaceContainer: paint.Hex(0x211F26), OnSurfaceVariant: paint.Hex(0xCAC4D0),
		PrimaryPressed: paint.Hex(0xB69DF8), SurfacePressed: paint.Hex(0x36313F),
		DisabledSurface: paint.Hex(0x2B2930), OnDisabled: paint.Hex(0x68646D),
		OutlineVariant: paint.Hex(0x36343B), ScrollBar: paint.Hex(0x7A7580),
		SurfaceContainerHighest: paint.Hex(0x36343B), Error: paint.Hex(0xF2B8B5),
		Key: paint.Hex(0x4A4652), KeySpecial: paint.Hex(0x35313C),
		Dialog: paint.Hex(0x2B2930), InverseSurface: paint.Hex(0xE6E0E9), OnInverseSurface: paint.Hex(0x322F35),
		Outline: paint.Hex(0x938F99),
	},
	Fonts:        defaultFonts,
	AppBarHeight: 80, ButtonHeight: 64, ButtonPad: 32, TouchSlop: 24,
	DragSlop: 10, TileHeight: 72, TilePad: 20, FieldHeight: 76,
}
