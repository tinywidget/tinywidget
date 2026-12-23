package tinywidget_test

import (
	"slices"
	"strconv"
	"testing"

	tw "github.com/tinywidget/tinywidget"
)

func TestListen(t *testing.T) {
	v := tw.NewValue(0)
	var heard []string
	stopA := v.Listen(func() { heard = append(heard, "a"+strconv.Itoa(v.Get())) })
	var stopB func()
	stopB = v.Listen(func() {
		heard = append(heard, "b"+strconv.Itoa(v.Get()))
		stopB() // while v is telling its listeners
	})
	v.Set(1)
	v.Set(1) // no change
	v.Set(2)
	stopA()
	stopA() // twice does no harm
	v.Set(3)
	if want := []string{"a1", "b1", "a2"}; !slices.Equal(heard, want) {
		t.Errorf("heard %v, want %v", heard, want)
	}
	if v.Listeners() != 0 {
		t.Errorf("%d listeners left", v.Listeners())
	}
}

func TestMap(t *testing.T) {
	n := tw.NewValue(1)
	double := tw.Map(n, func(i int) int { return 2 * i })
	text := tw.Map(double, strconv.Itoa)
	n.Set(2)
	if got := text.Get(); got != "4" {
		t.Errorf("without a listener: %s", got)
	}
	n.Set(3)
	told := ""
	stop := text.Listen(func() { told = text.Get() })
	if got := text.Get(); got != "6" {
		t.Errorf("with a new listener: %s", got)
	}
	n.Set(4)
	if told != "8" || n.Listeners() != 1 {
		t.Errorf("told %q, %d listeners", told, n.Listeners())
	}
	stop()
	if n.Listeners() != 0 || double.Listeners() != 0 {
		t.Error("still listens to its source")
	}
	n.Set(5)
	if got := text.Get(); got != "10" || told != "8" {
		t.Errorf("after stop: %s, told %q", got, told)
	}
	// The last listener leaves while it is told.
	stop = text.Listen(func() { stop() })
	n.Set(6)
	if n.Listeners() != 0 || text.Get() != "12" {
		t.Error("left during a Set:", n.Listeners(), text.Get())
	}
}

// TestMapOnPages opens a page again and again that shows a value of the page
// below. Nothing of it may stay behind.
func TestMapOnPages(t *testing.T) {
	n := tw.NewValue(1)
	r := start(t, 320, 480, &tw.Text{Value: tw.Map(n, strconv.Itoa)})
	for range 3 {
		page := &tw.Text{Value: tw.Map(n, strconv.Itoa)}
		r.app.Push(page)
		r.settle()
		n.Set(n.Get() + 1)
		if got := page.Value.Get(); got != strconv.Itoa(n.Get()) {
			t.Errorf("the page shows %s for %d", got, n.Get())
		}
		r.app.Pop()
		r.settle()
	}
	if n.Listeners() != 1 {
		t.Errorf("%d listeners, want 1", n.Listeners())
	}
}

func TestOwnValues(t *testing.T) {
	box, sw := &tw.Checkbox{}, &tw.Switch{}
	r := start(t, 320, 480, &tw.Center{Child: &tw.Column{Children: []tw.Widget{box, sw}}})
	r.tapOn(box)
	r.tapOn(sw)
	if !box.Value.Get() || !sw.Value.Get() {
		t.Error("a tap did nothing")
	}
}
