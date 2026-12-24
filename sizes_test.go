package tinywidget_test

import (
	"testing"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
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
