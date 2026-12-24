package tinywidget_test

import (
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

var (
	red   = paint.Hex(0xFF0000)
	green = paint.Hex(0x00FF00)
)

func primary(c paint.Color) tw.Theme { return tw.Theme{Colors: tw.ColorScheme{Primary: c}} }

func TestThemed(t *testing.T) {
	out, in, deep := &tw.FilledButton{Label: "a"}, &tw.FilledButton{Label: "b"}, &tw.FilledButton{Label: "c"}
	deeper := &tw.Themed{Data: tw.Theme{Sizes: tw.Sizes{ButtonHeight: 100}}, Child: deep}
	themed := &tw.Themed{Data: primary(red), Child: &tw.Column{MainAxisSize: tw.MainAxisMin, Children: []tw.Widget{in, deeper}}}
	r := start(t, 320, 480, &tw.Column{Children: []tw.Widget{out, themed}})
	check := func(when string, surface, a, b, c paint.Color) {
		t.Helper()
		r.settle()
		for i, w := range []*tw.FilledButton{out, in, deep} {
			col := w.Theme().Colors
			if want := []paint.Color{a, b, c}[i]; col.Primary != want || col.Surface != surface {
				t.Errorf("%s: button %d has %x on %x", when, i, col.Primary, col.Surface)
			}
		}
		r.samePicture()
	}
	light, dark := tw.Light.Colors, tw.Dark.Colors
	check("start", light.Surface, light.Primary, red, red)
	if in.Size().H != tw.Regular.ButtonHeight || deep.Size().H != 100 {
		t.Error("heights", in.Size(), deep.Size())
	}
	if p := in.Theme().Colors.PrimaryPressed; p == light.PrimaryPressed || p == red {
		t.Errorf("pressed is %x", p)
	}
	r.app.SetTheme(&tw.Dark)
	check("dark", dark.Surface, dark.Primary, red, red)
	themed.Data = primary(green)
	themed.MarkLayout()
	check("green", dark.Surface, dark.Primary, green, green)
	only := primary(red)
	r.app.SetTheme(&only)
	check("one colour for the app", light.Surface, red, green, green)
}

// TestThemedViews has scroll views and lists inside.
func TestThemedViews(t *testing.T) {
	data := tw.Theme{Colors: tw.ColorScheme{Surface: paint.Hex(0x102030), OnSurface: green}}
	list := &tw.ListView{ItemCount: 40, Separated: true, ItemBuilder: func(i int, old tw.Widget) tw.Widget {
		if old == nil {
			old = &tw.ListTile{}
		}
		old.(*tw.ListTile).Title = string(rune('A' + i))
		return old
	}}
	text := &tw.Text{Data: "in a view"}
	strip := &tw.Text{Data: "a long line that doesn't fit on the screen at all"}
	view := &tw.SingleChildScrollView{Child: &tw.Column{MainAxisSize: tw.MainAxisMin, Children: []tw.Widget{
		text, &tw.SingleChildScrollView{ScrollDirection: tw.Horizontal, Child: strip}, &tw.TextField{Label: "x", ObscureText: true}, &tw.SizedBox{Height: 600},
	}}}
	themed := &tw.Themed{Data: data, Child: &tw.Column{Children: []tw.Widget{&tw.Expanded{Child: list}, &tw.Expanded{Child: view}}}}
	r := start(t, 320, 600, &tw.Column{Children: []tw.Widget{&tw.Text{Data: "out"}, &tw.Expanded{Child: themed}}})
	pixel := func(y int) uint16 { return r.s.Pixels()[y*320+300] }
	check := func(when string, c paint.Color) {
		t.Helper()
		r.settle()
		r.samePicture()
		if pixel(120) != c.Pixel() || pixel(560) != c.Pixel() {
			t.Errorf("%s: background is %x and %x, want %x", when, pixel(120), pixel(560), c.Pixel())
		}
		for _, w := range []tw.Widget{text, strip, list.Item(2)} {
			if w.Base().Theme().Colors.Surface != c {
				t.Errorf("%s: %T has another theme", when, w)
			}
		}
	}
	check("start", paint.Hex(0x102030))
	view.ScrollTo(100)
	list.ScrollTo(200)
	r.settle()
	r.samePicture()
	view.ScrollTo(0)
	list.ScrollTo(0)
	r.app.SetTheme(&tw.Dark)
	check("dark around it", paint.Hex(0x102030))
	themed.Data.Colors.Surface = paint.Hex(0x500000)
	themed.MarkLayout()
	check("changed", paint.Hex(0x500000))
	themed.Data = tw.Theme{}
	themed.MarkLayout()
	check("nothing set", tw.Dark.Colors.Surface)
	r.app.SetTheme(&tw.Light)
	check("light", tw.Light.Colors.Surface)
	r.app.Push(&tw.Themed{Data: data, Child: &tw.Text{Data: "page"}})
	r.settle()
	r.app.SetTheme(&tw.Dark)
	r.app.Pop()
	check("after another page", tw.Dark.Colors.Surface)
}

// TestThemedKept changes the theme around a field that stays.
func TestThemedKept(t *testing.T) {
	color := tw.NewValue(paint.Color(0))
	field := &tw.TextField{Label: "Name"}
	inner := &tw.Themed{Data: tw.Theme{Colors: tw.ColorScheme{Error: green}}, Child: field}
	r := start(t, 320, 480, &tw.AnimatedValueListenableBuilder[paint.Color]{Value: color, Child: inner,
		Builder: func(_ *tw.Theme, c paint.Color, child tw.Widget) tw.Widget {
			if !c.Set() {
				return &tw.Align{Child: child}
			}
			return &tw.Themed{Data: primary(c), Child: &tw.Align{Child: child}}
		}})
	field.Focus()
	r.settleFor(time.Second)
	for _, c := range []paint.Color{red, green, 0} {
		color.Set(c)
		r.settleFor(time.Second)
		if got := field.Theme().Colors; got.Primary != c.Or(tw.Light.Colors.Primary) || got.Error != green {
			t.Errorf("%x: the field has %x", c, got.Primary)
		}
		if !field.Focused() {
			t.Error("lost the keyboard")
		}
	}
	field.App().Unfocus()
	r.settle()
	r.samePicture()
}
