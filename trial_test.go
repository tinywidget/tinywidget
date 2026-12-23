package tinywidget_test

// What someone new to the toolkit ran into.

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/widgettest"
)

// everyValue is a widget for each kind of Value, all of which can be swapped.
type everyValue struct {
	tw.Column
	text  tw.Text
	check tw.Checkbox
	sw    tw.Switch
	bar   tw.LinearProgressIndicator
	vis   tw.Visibility
	field tw.TextField
}

type data struct {
	text  *tw.Value[string]
	on    *tw.Value[bool]
	n     *tw.Value[int]
	shown *tw.Value[bool]
	err   *tw.Value[string]
	edit  *tw.TextEditingController
}

func newData(i int) *data {
	d := &data{
		tw.NewValue("text " + strconv.Itoa(i)), tw.NewValue(i%2 == 0), tw.NewValue(i * 7 % 100),
		tw.NewValue(i%3 == 0), tw.NewValue(""), &tw.TextEditingController{},
	}
	d.edit.SetText("edit " + strconv.Itoa(i))
	return d
}

func (d *data) listeners() [5]int {
	return [5]int{d.text.Listeners(), d.on.Listeners(), d.n.Listeners(), d.shown.Listeners(), d.err.Listeners()}
}

func newEvery() *everyValue {
	e := &everyValue{}
	e.vis.Child = &tw.Text{Data: "visible"}
	e.Children = []tw.Widget{&e.text, &e.check, &e.sw, &e.bar, &e.vis, &e.field}
	return e
}

func (e *everyValue) show(d *data) {
	e.text.Value, e.check.Value, e.sw.Value, e.bar.Value = d.text, d.on, d.on, d.n
	e.vis.Visible, e.field.Error, e.field.Controller = d.shown, d.err, d.edit
}

// change sets one thing of d after the other.
func (d *data) changes() []func() {
	return []func(){
		func() { d.text.Set(d.text.Get() + "!") },
		func() { d.on.Set(!d.on.Get()) },
		func() { d.n.Set((d.n.Get() + 40) % 100) },
		func() { d.shown.Set(!d.shown.Get()) },
		func() { d.err.Set("wrong") },
		func() { d.edit.SetText("changed") },
	}
}

// A used row that gets other Values must follow those, and forget the old.
func TestListViewRowsWithOtherValues(t *testing.T) {
	const h = 400
	all := make([]*data, 40)
	for i := range all {
		all[i] = newData(i)
	}
	made := 0
	list := &tw.ListView{ItemCount: len(all), ItemExtent: h, ItemBuilder: func(i int, old tw.Widget) tw.Widget {
		e, ok := old.(*everyValue)
		if !ok {
			e = newEvery()
			made++
		}
		e.show(all[i])
		return e
	}}
	r := start(t, 300, h, list)
	for _, i := range []int{9, 20, 3, 39, 0} {
		list.ScrollTo(i * h)
		for range 150 {
			r.step()
		}
		if list.Offset() != i*h {
			t.Fatalf("scrolled to %d, not to row %d", list.Offset(), i)
		}
		for k, change := range all[i].changes() {
			before := slices.Clone(r.s.Pixels())
			change()
			r.step()
			if slices.Equal(before, r.s.Pixels()) {
				t.Errorf("row %d: change %d isn't shown", i, k)
			}
			got := slices.Clone(r.s.Pixels())
			r.app.RepaintAll()
			r.step()
			if !slices.Equal(got, r.s.Pixels()) {
				t.Errorf("row %d: change %d is shown wrongly", i, k)
			}
		}
	}
	if made > 6 {
		t.Errorf("weak test: %d rows were made", made)
	}
	listening := 0
	for i, d := range all {
		n := d.listeners()
		if n != [5]int{} && n != [5]int{1, 2, 1, 1, 1} {
			t.Errorf("row %d has listeners %v", i, n)
		}
		listening += n[0]
	}
	if listening != made {
		t.Errorf("%d values are followed by %d rows", listening, made)
	}
	r.app.SetTheme(&tw.Dark)
	r.settle()
}

// The same outside a list, with MarkLayout.
func TestSwappedValues(t *testing.T) {
	a, b := newData(0), newData(1)
	e := newEvery()
	e.show(a)
	r := start(t, 300, 400, e)
	for range 3 {
		e.show(b)
		for _, w := range e.Children {
			w.Base().MarkLayout()
		}
		r.settle()
		if a.listeners() != [5]int{} || b.listeners() != [5]int{1, 2, 1, 1, 1} {
			t.Fatal("listeners:", a.listeners(), b.listeners())
		}
		for k, change := range b.changes()[:4] {
			before := slices.Clone(r.s.Pixels())
			change()
			r.step()
			if slices.Equal(before, r.s.Pixels()) {
				t.Errorf("change %d isn't shown", k)
			}
			got := slices.Clone(r.s.Pixels())
			r.app.RepaintAll()
			r.step()
			if !slices.Equal(got, r.s.Pixels()) {
				t.Errorf("change %d is shown wrongly", k)
			}
		}
		a, b = b, a
	}
}

func TestSnackBarTakesTaps(t *testing.T) {
	taps := 0
	b := &tw.FilledButton{Label: "Below", OnPressed: func() { taps++ }}
	s := widgettest.NewScreen(300, 400)
	app := s.Start(&tw.Align{Alignment: tw.BottomCenter, Child: b})
	s.Tap(b)
	app.ShowSnackBar("Hello")
	s.Wait(100 * time.Millisecond)
	s.TapAt(150, 354) // on both
	if taps != 1 {
		t.Error("the button under the message was tapped")
	}
	s.Wait(5 * time.Second)
	s.TapAt(150, 354)
	if taps != 2 {
		t.Error("the button can't be tapped afterwards")
	}
}

func panics(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		if got, _ := recover().(string); !strings.Contains(got, want) {
			t.Errorf("panic %q, want one with %q", got, want)
		}
	}()
	f()
}

func TestMistakesAreReported(t *testing.T) {
	list := func() tw.Widget {
		return &tw.ListView{ItemCount: 3, ItemBuilder: func(int, tw.Widget) tw.Widget { return &tw.ListTile{} }}
	}
	s := widgettest.NewScreen(300, 400)
	for _, w := range []tw.Widget{
		&tw.Column{Children: []tw.Widget{list()}},
		&tw.Row{Children: []tw.Widget{list()}},
		&tw.Column{Children: []tw.Widget{&tw.SingleChildScrollView{Child: &tw.Text{}}}},
	} {
		panics(t, "Expanded", func() { s.Start(w) })
	}
	s.Start(&tw.Column{Children: []tw.Widget{&tw.Expanded{Child: list()}}})
	panics(t, "isn't on a page", func() { (&tw.TextField{}).Focus() })
	panics(t, "isn't on the screen", func() { s.Tap(&tw.Text{}) })
}

func TestKeepFocusOnError(t *testing.T) {
	problem := tw.NewValue("")
	f := &tw.TextField{Error: problem}
	f.OnSubmitted = func(string) { problem.Set("Empty"); f.Focus() }
	s := widgettest.NewScreen(300, 500)
	app := s.Start(&tw.Scaffold{Body: f})
	s.Tap(f)
	app.Press(tw.KeyEnter)
	s.Wait(time.Second)
	app.Type("a")
	if f.Controller.Text() != "a" {
		t.Error("lost the focus")
	}
}

func TestItemAndScrollTo(t *testing.T) {
	list := &tw.ListView{ItemCount: 100, ItemExtent: 50}
	tapped := -1
	list.ItemBuilder = func(i int, _ tw.Widget) tw.Widget {
		return &tw.ListTile{Title: strconv.Itoa(i), OnTap: func() { tapped = i }}
	}
	s := widgettest.NewScreen(300, 400)
	s.Start(list)
	if list.Item(99) != nil || list.Item(-1) != nil {
		t.Error("has rows that aren't there")
	}
	list.ScrollTo(99 * 50)
	s.Wait(2 * time.Second)
	if list.Offset() != 100*50-400 {
		t.Errorf("offset %d at the end", list.Offset())
	}
	s.Tap(list.Item(97))
	if tapped != 97 {
		t.Errorf("tapped %d, want 97", tapped)
	}
}
