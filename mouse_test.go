package tinywidget_test

import (
	"math/rand"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
)

func TestMouse(t *testing.T) {
	taps := map[int]int{}
	list := testList(100, taps)
	r := start(t, 200, 330, &tw.Scaffold{Body: list})
	bare := append([]uint16(nil), r.s.Pixels()...)
	same := func() bool {
		for i, p := range r.s.Pixels() {
			if p != bare[i] {
				return false
			}
		}
		return true
	}

	r.app.MouseButton(true) // shows it in the middle, and is no click
	r.app.MouseButton(false)
	r.step()
	if same() {
		t.Error("there is no arrow")
	}
	if len(taps) != 0 {
		t.Error("the first click pressed something that nobody saw", taps)
	}
	r.app.MoveMouse(-1000, -1000)
	r.app.MoveMouse(30, 75)
	r.app.MouseButton(true) // press and release in one round
	r.app.MouseButton(false)
	r.app.MoveMouse(0, 50)
	for range 5 {
		r.step()
	}
	if len(taps) != 1 || taps[1] != 1 {
		t.Error("clicked", taps)
	}
	r.app.HideMouse()
	r.rest()
	if !same() {
		t.Error("the arrow left something behind")
	}

	// The wheel turns what is below it, as far as it goes.
	r.app.MoveMouse(0, 0)
	for range 3 {
		r.app.ScrollMouse(60)
	}
	r.rest()
	if list.Offset() != 180 {
		t.Error("the wheel scrolled to", list.Offset())
	}
	r.app.ScrollMouse(-1000)
	r.rest()
	if list.Offset() != 0 {
		t.Error("the wheel scrolled back to", list.Offset())
	}

	// A finger takes over, but not from a mouse that is pressed.
	r.app.MouseButton(true)
	r.step()
	r.finger(30, 225, true)
	r.finger(30, 225, false)
	if taps[4] != 0 {
		t.Error("two at once")
	}
	r.app.MouseButton(false)
	r.step()
	r.finger(30, 225, true)
	r.finger(30, 225, false)
	r.rest()
	if taps[4] != 1 || !same() {
		t.Error("the finger didn't take over", taps)
	}
}

// Without a touchscreen, and unplugged in the middle of a press.
func TestMouseAlone(t *testing.T) {
	n := 0
	b := &tw.FilledButton{Label: "OK", OnPressed: func() { n++ }}
	s := start(t, 200, 200, &tw.Center{Child: b})
	app := tw.NewApp(s.s, nil, &tw.Center{Child: &tw.FilledButton{Label: "OK", OnPressed: func() { n++ }}})
	now := time.Unix(0, 0)
	app.Clock = func() time.Time { now = now.Add(16 * time.Millisecond); return now }
	step := func() {
		if _, err := app.Step(); err != nil {
			t.Fatal(err)
		}
	}
	step()
	app.MoveMouse(0, 0)
	app.MouseButton(true)
	app.MouseButton(false)
	for range 4 {
		step()
	}
	if n != 1 {
		t.Errorf("pressed %d times", n)
	}
	app.MouseButton(true)
	step()
	app.HideMouse()
	step()
	step()
	app.MouseButton(true) // only brings it back
	app.MouseButton(false)
	step()
	if n > 2 {
		t.Errorf("pressed %d times", n)
	}
}

// Whatever happens, the picture is the one drawn afresh, with the arrow.
func TestMousePicture(t *testing.T) {
	list := testList(100, map[int]int{})
	field := &tw.TextField{Label: "Name"}
	r := start(t, 320, 480, &tw.Scaffold{
		AppBar: &tw.AppBar{Title: "Mouse"},
		Body:   &tw.Column{Children: []tw.Widget{field, &tw.Expanded{Child: list}}},
	})
	rnd := rand.New(rand.NewSource(1))
	for i := range 400 {
		switch rnd.Intn(8) {
		case 0:
			r.app.MouseButton(rnd.Intn(2) == 0)
		case 1:
			r.app.ScrollMouse(rnd.Intn(300) - 150)
		case 2:
			r.finger(rnd.Intn(320), rnd.Intn(480), true)
			r.finger(5, 5, false)
		case 3:
			r.app.HasKeyboard(rnd.Intn(2) == 0)
		default:
			r.app.MoveMouse(rnd.Intn(161)-80, rnd.Intn(161)-80)
		}
		r.step()
		if i%8 == 0 {
			r.app.MouseButton(false)
			r.rest()
			r.samePicture()
		}
	}
}

func TestRealKeyboard(t *testing.T) {
	field := &tw.TextField{Label: "Name"}
	r := start(t, 320, 480, &tw.Scaffold{Body: field})
	keyboard := func() bool { r.rest(); r.samePicture(); return r.app.KeyboardUp() }
	if keyboard() {
		t.Fatal("too early")
	}
	r.app.HasKeyboard(true)
	r.tapOn(field)
	if keyboard() || !r.app.Typing() {
		t.Error("the keyboard on the screen came up next to a real one")
	}
	r.app.HasKeyboard(false)
	if !keyboard() {
		t.Error("the keyboard was unplugged, and there is none on the screen")
	}
	r.app.HasKeyboard(true)
	if keyboard() {
		t.Error("the keyboard on the screen stays")
	}
	r.app.Unfocus()
	r.app.PressButton(tw.KeyEnter)
	r.app.PressButton(tw.KeyEnter)
	if !keyboard() {
		t.Error("a controller can't type")
	}
}

// rest waits long enough for everything to stop, also where it moves by less
// than a pixel in a frame.
func (r *tester) rest() {
	r.Helper()
	for range 250 { // a flick glides for up to 3 seconds
		r.step()
	}
}
