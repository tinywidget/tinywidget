package tinywidget_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

// does is a Ticker that runs a function.
type does struct {
	tw.Node
	do    func()
	ticks int
}

func (d *does) Layout(tw.Constraints) tw.Size { return tw.Size{W: 10, H: 10} }
func (d *does) Tick(time.Duration) {
	d.ticks++
	if d.do != nil {
		d.do()
	}
}

// What moves by itself may hide anything, whether that had its turn already
// or not, and the others still get theirs.
func TestHideWhileMoving(t *testing.T) {
	for at := range 3 {
		seen := tw.NewValue(true)
		var all [3]*does
		col := &tw.Column{}
		for i := range all {
			all[i] = &does{}
			col.Children = append(col.Children, all[i])
		}
		col.Children[at] = &tw.Visibility{Visible: seen, Child: &tw.Column{Children: []tw.Widget{all[at], &tw.CircularProgressIndicator{}}}}
		s := widgettest.NewScreen(200, 300)
		app := s.Start(col)
		before := app.Tickers()
		all[1].do = func() { seen.Set(false) }
		a, b, c := all[0].ticks, all[1].ticks, all[2].ticks
		s.Wait(64 * time.Millisecond)
		for i, was := range []int{a, b, c} {
			if d := all[i].ticks - was; i != at && d < 4 {
				t.Errorf("hiding %d: %d moved %d times", at, i, d)
			}
		}
		if got := app.Tickers(); got != before-1 {
			t.Errorf("hiding %d: %d tickers are left", at, got)
		}
		gone := all[at].ticks
		s.Wait(64 * time.Millisecond)
		if all[at].ticks != gone {
			t.Errorf("hiding %d: it still moves", at)
		}
	}
}

func TestPopWhileMoving(t *testing.T) {
	under, in := &does{}, &does{}
	s := widgettest.NewScreen(200, 300)
	app := s.Start(&tw.Center{Child: under})
	app.ShowDialog(&tw.AlertDialog{Title: "Wait", Content: in})
	s.Wait(64 * time.Millisecond)
	under.do = func() {
		if app.CanPop() {
			app.Pop()
		}
	}
	s.Wait(200 * time.Millisecond)
	if app.CanPop() {
		t.Error("the dialog is still there")
	}
}

func TestHideWhileScrolling(t *testing.T) {
	seen := tw.NewValue(true)
	long := &tw.Column{}
	for i := range 40 {
		long.Children = append(long.Children, &tw.Text{Data: fmt.Sprint("line ", i)})
	}
	first := &tw.SingleChildScrollView{Child: long}
	s := widgettest.NewScreen(200, 300)
	s.Start(&tw.Column{Children: []tw.Widget{
		&tw.Expanded{Child: first},
		&tw.Visibility{Visible: seen, Child: &tw.SizedBox{Height: 40, Child: &tw.SingleChildScrollView{Child: box(9, 9)}}},
		&tw.SizedBox{Height: 40, Child: &tw.SingleChildScrollView{Child: box(9, 9)}},
	}})
	first.OnScroll = func(int) { seen.Set(false) }
	first.ScrollTo(200)
	s.Wait(time.Second)
	if first.Offset() != 200 {
		t.Error("scrolled to", first.Offset())
	}
}

func TestNothingGiven(t *testing.T) {
	text := &tw.Text{Data: "here"}
	for _, w := range []tw.Widget{
		&tw.SingleChildScrollView{},
		&tw.SingleChildScrollView{ScrollDirection: tw.Horizontal},
		&tw.Visibility{},
		&tw.Visibility{Child: text},
		&tw.LinearProgressIndicator{},
		&tw.ValueListenableBuilder[int]{Builder: func(*tw.Theme, int, tw.Widget) tw.Widget { return box(5, 5) }},
		&tw.AnimatedValueListenableBuilder[int]{Builder: func(*tw.Theme, int, tw.Widget) tw.Widget { return box(5, 5) }},
	} {
		r := start(t, 200, 100, w)
		r.settle()
		r.s.X, r.s.Y, r.s.Down = 50, 50, true
		r.step()
		r.s.Down = false
		r.step()
		for _, k := range []tw.Key{tw.KeyTab, tw.KeyDown, tw.KeyUp} {
			r.app.Press(k)
		}
		r.app.SetTheme(&tw.Dark)
		r.settle()
		r.samePicture()
	}
	if text.Size().W == 0 {
		t.Error("a Visibility without a Value hides its child")
	}
}

func TestSetChildren(t *testing.T) {
	for _, in := range []string{"row", "column", "stack"} {
		field := &tw.TextField{Label: "Name"}
		width := func(w tw.Widget) tw.Widget { return &tw.SizedBox{Width: 90, Child: w} }
		kept, other, spin := width(field), width(&tw.Text{Data: "other"}), width(&tw.CircularProgressIndicator{})
		var w tw.Widget
		var set func([]tw.Widget)
		kids := []tw.Widget{other, kept}
		switch in {
		case "row":
			c := &tw.Row{Children: kids}
			w, set = c, c.SetChildren
		case "column":
			c := &tw.Column{Children: kids}
			w, set = c, c.SetChildren
		case "stack":
			c := &tw.Stack{Children: kids}
			w, set = c, c.SetChildren
		}
		r := start(t, 300, 400, &tw.Scaffold{Body: w})
		r.settle()
		field.Focus()
		r.settle()
		set([]tw.Widget{kept, spin})
		r.settle()
		r.samePicture()
		if !field.Focused() {
			t.Error(in, "the field lost the keyboard")
		}
		if other.Base().App() != nil || spin.Base().App() == nil || r.app.Tickers() != 1 {
			t.Error(in, "the wrong ones are in the app")
		}
		set(append([]tw.Widget{other}, kept, spin))
		r.settle()
		r.samePicture()
		set(nil)
		r.settle()
		r.samePicture()
		if field.Focused() || r.app.Tickers() != 0 || w.ChildCount() != 0 {
			t.Error(in, "something is left behind")
		}
	}

	// Before the widget is in an app, it is the same as setting the field.
	col := &tw.Column{Children: []tw.Widget{box(1, 1)}}
	col.SetChildren([]tw.Widget{box(2, 2), box(3, 3)})
	r := start(t, 300, 400, &tw.Scaffold{Body: col})
	r.settle()
	if col.ChildAt(1).Base().Size() != (tw.Size{W: 3, H: 3}) {
		t.Error("the new children aren't there")
	}

	col.Children = append(col.Children, &tw.CircularProgressIndicator{})
	col.SetChildren(col.Children)
	r.settle()
	if r.app.Tickers() != 1 {
		t.Error("one that was added first isn't there")
	}

	panics(t, "use SetChildren", func() {
		col.Children = append(col.Children, box(1, 1))
		col.MarkLayout()
		r.step()
	})
	col = &tw.Column{Children: []tw.Widget{box(1, 1), box(2, 2)}}
	start(t, 300, 400, &tw.Scaffold{Body: col})
	panics(t, "new slice", func() {
		col.Children[0] = nil
		col.SetChildren(nil)
	})
}

// The text of a tile and of a bar makes room for what is beside it.
func TestTitleMakesRoom(t *testing.T) {
	const title = "A title that is rather long for its place"
	for _, in := range []string{"trailing", "leading", "bar"} {
		v := tw.NewValue("9")
		text := &tw.Text{Value: v}
		page := &tw.Scaffold{}
		switch in {
		case "trailing":
			page.Body = &tw.ListTile{Title: title, Trailing: text}
		case "leading":
			page.Body = &tw.ListTile{Title: title, Leading: text}
		case "bar":
			page.AppBar = &tw.AppBar{Title: title, Actions: []tw.Widget{text}}
		}
		r := start(t, 300, 200, page)
		r.settle()
		t.Run(in, func(t *testing.T) {
			r.T = t
			// After two small changes, no framebuffer waits to be painted whole.
			for _, s := range []string{"8", "7", "1234567"} {
				v.Set(s)
				r.settle()
			}
			r.samePicture()
			for _, s := range []string{"7654321", "1234567", "1"} {
				v.Set(s)
				r.settle()
			}
			r.samePicture()
		})
	}
}

func TestCutTextInRow(t *testing.T) {
	text := &tw.Text{Data: "one\ntwo", MaxLines: 1}
	line := &tw.Text{Data: "one…"}
	layout(t, &tw.Row{Children: []tw.Widget{text, line}})
	if text.Size() != line.Size() {
		t.Error("the text is", text.Size(), "and not", line.Size())
	}
}

// circle is a widget with a radius that changes.
type circle struct {
	tw.Node
	r int
}

func (c *circle) Layout(tw.Constraints) tw.Size { return tw.Size{W: 2 * c.r, H: 2 * c.r} }
func (c *circle) Paint(cv *paint.Canvas) {
	cv.RRect(paint.XYWH(0, 0, 2*c.r, 2*c.r), c.r, paint.Hex(0xFF0000))
}

// A page that slides out was painted once, with the ring around what had the
// focus. A touch takes that away there too.
func TestRingWhileSlidingOut(t *testing.T) {
	r := start(t, 300, 200, &tw.Scaffold{Body: &tw.Text{Data: "first"}})
	r.app.Push(&tw.Scaffold{AppBar: &tw.AppBar{Title: "Second"}, Body: &tw.Text{Data: "second"}})
	r.settle()
	r.app.Press(tw.KeyTab)
	r.settle()
	r.app.Pop()
	for range 3 {
		r.step()
	}
	r.finger(5, 190, true)
	if !r.app.Sliding() {
		t.Fatal("it is gone already")
	}
	still := func() []uint16 { // the clock doesn't go on, so nothing moves
		for range 3 {
			if _, err := r.app.Step(); err != nil {
				t.Fatal(err)
			}
		}
		return append([]uint16(nil), r.s.Pixels()...)
	}
	before := still()
	r.app.RepaintAll()
	if !slices.Equal(before, still()) {
		t.Error("the ring is still there")
	}
}
