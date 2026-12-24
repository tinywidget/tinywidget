package tinywidget_test

import (
	"math/rand"
	"strconv"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/widgettest"
)

func (r *tester) keys(ks ...tw.Key) {
	r.Helper()
	for _, k := range ks {
		r.app.Press(k)
		r.step()
	}
}

func (r *tester) at(w tw.Widget, what string) {
	r.Helper()
	if !w.Base().HasFocus() {
		r.Fatalf("the focus isn't on %s", what)
	}
}

func TestTabAndArrows(t *testing.T) {
	var log string
	button := func(s string) *tw.FilledButton {
		return &tw.FilledButton{Label: s, OnPressed: func() { log += s }}
	}
	a, b, c, d := button("a"), button("b"), button("c"), button("d")
	off := &tw.FilledButton{Label: "off"}
	check := &tw.Checkbox{}
	r := start(t, 480, 800, &tw.Column{CrossAxisAlignment: tw.CrossAxisStart, Children: []tw.Widget{
		&tw.Row{Children: []tw.Widget{a, off, b}}, &tw.Row{Children: []tw.Widget{c, &tw.Spacer{}, d}}, check,
	}})
	r.keys(tw.KeyEnter) // nothing has the focus
	r.keys(tw.KeyTab)
	r.at(a, "a")
	r.samePicture()
	r.keys(tw.KeyTab)
	r.at(b, "b, past the disabled one")
	r.keys(tw.KeyTab, tw.KeyTab, tw.KeyTab)
	r.at(check, "the checkbox")
	r.app.Type(" ")
	if !check.Value.Get() {
		t.Error("space did nothing")
	}
	r.keys(tw.KeyTab)
	r.at(a, "a, all the way round")
	r.keys(tw.KeyShiftTab)
	r.at(check, "the checkbox, backwards")
	r.keys(tw.KeyUp)
	r.at(c, "c")
	r.keys(tw.KeyRight)
	r.at(d, "d")
	r.keys(tw.KeyRight)
	r.at(d, "d still")
	r.keys(tw.KeyUp)
	r.at(b, "b")
	r.keys(tw.KeyEnter, tw.KeyLeft, tw.KeyEnter)
	if log != "ba" {
		t.Errorf("pressed %q", log)
	}
	r.samePicture()

	// A finger hides the mark, and the keys go on from there.
	r.tapOn(d)
	if d.HasFocus() || a.HasFocus() {
		t.Error("the mark stays after a touch")
	}
	r.keys(tw.KeyEnter)
	r.at(d, "d")
	if log != "bad" {
		t.Errorf("the first key after a touch pressed something: %q", log)
	}
	r.keys(tw.KeyEnter)
	if log != "badd" {
		t.Errorf("pressed %q", log)
	}
}

// Every row of a long list can be reached, although few of them exist.
func TestFocusInList(t *testing.T) {
	for _, reuse := range []bool{false, true} {
		taps := map[int]int{}
		list := testList(300, taps)
		if reuse {
			list.ItemBuilder = func(i int, old tw.Widget) tw.Widget {
				tile, _ := old.(*tw.ListTile)
				if tile == nil {
					tile = &tw.ListTile{Trailing: &tw.TextButton{}}
				}
				b := tile.Trailing.(*tw.TextButton)
				tile.Title, b.Label = "Row "+strconv.Itoa(i), "B"+strconv.Itoa(i)
				tile.OnTap, b.OnPressed = func() { taps[i]++ }, func() { taps[1000+i]++ }
				return tile
			}
		}
		top := &tw.TextButton{Label: "Top", OnPressed: func() {}}
		bottom := &tw.TextButton{Label: "Bottom", OnPressed: func() {}}
		r := start(t, 320, 480, &tw.Column{Children: []tw.Widget{top, &tw.Expanded{Child: list}, bottom}})
		r.keys(tw.KeyDown)
		r.at(top, "the top button")
		visible := func(i int) {
			t.Helper()
			w := list.Item(i)
			if w == nil {
				t.Fatalf("row %d doesn't exist", i)
			}
			for range 60 {
				r.step()
			}
			if b, l := r.app.OnScreen(list.Item(i)), list.Bounds(); b.Y0 < l.Y0 || b.Y1 > l.Y1 {
				t.Fatalf("row %d is at %v, the list at %v", i, b, l)
			}
		}
		for i := range 300 { // as fast as a held key and faster
			r.keys(tw.KeyDown)
			r.at(list.Item(i), "row "+strconv.Itoa(i))
			if i%7 == 0 {
				r.keys(tw.KeyEnter)
				if taps[i] != 1 {
					t.Fatalf("row %d wasn't tapped", i)
				}
			}
			if i%50 == 3 {
				visible(i)
				r.samePicture()
			}
		}
		visible(299)
		r.keys(tw.KeyDown)
		r.at(bottom, "the bottom button")
		r.keys(tw.KeyUp)
		r.at(list.Item(299), "the last row again")
		r.keys(tw.KeyRight, tw.KeyEnter)
		if taps[1299] != 1 {
			t.Fatal("the button in the row wasn't pressed")
		}
		r.keys(tw.KeyUp)
		r.at(list.Item(298).(*tw.ListTile).Trailing, "the button above")
		for i := 298; i > 0; i-- {
			r.keys(tw.KeyShiftTab, tw.KeyShiftTab)
		}
		r.at(list.Item(0).(*tw.ListTile).Trailing, "the button in row 0")
		// Flick away, and the keys still know the place.
		list.ScrollTo(5000)
		r.settle()
		if list.Item(0) != nil {
			t.Fatal("weak test: row 0 still exists")
		}
		r.keys(tw.KeyDown)
		r.wait(5)
		if list.Item(0) == nil || !list.Item(0).(*tw.ListTile).Trailing.Base().HasFocus() {
			t.Fatal("lost the place in the list")
		}
		list.ItemCount = 0
		list.Refresh()
		r.step()
		r.keys(tw.KeyDown, tw.KeyTab, tw.KeyUp)
	}
}

// Text without anything to press can be read with the arrows.
func TestArrowsScroll(t *testing.T) {
	list := &tw.ListView{ItemCount: 1000, ItemExtent: 40, ItemBuilder: func(i int, _ tw.Widget) tw.Widget {
		return &tw.Text{Data: strconv.Itoa(i)}
	}}
	r := start(t, 320, 480, list)
	r.keys(tw.KeyDown)
	r.wait(100)
	if list.Offset() != 240 {
		t.Errorf("the list is at %d", list.Offset())
	}
	r.keys(tw.KeyUp, tw.KeyUp)
	r.wait(100)
	if list.Offset() != 0 {
		t.Errorf("the list is at %d", list.Offset())
	}

	// A button far down doesn't make one miss what is above it.
	b1 := &tw.TextButton{Label: "1", OnPressed: func() {}}
	b2 := &tw.TextButton{Label: "2", OnPressed: func() {}}
	v := &tw.SingleChildScrollView{Child: &tw.Column{Children: []tw.Widget{b1, box(10, 2000), b2, box(10, 700)}}}
	r = start(t, 320, 480, v)
	r.keys(tw.KeyDown, tw.KeyDown)
	r.wait(100)
	if v.Offset() != 240 || !b1.HasFocus() {
		t.Errorf("at %d", v.Offset())
	}
	for range 12 {
		r.keys(tw.KeyDown)
		r.wait(100)
	}
	r.at(b2, "the far button")
	if v.Offset() != 2000+64+64+700-480 {
		t.Errorf("can't scroll to the end: %d", v.Offset())
	}
}

func TestFocusOfPages(t *testing.T) {
	var r *tester
	yes := &tw.TextButton{Label: "Yes"}
	yes.OnPressed = func() { r.app.Pop() }
	open := &tw.FilledButton{Label: "Open", OnPressed: func() {
		r.app.ShowDialog(&tw.AlertDialog{Title: "Sure?", Actions: []tw.Widget{yes}})
	}}
	first := &tw.FilledButton{Label: "First", OnPressed: func() {}}
	r = start(t, 480, 800, &tw.Column{Children: []tw.Widget{first, open}})
	r.keys(tw.KeyDown, tw.KeyDown, tw.KeyEnter, tw.KeyTab)
	r.at(yes, "the dialog's button")
	r.samePicture()
	r.keys(tw.KeyTab)
	r.at(yes, "the dialog's only button")
	r.keys(tw.KeyEnter)
	r.at(open, "what opened the dialog")
	r.samePicture()

	in := &tw.TextButton{Label: "In", OnPressed: func() {}}
	r.app.Push(&tw.Scaffold{AppBar: &tw.AppBar{Title: "Next"}, Body: in})
	r.keys(tw.KeyTab, tw.KeyTab) // while it slides in
	r.at(in, "the new page's button")
	r.keys(tw.KeyShiftTab, tw.KeyEnter)
	r.settle()
	r.at(open, "the page before")
	if r.app.CanPop() {
		t.Error("the back button did nothing")
	}
}

func TestFocusSurvivesNewWidgets(t *testing.T) {
	n := tw.NewValue(0)
	first := &tw.TextButton{Label: "First", OnPressed: func() {}}
	r := start(t, 480, 800, &tw.Column{Children: []tw.Widget{first, &tw.ValueListenableBuilder[int]{
		Value: n,
		Builder: func(_ *tw.Theme, v int, _ tw.Widget) tw.Widget {
			return &tw.FilledButton{Label: strconv.Itoa(v), OnPressed: func() { n.Set(v + 1) }}
		},
	}}})
	r.keys(tw.KeyTab, tw.KeyTab)
	for range 5 {
		r.keys(tw.KeyEnter)
	}
	if n.Get() != 5 {
		t.Errorf("counted to %d", n.Get())
	}
	r.samePicture()
}

// With a real keyboard, the one on the screen stays away.
func TestFormWithKeyboard(t *testing.T) {
	f := startForm(t)
	f.a.OnSubmitted = func(string) { f.b.Focus() }
	f.keys(tw.KeyTab)
	f.app.Type("Ann Lee")
	f.keys(tw.KeyLeft, tw.KeyBackspace)
	if got := f.a.Controller.Text(); got != "Ann Le" {
		t.Errorf("typed %q", got)
	}
	if !f.app.Typing() || f.keyboardUp() {
		t.Error("the keyboard on the screen came up")
	}
	f.keys(tw.KeyEnter)
	f.app.Type("pw")
	f.wait(100)
	if !f.b.Focused() || f.keyboardUp() || f.b.Controller.Text() != "pw" {
		t.Error("Enter doesn't lead to the next field")
	}
	if b := f.app.OnScreen(f.b); b.Y1 > 800 {
		t.Errorf("the field is at %v", b)
	}
	f.keys(tw.KeyTab) // the eye
	if f.app.Typing() {
		t.Error("still typing")
	}
	f.keys(tw.KeyShiftTab, tw.KeyEscape)
	f.samePicture()
	f.app.Type("x")
	if f.b.Controller.Text() != "pwx" {
		t.Errorf("typing on the marked field gave %q", f.b.Controller.Text())
	}
	b := f.app.OnScreen(f.b)
	f.tap(b.X0+30, b.Y0+30)
	f.wait(80)
	if !f.keyboardUp() {
		t.Error("no keyboard after a tap")
	}
	for range 3 { // it is far up, so the page scrolls first
		f.keys(tw.KeyUp)
		f.wait(80)
	}
	if !f.a.Focused() || f.keyboardUp() {
		t.Error("the arrow doesn't go to the field above")
	}
}

func (f *form) keyboardUp() bool { _, y, _ := f.app.FindKey(tw.EnterKey); return y < 800 }

// Three buttons are enough to type.
func TestTypeWithButtons(t *testing.T) {
	f := startForm(t)
	var next, enter, up bool
	f.app.AddButton(tw.KeyTab, func() bool { return next })
	f.app.AddButton(tw.KeyEnter, func() bool { return enter })
	f.app.AddButton(tw.KeyUp, func() bool { return up })
	push := func(b *bool) {
		*b = true
		f.wait(3)
		*b = false
		f.wait(3)
	}
	push(&next)
	if f.app.Typing() {
		t.Fatal("no way past the field")
	}
	push(&enter)
	f.wait(80)
	if !f.keyboardUp() {
		t.Fatal("no keyboard")
	}
	for _, want := range "ok, Go" {
		if want == 'G' {
			for n := 0; f.app.Picked() != tw.ShiftKey; n++ {
				if push(&next); n > 40 {
					t.Fatal("can't find Shift")
				}
			}
			push(&enter)
		}
		for n := 0; f.app.Picked() != want; n++ {
			if push(&next); n > 40 {
				t.Fatalf("can't find %q", want)
			}
		}
		f.samePicture()
		push(&enter)
	}
	if got := f.a.Controller.Text(); got != "ok, Go" {
		t.Errorf("typed %q", got)
	}
	for n := 0; f.app.Picked() != tw.DeleteKey; n++ {
		if push(&next); n > 40 {
			t.Fatal("can't find Delete")
		}
	}
	push(&enter)
	if got := f.a.Controller.Text(); got != "ok, G" {
		t.Errorf("deleting gave %q", got)
	}
	for f.app.Picked() != tw.EnterKey {
		push(&next)
	}
	push(&enter)
	f.wait(80)
	if f.keyboardUp() || !f.a.HasFocus() {
		t.Error("Enter doesn't put the keyboard away")
	}
	f.samePicture()
}

func TestButtonsBounceAndRepeat(t *testing.T) {
	count := map[tw.Key]int{}
	w := &keyCounter{count: count}
	r := start(t, 200, 200, w)
	r.app.Focus(w)
	down, enter := false, false
	r.app.AddButton(tw.KeyDown, func() bool { return down })
	r.app.AddButton(tw.KeyEnter, func() bool { return enter })
	step := func(d time.Duration) {
		r.now = r.now.Add(d - 16*time.Millisecond)
		r.step()
	}
	for i := range 6 { // chatter
		down = i%2 == 0
		step(3 * time.Millisecond)
	}
	down = true
	step(30 * time.Millisecond)
	if count[tw.KeyDown] != 1 {
		t.Errorf("one push counted as %d", count[tw.KeyDown])
	}
	for range 100 {
		step(10 * time.Millisecond) // 1 s
	}
	if n := count[tw.KeyDown]; n < 6 || n > 9 {
		t.Errorf("repeated %d times in a second", n)
	}
	down, enter = false, true
	for range 200 {
		step(10 * time.Millisecond)
	}
	if count[tw.KeyEnter] > 1 {
		t.Errorf("Enter repeats: %d", count[tw.KeyEnter])
	}
}

type keyCounter struct {
	tw.Node
	count map[tw.Key]int
}

func (k *keyCounter) Layout(c tw.Constraints) tw.Size { return tw.Size{W: 50, H: 50} }
func (k *keyCounter) CanFocus() bool                  { return true }
func (k *keyCounter) Key(key tw.Key) bool             { k.count[key]++; return true }

// Any mix of keys, buttons, touches and changes leaves the right picture.
func TestFocusPartialPaintMatchesFull(t *testing.T) {
	all := []tw.Key{tw.KeyTab, tw.KeyTab, tw.KeyShiftTab, tw.KeyUp, tw.KeyDown, tw.KeyDown, tw.KeyLeft, tw.KeyRight, tw.KeyEnter, tw.KeyEscape, tw.KeyBackspace}
	for seed := range int64(6) {
		rnd := rand.New(rand.NewSource(seed))
		var r *tester
		shown := tw.NewValue(true)
		text := tw.NewValue("text")
		var home func() tw.Widget
		home = func() tw.Widget {
			var row []tw.Widget
			for i := range 9 {
				row = append(row, &tw.TextButton{Label: "Strip " + strconv.Itoa(i), OnPressed: func() { text.Set(strconv.Itoa(i)) }})
			}
			return &tw.Scaffold{
				AppBar: &tw.AppBar{Title: "Page", Actions: []tw.Widget{&tw.Checkbox{}}},
				Body: &tw.SingleChildScrollView{Child: &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Children: []tw.Widget{
					&tw.TextField{Label: "Name"},
					&tw.SingleChildScrollView{ScrollDirection: tw.Horizontal, Child: &tw.Row{Children: row}},
					&tw.Visibility{Visible: shown, Child: &tw.FilledButton{Label: "Hide", OnPressed: func() { shown.Set(false) }}},
					&tw.Text{Value: text},
					&tw.ListTile{Title: "List", Trailing: &tw.Switch{}, OnTap: func() {
						if r.app.CanPop() {
							return
						}
						r.app.Push(&tw.Scaffold{AppBar: &tw.AppBar{Title: "List"}, Body: testList(40, map[int]int{})})
					}},
					&tw.FilledButton{Label: "Ask", OnPressed: func() {
						r.app.ShowDialog(&tw.AlertDialog{Title: "Well?", Actions: []tw.Widget{&tw.TextButton{Label: "No", OnPressed: func() { r.app.Pop() }}, &tw.TextButton{Label: "Hm"}}})
					}},
					box(10, 400),
					&tw.TextField{Label: "Last", ObscureText: true},
				}}},
			}
		}
		r = start(t, 320, 480, home())
		moved := map[bool]int{}
		for range 700 {
			switch n := rnd.Intn(20); {
			case n < 12:
				r.app.Press(all[rnd.Intn(len(all))])
			case n < 15:
				r.app.PressButton(all[rnd.Intn(len(all))])
			case n == 15:
				r.app.Type(string(rune('a' + rnd.Intn(26))))
			case n == 16:
				r.s.X, r.s.Y, r.s.Down = rnd.Intn(320), rnd.Intn(480), !r.s.Down
			case n == 17:
				shown.Set(!shown.Get())
			}
			for range rnd.Intn(4) {
				r.step()
			}
			if rnd.Intn(8) == 0 {
				if r.s.Down {
					r.finger(r.s.X, r.s.Y, false)
				}
				r.wait(60) // blinking cursors and such are the same afterwards
				frozen := r.now
				before := append([]uint16(nil), r.s.Pixels()...)
				r.app.RepaintAll()
				r.now = frozen.Add(-16 * time.Millisecond)
				r.step()
				for i, p := range r.s.Pixels() {
					if p != before[i] {
						t.Fatalf("seed %d: pixel %d, %d wasn't repainted", seed, i%320, i/320)
					}
				}
				moved[r.app.CanPop()]++
			}
		}
		if len(moved) < 2 {
			t.Errorf("weak test: %v", moved)
		}
	}
}

func TestFocusDoesntAllocate(t *testing.T) {
	list := &tw.ListView{ItemCount: 1000, ItemExtent: 50, ItemBuilder: func(i int, old tw.Widget) tw.Widget {
		if old == nil {
			return &tw.ListTile{Title: "x", OnTap: func() {}}
		}
		return old
	}}
	s := widgettest.NewScreen(320, 480)
	app := s.Start(list)
	s.Wait(100 * time.Millisecond)
	for range 100 {
		app.Press(tw.KeyDown)
		s.Wait(16 * time.Millisecond)
	}
	if n := testing.AllocsPerRun(100, func() {
		app.Press(tw.KeyDown)
		s.Wait(16 * time.Millisecond)
	}); n > 0 {
		t.Errorf("%v allocations for each key", n)
	}
}
