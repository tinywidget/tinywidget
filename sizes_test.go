package tinywidget_test

import (
	"testing"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/fonts"
	"github.com/tinywidget/tinywidget/paint/icons"
	"github.com/tinywidget/tinywidget/widgettest"
)

// looks are themes for tests that change it at random. The last one has sizes
// of its own, so everything moves.
var looks = []*tw.Theme{&tw.Light, &tw.Dark, {Colors: tw.Dark.Colors, Sizes: tw.Compact}}

func TestSizes(t *testing.T) {
	button := &tw.FilledButton{Label: "Go"}
	icon := &tw.Icon{Icon: icons.Lock}
	padding := 0
	s := widgettest.NewScreen(320, 480)
	s.Density = &tw.Compact
	app := s.Start(&tw.Scaffold{Body: &tw.Column{Children: []tw.Widget{button, icon,
		&tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
			padding = t.Px(24)
			return &tw.SizedBox{Height: padding}
		}},
	}}})
	if h := app.OnScreen(button).H(); h != 48 || padding != 18 || app.OnScreen(icon).H() != 24 {
		t.Errorf("button %d high, padding %d, icon %d", h, padding, app.OnScreen(icon).H())
	}
	// Other colours don't change the sizes, and a theme's own size wins.
	app.SetTheme(&tw.Dark)
	if app.Theme().Sizes != tw.Compact {
		t.Error("Dark changed the sizes")
	}
	own := tw.Light
	own.ButtonHeight = 70
	app.SetTheme(&own)
	app.Step()
	if th := app.Theme(); th.ButtonHeight != 70 || th.TileHeight != 54 || app.OnScreen(button).H() != 70 {
		t.Errorf("button %d, tile %d", th.ButtonHeight, th.TileHeight)
	}
	if own.TileHeight != 0 || tw.Light.Scale != 0 {
		t.Error("the app changed the caller's theme")
	}
}

// Both sets must have everything, and Compact be close to 3/4 of Regular.
func TestSizesAreComplete(t *testing.T) {
	big, small := tw.Regular.Numbers(), tw.Compact.Numbers()
	for i := range big {
		if b, s := float64(*big[i]), float64(*small[i]); b == 0 || s < b*0.75-1 || s > b*0.75+1 {
			t.Errorf("number %d: %v and %v", i, b, s)
		}
	}
	for i := range tw.Regular.Fonts {
		b, s := float64(tw.Regular.Fonts[i].Width("Width of this")), float64(tw.Compact.Fonts[i].Width("Width of this"))
		if s < b*0.7 || s > b*0.82 {
			t.Errorf("font %d: a text is %v and %v wide", i, b, s)
		}
	}
}

func TestDialogButtonsStack(t *testing.T) {
	for _, c := range []struct {
		screen int
		beside bool
	}{{480, true}, {260, false}} {
		s := widgettest.NewScreen(c.screen, 480)
		s.Density = &tw.Compact
		app := s.Start(&tw.Scaffold{})
		a, b := &tw.TextButton{Label: "Cancel"}, &tw.TextButton{Label: "Start again"}
		d := &tw.AlertDialog{Title: "Again?", Actions: []tw.Widget{a, b}}
		app.ShowDialog(d)
		app.Step()
		ra, rb, rd := app.OnScreen(a), app.OnScreen(b), app.OnScreen(d)
		if beside := ra.Y0 == rb.Y0 && ra.X1 == rb.X0; beside != c.beside {
			t.Errorf("screen %d: buttons at %v and %v", c.screen, ra, rb)
		}
		for _, r := range []paint.Rect{ra, rb} {
			if r.Intersect(rd) != r || r.H() != 48 {
				t.Errorf("screen %d: button %v in dialog %v", c.screen, r, rd)
			}
		}
		if !c.beside && (ra.Y1 != rb.Y0 || ra.X1 != rb.X1) {
			t.Errorf("not stacked on the right: %v, %v", ra, rb)
		}
	}
}

// TestShapes changes corners, padding and a font for a part of the page.
func TestShapes(t *testing.T) {
	button, card := &tw.FilledButton{Label: "Go", OnPressed: func() {}}, &tw.Card{Padding: tw.All(40), Color: red}
	field := &tw.TextField{Label: "Name"}
	text := &tw.Text{Data: "Text"}
	themed := &tw.Themed{Child: &tw.Column{Children: []tw.Widget{button, card, field, text}}}
	r := start(t, 320, 480, themed)
	corner := func(w tw.Widget) uint16 {
		at := r.app.OnScreen(w)
		return r.s.Pixels()[at.Y0*r.s.W+at.X0]
	}
	surface := tw.Light.Colors.Surface.Pixel()
	r.settle()
	if corner(button) != surface || corner(card) != surface || corner(field) != surface {
		t.Errorf("corners aren't round: %x %x %x", corner(button), corner(card), corner(field))
	}
	high := text.Size().H
	themed.Data.Sizes = tw.Sizes{ButtonRadius: -1, CardRadius: -1, FieldRadius: -1, FieldPad: 60,
		Fonts: [5]*paint.Font{tw.BodyMedium: fonts.Regular18}}
	themed.MarkLayout()
	r.settle()
	c := tw.Light.Colors
	if corner(button) != c.Primary.Pixel() || corner(card) != red.Pixel() || corner(field) != c.SurfaceContainerHighest.Pixel() {
		t.Errorf("corners aren't square: %x %x %x", corner(button), corner(card), corner(field))
	}
	if text.Size().H >= high {
		t.Error("the text is as big as before")
	}
	at, back := r.app.OnScreen(field), c.SurfaceContainerHighest.Pixel()
	for y := at.Y0 + 10; y < at.Y1-10; y++ {
		for x := at.X0; x < at.X0+60; x++ {
			if r.s.Pixels()[y*r.s.W+x] != back {
				t.Fatalf("something in the padding at %d, %d", x, y)
			}
		}
	}
	// A very round field still has a straight lower edge.
	themed.Data.Sizes = tw.Sizes{FieldRadius: 100}
	themed.MarkLayout()
	r.settle()
	r.samePicture()
	if at := r.app.OnScreen(field); r.s.Pixels()[(at.Y1-5)*r.s.W+at.X0] != back || corner(field) != surface {
		t.Error("the round field looks wrong")
	}
}
