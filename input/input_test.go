package input

import (
	"encoding/hex"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input/hid"
	"github.com/tinywidget/tinywidget/widgettest"
)

const (
	keyboard = "05010906a101050719e029e71500250175019508810295017508810195037501050819012903910295017505910195067508150026ff00050719002aff008100c0"
	mouse    = "05010902a1010901a1000509190129031500250195037501810295017505810305010930093109381581257f750895038106c0c0"
	// A DualShock 4: sticks, cross, 14 buttons, a counter, triggers.
	sony = "05010905a10185010930093109320935150026ff007508950481020939150025073500463b016514750495018142650005091901290e150025017501950e81020600ff0920750695011500257f810205010933093415002 6ff00750895028102c0"
	// An Xbox controller over Bluetooth.
	xbox = "05010905a101850109" + "01a10009300931150027ffff0000950275108102c0" + "0901a10009320935150027ffff0000950275108102c0" +
		"050209c5150026ff039501750a810215002500750695018103" + "050209c4150026ff039501750a810215002500750695018103" +
		"0501093915012508350046" + "3b0166140075049501814275049501150025003500450065008103" +
		"05091901290f150025017501950f810215002500750195018103c0"
)

func parse(t *testing.T, s string) *hid.Map {
	t.Helper()
	clean := ""
	for _, c := range s {
		if c != ' ' {
			clean += string(c)
		}
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		t.Fatal(err)
	}
	m, err := hid.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

type tester struct {
	*testing.T
	in    *Devices
	s     *widgettest.Screen
	app   *tw.App
	field *tw.TextField
	ok    int
	back  int
}

func start(t *testing.T) *tester {
	r := &tester{T: t, in: New(), s: widgettest.NewScreen(480, 800), field: &tw.TextField{Label: "Name"}}
	list := &tw.ListView{ItemCount: 50, ItemBuilder: func(int, tw.Widget) tw.Widget { return &tw.ListTile{Title: "Row"} }}
	r.app = r.s.Start(&tw.Scaffold{Body: &tw.Column{Children: []tw.Widget{
		r.field, &tw.FilledButton{Label: "OK", OnPressed: func() { r.ok++ }}, &tw.Expanded{Child: list},
	}}})
	r.app.AddInput(r.in)
	return r
}

func (r *tester) step() { r.s.Wait(16 * time.Millisecond) }

func (r *tester) text(want string) {
	r.Helper()
	r.step()
	if got := r.field.Controller.Text(); got != want {
		r.Errorf("typed %q, not %q", got, want)
	}
	r.field.Controller.SetText("")
}

func TestTyping(t *testing.T) {
	r := start(t)
	d := r.in.Connect(Info{Name: "Dell"}, parse(t, keyboard))
	r.field.Focus()
	keys := func(mods byte, ks ...byte) {
		b := [8]byte{0: mods}
		copy(b[2:], ks)
		d.Report(b[:])
	}
	// Faster than the app looks, with the next key down before the last is up.
	keys(2, 0x0B)       // H
	keys(0, 0x0B, 0x08) // e
	keys(0, 0x08)
	keys(0, 0x08, 0x1C) // y
	keys(0)
	keys(2, 0x1E) // !
	keys(0)
	keys(0, 0x64)
	keys(0, 0x59, 0x63)
	keys(0)
	r.text("Hey!\\1.")

	keys(0, 1, 1, 1, 1, 1, 1) // too many keys at once
	r.text("")
	keys(0, 0x39) // Caps Lock
	keys(0)
	keys(0, 4)
	keys(2, 5)
	keys(0, 0x1E)
	keys(0)
	r.text("Ab1")
	if d.Lights() != 2 {
		t.Error("lights", d.Lights())
	}
	keys(0, 0x39)
	keys(0)
	keys(1, 6) // Ctrl+C
	keys(0)
	r.text("")

	// Held, it repeats, until it is let go or unplugged.
	keys(0, 7)
	r.s.Wait(900 * time.Millisecond)
	if n := len(r.field.Controller.Text()); n < 9 || n > 12 {
		t.Errorf("a held key typed %d times", n)
	}
	d.Close()
	r.step()
	r.field.Controller.SetText("")
	r.s.Wait(time.Second)
	r.text("")
	d.Report([]byte{0, 0, 4, 0, 0, 0, 0, 0})
	r.text("")
	if len(r.in.List()) != 0 {
		t.Error(r.in.List())
	}
}

// Every printable ASCII character has a key.
func TestLayouts(t *testing.T) {
	for name, l := range map[string]*Layout{"US": &US, "UK": &UK} {
		for c := '!'; c <= '~'; c++ {
			found := false
			for k := KeyA; k <= nonUS; k++ {
				found = found || l.char(k, false, false) == c || l.char(k, true, false) == c
			}
			if !found {
				t.Errorf("%s has no key for %c", name, c)
			}
		}
	}
	if UK.char(0x21, false, true) != '€' || UK.char(0x20, true, false) != '£' {
		t.Error("the UK's own characters")
	}
}

func TestMouse(t *testing.T) {
	r := start(t)
	d := r.in.Connect(Info{}, parse(t, mouse))
	if d.Kind != hid.IsMouse {
		t.Fatal(d.Kind)
	}
	b := r.app.OnScreen(r.field)
	r.in.MouseSpeed = 0.5
	at := func(x, y int) { // from the corner, in steps of a report
		for range 20 {
			d.Report([]byte{0, 0x81, 0x81, 0})
		}
		r.step()
		for x, y = 2*x, 2*y; x > 0 || y > 0; {
			dx, dy := min(x, 127), min(y, 127)
			d.Report([]byte{0, byte(dx), byte(dy), 0})
			x, y = x-dx, y-dy
		}
	}
	at(b.X0+40, b.Y1+20) // the button is below the field
	for _, e := range []byte{1, 0} {
		d.Report([]byte{e, 0, 0, 0})
	}
	r.s.Wait(100 * time.Millisecond)
	if r.ok != 0 { // it is in the middle, not at the left
		t.Fatal("hit the button by accident")
	}
	at(240, b.Y1+20)
	for _, e := range []byte{1, 0} {
		d.Report([]byte{e, 0, 0, 0})
	}
	r.s.Wait(100 * time.Millisecond)
	if r.ok != 1 {
		t.Errorf("clicked %d times", r.ok)
	}
}

func TestSony(t *testing.T) {
	r := start(t)
	d := r.in.Connect(Info{Name: "Wireless Controller", Vendor: 0x054C, Product: 0x09CC}, parse(t, sony))
	rest := []byte{1, 0x80, 0x7F, 0x80, 0x80, 0x08, 0, 0, 0, 0}
	press := func(at int, v byte) Gamepad {
		b := append([]byte(nil), rest...)
		b[at] = v
		d.Report(b)
		g, ok := r.in.Gamepad(0)
		if !ok {
			t.Fatal("no controller")
		}
		return g
	}
	if g := press(1, 0x80); g.Buttons != 0 || g.LX != 0 || g.LY != 0 {
		t.Errorf("at rest: %+v", g)
	}
	for _, c := range []struct {
		at   int
		v    byte
		want Buttons
	}{
		{5, 0x18, X}, {5, 0x28, A}, {5, 0x48, B}, {5, 0x88, Y}, {5, 0x00, Up}, {5, 0x03, Down | Right}, {5, 0x06, Left},
		{6, 0x01, LB}, {6, 0x20, Start}, {6, 0x40, LS}, {7, 0x01, Home}, {8, 0xFF, LT}, {9, 0xFF, RT},
	} {
		if g := press(c.at, c.v); g.Buttons != c.want {
			t.Errorf("byte %d %#x: %b, not %b", c.at, c.v, g.Buttons, c.want)
		}
	}
	if g := press(1, 0xFF); g.LX != 32767 {
		t.Error(g.LX)
	}
	if g := press(4, 0); g.RY != -32767 {
		t.Error(g.RY)
	}
	if g := press(8, 100); g.LTrigger != 100 || g.Buttons != 0 {
		t.Error(g)
	}
}

func TestXbox(t *testing.T) {
	r := start(t)
	d := r.in.Connect(Info{Name: "Xbox Wireless Controller", Vendor: 0x045E, Product: 0x0B13}, parse(t, xbox))
	b := []byte{1, 0xFF, 0xFF, 0, 0, 0, 0x80, 0, 0x80, 0xFF, 3, 0, 2, 3, 0x11, 0x08}
	d.Report(b)
	g, _ := r.in.Gamepad(0)
	want := Gamepad{Name: "Xbox Wireless Controller", Vendor: 0x045E, Product: 0x0B13, Buttons: LT | RT | Right | A | Y | Start,
		LX: 32767, LY: -32767, LTrigger: 255, RTrigger: 127}
	if g.RX != 0 || g.RY != 0 {
		t.Error("the right stick isn't in the middle", g.RX, g.RY)
	}
	want.Buttons &^= RT // not quite halfway
	if g != want {
		t.Errorf("%+v\n%+v", g, want)
	}
}

func TestGamepadMovesFocus(t *testing.T) {
	r := start(t)
	d := r.in.Connect(Info{Kind: hid.IsGamepad}, nil)
	tap := func(b Buttons) {
		d.Pad(Gamepad{Buttons: b})
		d.Pad(Gamepad{})
		r.step()
	}
	tap(RB)
	if !r.field.HasFocus() {
		t.Fatal("the first press doesn't go to the first widget")
	}
	d.Pad(Gamepad{LY: 30000})
	d.Pad(Gamepad{LY: 15000}) // still held
	d.Pad(Gamepad{LY: 30000})
	d.Pad(Gamepad{})
	r.step()
	tap(A)
	if r.ok != 1 {
		t.Errorf("pressed %d times", r.ok)
	}
	r.in.OnGamepad = func(g *Gamepad) bool { return true }
	d.Pad(Gamepad{Buttons: A})
	r.step()
	r.in.OnGamepad = nil
	d.Pad(Gamepad{Buttons: A, LX: 5})
	r.step()
	if r.ok != 1 {
		t.Error("a button that the game got pressed something later")
	}
	d.Pad(Gamepad{})
	tap(A)
	if r.ok != 2 {
		t.Errorf("pressed %d times", r.ok)
	}
	// It repeats while it is held, and not after it is unplugged.
	d.Pad(Gamepad{Buttons: Down})
	r.s.Wait(1500 * time.Millisecond)
	d.Close()
	r.step()
	r.s.Wait(3 * time.Second)
	at := r.s.Shown
	r.s.Wait(time.Second)
	if r.s.Shown > at+2 { // the cursor of the field may blink
		t.Error("it goes on by itself", at, r.s.Shown)
	}
}

// What is let go always arrives, also if the app hangs for a while.
func TestFlood(t *testing.T) {
	r := start(t)
	d := r.in.Connect(Info{}, nil)
	r.field.Focus()
	for i := range 5000 {
		d.Keys(0, []Key{KeyA + Key(i%20)})
		d.Mouse(uint32(i%2), 1, 1, 0)
	}
	d.Mouse(0, 0, 0, 0)
	d.Keys(0, nil)
	r.step()
	for i, h := range d.held {
		if h != 0 {
			t.Error("still held", i, h)
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		d.Mouse(0, 1, 1, 0)
		d.Keys(0, []Key{KeyA})
		d.Keys(0, nil)
		r.in.Poll(r.app, time.Time{})
	}); n > 20 {
		t.Error("allocates", n)
	}
}
