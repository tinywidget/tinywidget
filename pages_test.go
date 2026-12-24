package tinywidget_test

import (
	"math/rand"
	"runtime"
	"testing"
	"time"
	"weak"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

// centre is the middle of a widget that isn't in a scroll view.
func centre(w tw.Widget) (x, y int) {
	b := w.Base().Bounds()
	return (b.X0 + b.X1) / 2, (b.Y0 + b.Y1) / 2
}

func (r *tester) tapOn(w tw.Widget) {
	x, y := centre(w)
	r.finger(x, y, true)
	r.finger(x, y, false)
}

func TestPushAndPop(t *testing.T) {
	n := tw.NewValue("text")
	button := &tw.FilledButton{Label: "B"}
	first := &tw.Scaffold{AppBar: &tw.AppBar{Title: "First"}, Body: &tw.Center{Child: button}}
	r := start(t, 320, 480, first)
	second := &tw.Scaffold{AppBar: &tw.AppBar{Title: "Second"}, Body: &tw.Text{Value: n}}
	button.OnPressed = func() { r.app.Push(second) }

	r.app.Pop() // nothing to go back to
	if r.app.CanPop() || r.step() {
		t.Error("the first page can be popped")
	}
	for range 3 {
		r.tapOn(button)
		if r.app.Shown() != 2 || n.Listeners() != 1 {
			t.Fatal("no slide:", r.app.Shown(), n.Listeners())
		}
		r.settle()
		if r.app.Shown() != 1 || !r.app.CanPop() {
			t.Fatal("not on the second page")
		}
		r.finger(20, 28, true) // the arrow in the bar
		r.finger(20, 28, false)
		r.settle()
		if r.app.CanPop() || n.Listeners() != 0 {
			t.Fatal("not back:", n.Listeners())
		}
	}
	if r.app.Spare() != 1 {
		t.Errorf("%d layers for one slide at a time", r.app.Spare())
	}
	r.app.Push(second)
	r.app.Pop() // at once
	r.app.Push(second)
	r.app.Press(tw.KeyEscape)
	r.settle()
	if r.app.CanPop() {
		t.Error("Escape doesn't go back")
	}
}

func TestDialog(t *testing.T) {
	r := start(t, 320, 480, &tw.Scaffold{Body: &tw.SizedBox{}})
	ok := 0
	button := &tw.TextButton{Label: "OK", OnPressed: func() { ok++; r.app.Pop() }}
	d := &tw.AlertDialog{Title: "Sure?", Text: "This can't be undone.", Actions: []tw.Widget{button}}
	r.app.ShowDialog(d)
	r.settle()
	b := d.Base().Bounds()
	r.finger(b.X0+30, b.Y0+30, true) // on the dialog, but on nothing in it
	r.finger(b.X0+30, b.Y0+30, false)
	if !r.app.CanPop() {
		t.Fatal("a tap on the dialog closes it")
	}
	r.tapOn(button)
	if ok != 1 || r.app.CanPop() {
		t.Fatal("the button doesn't work", ok)
	}
	r.app.ShowDialog(d)
	r.settle()
	r.finger(5, 5, true)
	r.finger(5, 5, false)
	if r.app.CanPop() {
		t.Error("a tap next to the dialog doesn't close it")
	}
	r.settle()
}

func TestSnackBar(t *testing.T) {
	r := start(t, 320, 480, &tw.Scaffold{Body: &tw.SizedBox{}})
	before := append([]uint16(nil), r.s.Pixels()...)
	at := 430*320 + 30
	r.app.ShowSnackBar("Saved")
	r.settle()
	if r.s.Pixels()[at] == before[at] {
		t.Error("no snack bar")
	}
	r.now = r.now.Add(5 * time.Second)
	r.settle()
	for i, p := range r.s.Pixels() {
		if p != before[i] {
			t.Fatal("the snack bar left something at", i%320, i/320)
		}
	}
}

func TestCheckboxAndSwitch(t *testing.T) {
	a, b, told := tw.NewValue(false), tw.NewValue(true), 0
	box := &tw.Checkbox{Value: a, OnChanged: func(bool) { told++ }}
	sw := &tw.Switch{Value: b, OnChanged: func(bool) { told++ }}
	r := start(t, 320, 480, &tw.Scaffold{Body: &tw.Row{Children: []tw.Widget{box, sw}}})
	r.tapOn(box)
	r.tapOn(sw)
	if !a.Get() || b.Get() || told != 2 {
		t.Error(a.Get(), b.Get(), told)
	}
}

func TestSpinnerStopsWhenCovered(t *testing.T) {
	r := start(t, 320, 480, &tw.Scaffold{Body: &tw.Center{Child: &tw.CircularProgressIndicator{}}})
	drawn := 0
	for range 50 {
		if r.step() {
			drawn++
		}
	}
	if drawn < 5 || drawn > 12 {
		t.Errorf("%d frames in 0.8 s of turning", drawn)
	}
	r.app.Push(&tw.Scaffold{})
	for range 40 {
		r.step()
	}
	r.settle()
}

func TestSlidesDontAllocate(t *testing.T) {
	r := start(t, 320, 480, &tw.Scaffold{Body: testList(50, map[int]int{})})
	next := &tw.Scaffold{AppBar: &tw.AppBar{Title: "Next"}, Body: testList(50, map[int]int{})}
	r.app.Push(next)
	r.wait(40)
	r.app.Pop()
	r.wait(40)
	r.app.Push(next)
	r.wait(2)
	if n := testing.AllocsPerRun(8, func() { r.step() }); n != 0 {
		t.Errorf("%v allocations a frame", n)
	}
}

func (r *tester) wait(steps int) {
	for range steps {
		r.step()
	}
}

func TestPopTo(t *testing.T) {
	first := &tw.Scaffold{}
	r := start(t, 320, 480, first)
	text := tw.NewValue("x")
	var pages []tw.Widget
	for range 3 {
		pages = append(pages, &tw.Scaffold{Body: &tw.Text{Value: text}})
		r.app.Push(pages[len(pages)-1])
	}
	r.app.ShowDialog(&tw.AlertDialog{Title: "D"})
	r.app.PopTo(pages[2])
	r.settle()
	if text.Listeners() != 3 {
		t.Error("only the dialog should go;", text.Listeners(), "pages are left of 3")
	}
	r.app.PopTo(&tw.Scaffold{}) // not there
	r.app.ShowDialog(&tw.AlertDialog{Title: "D"})
	r.app.PopTo(first)
	r.settle()
	if text.Listeners() != 0 || r.app.CanPop() {
		t.Error("not back at the first page:", text.Listeners())
	}
}

func TestPersistentDialog(t *testing.T) {
	r := start(t, 320, 480, &tw.Scaffold{})
	r.app.ShowDialog(&tw.AlertDialog{Title: "Wait", Persistent: true})
	r.settle()
	r.finger(5, 5, true)
	r.finger(5, 5, false)
	if !r.app.CanPop() {
		t.Error("a tap closed it")
	}
}

// Whatever pages, dialogs and messages come and go, the screen must be what
// painting everything afresh would give.
func TestPagesPartialPaintMatchesFull(t *testing.T) {
	const w, h = 240, 420
	slides, dialogs := 0, 0
	for seed := range int64(12) {
		rnd := rand.New(rand.NewSource(seed))
		on, percent, text := tw.NewValue(false), tw.NewValue(30), tw.NewValue("a")
		var newPage func(depth int) tw.Widget
		newPage = func(depth int) tw.Widget {
			items := []tw.Widget{
				&tw.Row{Children: []tw.Widget{&tw.Checkbox{Value: on}, &tw.Switch{Value: on}, &tw.CircularProgressIndicator{Diameter: 48}}},
				&tw.LinearProgressIndicator{Value: percent},
				&tw.Text{Value: text},
				&tw.Stack{Children: []tw.Widget{
					&tw.Container{Color: paint.Hex(0x80C0FF), Width: 150, Height: 70},
					&tw.Padding{Padding: tw.All(20), Child: &tw.Text{Value: text}},
				}},
				&tw.TextField{Label: "Field"},
				&tw.Visibility{Visible: on, Child: &tw.Checkbox{Value: on}},
				&tw.Container{Color: paint.Hex(uint32(rnd.Intn(1 << 24))), Height: 100},
			}
			rnd.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
			col := &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Spacing: 8, Children: items}
			switch rnd.Intn(4) {
			case 0:
				return &tw.Scaffold{AppBar: &tw.AppBar{Title: "Page"}, Body: col}
			case 1:
				return &tw.Padding{Padding: tw.All(10), Child: col} // nothing opaque
			}
			return &tw.Scaffold{AppBar: &tw.AppBar{Title: "Page"}, Body: &tw.SingleChildScrollView{Child: col}}
		}
		r := start(t, w, h, newPage(0))
		x, y := 0, 0
		for round := range 1200 {
			switch rnd.Intn(40) {
			case 0, 1, 2, 3, 4, 5:
				r.s.Down, x, y = !r.s.Down, rnd.Intn(w), rnd.Intn(h)
			case 6, 7:
				r.app.Push(newPage(1))
			case 8, 9, 10:
				r.app.Pop()
			case 11:
				r.app.ShowDialog(&tw.AlertDialog{Title: "Title", Text: "Some text that wraps", Content: &tw.LinearProgressIndicator{Value: percent}})
			case 12:
				r.app.ShowDialog(&tw.AlertDialog{Content: &tw.TextField{Label: "In a dialog"}, Actions: []tw.Widget{&tw.TextButton{Label: "OK", OnPressed: r.app.Pop}}})
			case 13:
				r.app.ShowSnackBar([]string{"Hello", "A message that is too long for one line", ""}[rnd.Intn(3)])
			case 14, 15:
				on.Set(!on.Get())
			case 16, 17:
				percent.Set(rnd.Intn(110) - 5)
			case 18, 19:
				text.Set([]string{"a", "longer", "much longer text for two lines"}[rnd.Intn(3)])
			case 20:
				if rnd.Intn(4) == 0 {
					r.app.SetTheme(looks[rnd.Intn(len(looks))])
				}
			}
			x, y = x+rnd.Intn(9)-4, y+rnd.Intn(9)-4
			r.s.X, r.s.Y = min(max(x, 0), w-1), min(max(y, 0), h-1)
			slid := r.app.Sliding()
			r.step()
			switch {
			case r.app.Sliding():
				slides++
			case r.app.Shown() > 1:
				dialogs++
			}
			if rnd.Intn(3) > 0 { // let both framebuffers get old
				continue
			}
			if slid && !r.app.Sliding() {
				continue // spinners stood still, and turn in the next frame
			}
			got := append([]uint16(nil), r.s.Pixels()...)
			r.app.RepaintAll()
			if drawn, err := r.app.Step(); !drawn || err != nil {
				t.Fatal(drawn, err)
			}
			for i, want := range r.s.Pixels() {
				if got[i] != want {
					t.Fatalf("seed %d round %d: pixel %d, %d was %04x, want %04x", seed, round, i%w, i/w, got[i], want)
				}
			}
		}
	}
	if slides < 2000 || dialogs < 2000 {
		t.Errorf("weak test: %d rounds with a slide, %d with a dialog", slides, dialogs)
	}
}

// TestPagesAreFreed checks that nothing holds on to a page that is gone. A
// board has no memory for that.
func TestPagesAreFreed(t *testing.T) {
	r := start(t, 320, 480, &tw.Scaffold{Body: &tw.SizedBox{}})
	page := func() weak.Pointer[tw.Scaffold] {
		p := &tw.Scaffold{AppBar: &tw.AppBar{Title: "Two"}, Body: &tw.Column{Children: []tw.Widget{
			&tw.CircularProgressIndicator{},
			&tw.Expanded{Child: &tw.SingleChildScrollView{Child: &tw.Column{MainAxisSize: tw.MainAxisMin, Children: []tw.Widget{
				&tw.TextField{}, &tw.SizedBox{Height: 900},
			}}}},
		}}}
		r.app.Push(p)
		r.settle()
		r.finger(160, 160, true) // on the field, which brings up the keyboard
		r.finger(160, 160, false)
		r.settle()
		r.app.Pop()
		r.settle()
		return weak.Make(p)
	}()
	runtime.GC()
	runtime.GC()
	if page.Value() != nil {
		t.Error("something still has the page")
	}
}
