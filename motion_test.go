package tinywidget_test

import (
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/fonts"
	"github.com/tinywidget/tinywidget/widgettest"
)

func pixelAt(s *widgettest.Screen, x, y int) uint16 { return s.Pixels()[y*s.W+x] }

func swipeOn(s *widgettest.Screen, x0, y0, x1, y1 int) {
	for i := range 7 {
		s.X, s.Y, s.Down = x0+(x1-x0)*i/6, y0+(y1-y0)*i/6, true
		s.Wait(16 * time.Millisecond)
	}
	s.Down = false
	s.Wait(16 * time.Millisecond)
}

type mover struct {
	tw.Node
	anim  tw.Animation
	ticks int
}

func (m *mover) Layout(tw.Constraints) tw.Size { return tw.Size{W: 10, H: 10} }
func (m *mover) Tick(dt time.Duration) {
	m.ticks++
	if m.anim.Tick(dt) {
		m.MarkPaint()
	}
}

func TestTicker(t *testing.T) {
	m := &mover{}
	m.anim.Duration, m.anim.Curve = 100*time.Millisecond, tw.Linear
	seen := tw.NewValue(true)
	s := widgettest.NewScreen(100, 100)
	app := s.Start(&tw.Visibility{Visible: seen, Child: m})
	m.anim.After(50*time.Millisecond, 1)
	s.Wait(48 * time.Millisecond)
	if v := m.anim.Value(); v != 0 {
		t.Error("it didn't wait:", v)
	}
	s.Wait(48 * time.Millisecond)
	if v := m.anim.Value(); v < 0.3 || v > 0.7 {
		t.Error("half way it is at", v)
	}
	s.Wait(100 * time.Millisecond)
	if m.anim.Value() != 1 || m.anim.Moving() {
		t.Error("it ends at", m.anim.Value())
	}
	if n := testing.AllocsPerRun(20, func() { m.anim.To(1 - m.anim.Value()); app.Step() }); n != 0 {
		t.Error(n, "allocations in a frame")
	}
	seen.Set(false)
	n := m.ticks
	s.Wait(100 * time.Millisecond)
	if m.ticks != n {
		t.Error("it ticks after it has gone")
	}
}

func TestPageView(t *testing.T) {
	red, green, blue := paint.Hex(0xFF0000), paint.Hex(0x00FF00), paint.Hex(0x0000FF)
	taps := 0
	button := &tw.TextButton{Label: "x", OnPressed: func() { taps++ }}
	pages := &tw.PageView{InitialPage: 1, Children: []tw.Widget{
		&tw.Container{Color: red},
		&tw.Container{Color: green, Child: &tw.Center{Child: button}},
		&tw.Container{Color: blue},
	}}
	var told []int
	pages.OnPageChanged = func(p int) { told = append(told, p) }
	s := widgettest.NewScreen(200, 200)
	s.Start(pages)
	check := func(what string, col paint.Color) {
		t.Helper()
		if got := pixelAt(s, 5, 5); got != col.Pixel() {
			t.Errorf("%s: the page is %x, want %x", what, got, col.Pixel())
		}
	}
	check("first", green)
	s.Tap(button)
	swipeOn(s, 100, 100, 20, 100) // starts on the button
	s.Wait(time.Second)
	check("a swipe", blue)
	pages.ShowPage(0)
	s.Wait(time.Second)
	check("ShowPage", red)
	if taps != 1 || len(told) != 3 || told[0] != 2 || told[2] != 0 || pages.Page() != 0 {
		t.Error("taps:", taps, "pages:", told)
	}
}

// header notes how it is collapsed.
type header struct {
	tw.Container
	t      float32
	offset int
}

func (h *header) Collapse(t float32, offset int) { h.t, h.offset = t, offset }

func TestCollapsingScrollView(t *testing.T) {
	red, blue := paint.Hex(0xFF0000), paint.Hex(0x0000FF)
	h := &header{Container: tw.Container{Color: red}}
	v := &tw.CollapsingScrollView{
		Header: h, MaxHeight: 200, MinHeight: 60, HideScrollBar: true,
		Child: &tw.Container{Color: blue, Height: 1500},
	}
	s := widgettest.NewScreen(100, 400)
	s.Start(v)
	edge := func() int {
		for y := range s.H {
			if pixelAt(s, 50, y) == blue.Pixel() {
				return y
			}
		}
		return -1
	}
	if edge() != 200 || h.t != 0 {
		t.Error("at first the header is", edge(), "high, and collapsed by", h.t)
	}
	v.ScrollTo(70)
	s.Wait(time.Second)
	if edge() != 130 || h.t != 0.5 || h.offset != 70 {
		t.Error("half way:", edge(), h.t, h.offset)
	}
	v.ScrollTo(900)
	s.Wait(time.Second)
	if edge() != 60 || h.t != 1 {
		t.Error("at the end:", edge(), h.t)
	}
	v.JumpTo(100)
	s.Wait(16 * time.Millisecond)
	if edge() != 100 || h.offset != 100 {
		t.Error("after JumpTo:", edge(), h.offset)
	}
	v.ScrollTo(0)
	s.Wait(time.Second)
	// Pull it down, with the finger on the header.
	for i := range 20 {
		s.X, s.Y, s.Down = 50, 50+8*i, true
		s.Wait(16 * time.Millisecond)
	}
	if edge() <= 200 || h.offset >= 0 {
		t.Error("pulled down:", edge(), h.offset)
	}
}

func TestPushUp(t *testing.T) {
	red, blue := paint.Hex(0xFF0000), paint.Hex(0x0000FF)
	s := widgettest.NewScreen(100, 200)
	app := s.Start(&tw.Container{Color: red})
	between := func(what string) {
		t.Helper()
		s.Wait(100 * time.Millisecond)
		if top, bottom := pixelAt(s, 0, 0), pixelAt(s, 99, 199); top != red.Pixel() || bottom != blue.Pixel() {
			t.Errorf("%s: %x at the top and %x at the bottom", what, top, bottom)
		}
		s.Wait(time.Second)
	}
	app.PushUp(&tw.Container{Color: blue})
	between("coming")
	if pixelAt(s, 0, 0) != blue.Pixel() {
		t.Error("the page isn't there")
	}
	app.Pop()
	between("going")
	if pixelAt(s, 0, 199) != red.Pixel() {
		t.Error("the page is still there")
	}
}

func TestTextFontAndHeight(t *testing.T) {
	text := &tw.Text{Data: "one\ntwo\nthree", Font: fonts.Regular14, Height: 40}
	s := widgettest.NewScreen(200, 200)
	s.Start(&tw.Align{Child: text})
	if got := text.Size(); got.H != 120 || got.W != fonts.Regular14.Width("three") {
		t.Error("the text is", got)
	}
}

func TestImageFit(t *testing.T) {
	// White on the left, black on the right.
	p := &paint.Picture{W: 4, H: 2, Pix: "\xff\xff\xff\xff\x00\x00\x00\x00\xff\xff\xff\xff\x00\x00\x00\x00"}
	back := paint.Hex(0x00FF00)
	for _, c := range []struct {
		fit            tw.BoxFit
		corner, inside bool // whether the picture is at the top, and near it
	}{{tw.BoxFitCover, true, true}, {tw.BoxFitFill, true, true}, {tw.BoxFitContain, false, true}} {
		s := widgettest.NewScreen(100, 100)
		s.Start(&tw.Container{Color: back, Child: &tw.Image{Picture: p, Fit: c.fit}})
		if got := pixelAt(s, 1, 1) != back.Pixel(); got != c.corner {
			t.Error("fit", c.fit, "covers the corner:", got)
		}
		if pixelAt(s, 1, 50) != 0xFFFF || pixelAt(s, 98, 50) != 0 {
			t.Error("fit", c.fit, "has the wrong pixels in the middle")
		}
	}
}
