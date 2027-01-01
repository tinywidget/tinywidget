// Package input lets keyboards, mice, touchscreens and game controllers work a tinywidget
// app. This part is the same for all of them; packages usb and ble in here
// find the devices.
//
//	in := input.New()
//	app.AddInput(in)
//	go usbHost.Run(in)
//
// A keyboard types into text fields, and its arrows, Tab, Enter and Escape
// move through the app. A mouse gets an arrow on the screen. A
// touchscreen covers the whole display, and one finger counts. A controller
// moves the focus with its cross or left stick; A presses, B goes back, X
// deletes, and the shoulder buttons go to the widget before and after.
//
// A game sets OnKey and OnGamepad, or looks at Gamepad.
package input

import (
	"sync"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input/hid"
)

// Info says what a device is.
type Info struct {
	Name            string
	Kind            hid.Kind
	Vendor, Product uint16
	Bluetooth       bool
}

// Key is a key on a keyboard, by its place there: KeyA is the one that types
// "q" on a French keyboard. The numbers are those of USB.
type Key uint8

const (
	KeyA          Key = 0x04 // up to Z in the order of the alphabet
	Key1          Key = 0x1E // up to 9, then 0
	KeyEnter      Key = 0x28
	KeyEscape     Key = 0x29
	KeyBackspace  Key = 0x2A
	KeyTab        Key = 0x2B
	KeySpace      Key = 0x2C
	KeyCapsLock   Key = 0x39
	KeyF1         Key = 0x3A // up to F12
	KeyHome       Key = 0x4A
	KeyPageUp     Key = 0x4B
	KeyEnd        Key = 0x4D
	KeyPageDown   Key = 0x4E
	KeyRight      Key = 0x4F
	KeyLeft       Key = 0x50
	KeyDown       Key = 0x51
	KeyUp         Key = 0x52
	KeyPadEnter   Key = 0x58
	KeyCtrl       Key = 0xE0
	KeyShift      Key = 0xE1
	KeyAlt        Key = 0xE2
	KeyMeta       Key = 0xE3 // the Windows or Command key
	KeyRightCtrl  Key = 0xE4
	KeyRightShift Key = 0xE5
	KeyAltGr      Key = 0xE6
	KeyRightMeta  Key = 0xE7
)

// Devices is what is connected. Its fields have to be set before AddInput.
// The functions among them are called on the app's goroutine.
type Devices struct {
	Layout     *Layout // of the keyboards; US if nil
	MouseSpeed float32 // pixels for a step of the mouse; 1 if 0
	WheelStep  int     // pixels for a notch of the wheel; a row of a list if 0

	// TouchTurns turns what touchscreens say, by so many quarters clockwise, for
	// one that doesn't stand like the picture. -1 is a quarter to the left.
	TouchTurns int

	// OnChange is called when a device came or went.
	OnChange func()
	// OnKey sees every key first. If it returns true, the key does nothing
	// else. A held key isn't repeated here.
	OnKey func(k Key, down bool) bool
	// OnGamepad gets every change of a controller. If it returns true, the
	// controller doesn't move the focus.
	OnGamepad func(g *Gamepad) bool

	mu      sync.Mutex
	list    []*Device
	events  []event
	changed bool
	version int

	spare      []event
	keys       keyRepeat
	fx, fy, fw float32 // of a pixel, to move later
	caps       bool
}

// New returns an empty Devices.
func New() *Devices { return &Devices{} }

type eventKind uint8

const (
	eventKey   eventKind = iota // a: key, b: 1 if down
	eventMove                   // a, b: x and y
	eventWheel                  // a: notches, up if positive
	eventMouse                  // a: button from 0, b: 1 if down
	eventPad                    // pad
	eventTouch                  // a, b: x and y in 1/65536 of the screen, down
	eventGone
)

type event struct {
	dev  *Device
	kind eventKind
	a, b int
	down bool
	pad  Gamepad
}

// Device is one that is connected. A driver gets it from Connect and tells it
// what happens, from any goroutine.
type Device struct {
	Info
	in   *Devices
	hid  *hid.Map
	pads *mapping

	// What the driver's goroutine knows.
	pressed [8]uint32 // a bit for each key
	next    [8]uint32
	buttons uint32
	pad     Gamepad
	touch   touch

	// What the app's goroutine knows.
	held       [8]uint32
	mouse      uint32
	stick      padKeys
	typed      bool  // one has typed on it
	wantLights uint8 // guarded by in.mu
	gone       bool  // guarded by in.mu
}

// Connect adds a device. m is what its descriptor says, or nil if the driver
// calls Keys, Mouse and Pad instead of Report.
func (in *Devices) Connect(i Info, m *hid.Map) *Device {
	d := &Device{Info: i, in: in, hid: m}
	if m != nil {
		d.Kind = m.Kind
		d.pads = mappingFor(&d.Info, m)
	}
	d.pad.Name, d.pad.Vendor, d.pad.Product = i.Name, i.Vendor, i.Product
	in.mu.Lock()
	in.list = append(in.list, d)
	in.changed = true
	in.mu.Unlock()
	return d
}

// Close is called when the device is gone. It lets go of everything.
func (d *Device) Close() {
	d.in.mu.Lock()
	defer d.in.mu.Unlock()
	if d.gone {
		return
	}
	d.gone = true
	for i, o := range d.in.list {
		if o == d {
			d.in.list = append(d.in.list[:i:i], d.in.list[i+1:]...)
			break
		}
	}
	d.in.events = append(d.in.events, event{dev: d, kind: eventGone})
	d.in.changed = true
}

// List returns what is connected.
func (in *Devices) List() []Info {
	in.mu.Lock()
	defer in.mu.Unlock()
	list := make([]Info, len(in.list))
	for i, d := range in.list {
		list[i] = d.Info
	}
	return list
}

// Gamepad returns the state of controller i, counted from 0 in the order in
// which they were connected. ok is false if there aren't so many.
func (in *Devices) Gamepad(i int) (g Gamepad, ok bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, d := range in.list {
		if d.Kind&hid.IsGamepad != 0 {
			if i == 0 {
				return d.pad, true
			}
			i--
		}
	}
	return g, false
}

// Lights is what a keyboard's lights should show: bit 0 is Num Lock, bit 1
// Caps Lock. Its driver looks from time to time.
func (d *Device) Lights() uint8 {
	d.in.mu.Lock()
	defer d.in.mu.Unlock()
	return d.wantLights
}

// maxEvents is how much can wait for the app. After that, only what has to
// arrive still gets in: keys and buttons that are let go.
const maxEvents = 200

// add queues an event. The caller holds in.mu.
func (in *Devices) add(e event, needed bool) {
	n := len(in.events)
	if n > 0 {
		last := &in.events[n-1]
		if last.dev == e.dev && last.kind == e.kind {
			switch {
			case e.kind == eventTouch && last.down && e.down && n > 1 && in.events[n-2].kind == eventTouch && in.events[n-2].down:
				last.a, last.b = e.a, e.b // only where it went, not where it began
				return
			case e.kind == eventMove || e.kind == eventWheel:
				last.a += e.a
				last.b += e.b
				return
			case e.kind == eventPad && last.pad.Buttons == e.pad.Buttons && last.pad.pushed() == e.pad.pushed():
				last.pad = e.pad
				return
			}
		}
	}
	if n < maxEvents || needed {
		in.events = append(in.events, e)
	}
}

// Report takes a report from the device, with its ID first if it has any.
func (d *Device) Report(b []byte) {
	if d.hid == nil || len(b) == 0 {
		return
	}
	id := uint8(0)
	if d.hid.IDs {
		id, b = b[0], b[1:]
	}
	d.report(id, b)
}

// ReportID is Report for a transport that sends the ID by itself.
func (d *Device) ReportID(id uint8, b []byte) {
	if d.hid != nil {
		d.report(id, b)
	}
}

func (d *Device) report(id uint8, b []byte) {
	var dx, dy, wheel int
	var keys, mouse, pad, error bool
	clear(d.next[:])
	buttons := d.buttons
	g := d.pad
	var t touchReport
	for i := range d.hid.Fields {
		f := &d.hid.Fields[i]
		if f.Report != id {
			continue
		}
		page := f.First >> 16
		switch {
		case page == hid.PageKeyboard:
			keys = true
			for j := range f.Count {
				v, ok := f.Value(b, j)
				if !ok || v == 0 && !f.Array {
					continue
				}
				u := f.Usage(j, v) & 0xFFFF
				if u >= 1 && u <= 3 { // too many keys at once to tell which
					error = true
				} else if u > 3 && u < 256 {
					d.next[u/32] |= 1 << (u % 32)
				}
			}
		case f.App == hid.Mouse && page == hid.PageButton:
			mouse = true
			for j := range min(f.Count, 32) {
				v, _ := f.Value(b, j)
				if n := f.Usage(j, v) & 0xFFFF; n >= 1 && n <= 32 && !f.Array {
					buttons &^= 1 << (n - 1)
					if v != 0 {
						buttons |= 1 << (n - 1)
					}
				}
			}
		case f.App == hid.Mouse && f.Relative:
			v, _ := f.Value(b, 0)
			switch f.First {
			case hid.X:
				mouse, dx = true, dx+int(v)
			case hid.Y:
				mouse, dy = true, dy+int(v)
			case hid.Wheel:
				mouse, wheel = true, wheel+int(v)
			}
		case f.App == hid.TouchScreen:
			t.field(f, b)
		case d.pads != nil && (f.App == hid.Gamepad || f.App == hid.Joystick):
			pad = true
			for j := range f.Count {
				if v, ok := f.Value(b, j); ok {
					d.pads.value(&g, f, f.Usage(j, v), v)
				}
			}
		}
	}
	if keys && !error {
		d.setKeys()
	}
	if mouse {
		d.Mouse(buttons, dx, dy, wheel)
	}
	if pad {
		d.pads.end(&g)
		d.Pad(g)
	}
	if t.n[fieldTip] > 0 {
		d.fingers(&t)
	}
}

// Keys says which keys are down, for a driver without a hid.Map. mods has a
// bit for each from KeyCtrl to KeyRightMeta.
func (d *Device) Keys(mods uint8, keys []Key) {
	clear(d.next[:])
	d.next[7] = uint32(mods)
	for _, k := range keys {
		if k > 3 {
			d.next[k/32] |= 1 << (k % 32)
		}
	}
	d.setKeys()
}

// setKeys queues what is different in next. The modifiers come first when
// they are pressed, and last when they are let go.
func (d *Device) setKeys() {
	if d.next == d.pressed {
		return
	}
	in := d.in
	in.mu.Lock()
	defer in.mu.Unlock()
	if d.gone {
		return
	}
	for i := range d.next {
		for off := d.pressed[i] &^ d.next[i]; off != 0; off &= off - 1 {
			in.add(event{dev: d, kind: eventKey, a: 32*i + lowest(off)}, true)
		}
	}
	for j := range d.next {
		i := (j + 7) % 8 // where the modifiers are
		for on := d.next[i] &^ d.pressed[i]; on != 0; on &= on - 1 {
			in.add(event{dev: d, kind: eventKey, a: 32*i + lowest(on), b: 1}, false)
		}
	}
	d.pressed = d.next
}

func lowest(v uint32) (n int) {
	for v&1 == 0 {
		v >>= 1
		n++
	}
	return n
}

// Mouse says which buttons are down, the main one in bit 0, and how far the
// mouse and its wheel moved: right, down, and away from the user.
func (d *Device) Mouse(buttons uint32, dx, dy, wheel int) {
	in := d.in
	in.mu.Lock()
	defer in.mu.Unlock()
	if d.gone {
		return
	}
	if dx != 0 || dy != 0 {
		in.add(event{dev: d, kind: eventMove, a: dx, b: dy}, false)
	}
	for diff := buttons ^ d.buttons; diff != 0; diff &= diff - 1 {
		n := lowest(diff)
		down := int(buttons >> n & 1)
		in.add(event{dev: d, kind: eventMouse, a: n, b: down}, down == 0)
	}
	d.buttons = buttons
	if wheel != 0 {
		in.add(event{dev: d, kind: eventWheel, a: wheel}, false)
	}
}

// Pad gives the state of a controller.
func (d *Device) Pad(g Gamepad) {
	in := d.in
	g.Name, g.Vendor, g.Product = d.Name, d.Vendor, d.Product
	in.mu.Lock()
	defer in.mu.Unlock()
	if d.gone || g == d.pad {
		return
	}
	needed := d.pad.Buttons&^g.Buttons != 0 || d.pad.pushed() != g.pushed()
	d.pad = g
	in.add(event{dev: d, kind: eventPad, pad: g}, needed)
}

// Poll implements tinywidget.Input.
func (in *Devices) Poll(a *tw.App, now time.Time) {
	in.mu.Lock()
	events, changed := in.events, in.changed
	in.events, in.spare, in.changed = in.spare[:0], nil, false
	in.mu.Unlock()
	for i := range events {
		in.handle(a, &events[i], now)
		events[i] = event{} // don't keep the device
	}
	in.spare = events
	in.keys.tick(in, a, now)
	in.mu.Lock()
	list := in.list
	in.mu.Unlock()
	for _, d := range list {
		d.stick.tick(a, now)
	}
	if changed && in.OnChange != nil {
		in.OnChange()
	}
}

func (in *Devices) handle(a *tw.App, e *event, now time.Time) {
	d := e.dev
	switch e.kind {
	case eventKey:
		in.key(a, d, Key(e.a), e.b != 0, now)
	case eventMove:
		speed := in.MouseSpeed
		if speed == 0 {
			speed = 1
		}
		in.fx += float32(e.a) * speed
		in.fy += float32(e.b) * speed
		x, y := int(in.fx), int(in.fy)
		in.fx -= float32(x)
		in.fy -= float32(y)
		a.MoveMouse(x, y)
	case eventWheel:
		step := in.WheelStep
		if step == 0 {
			step = a.Theme().TileHeight
		}
		a.ScrollMouse(-e.a * step)
	case eventMouse:
		bit := uint32(1) << e.a
		if e.b != 0 {
			d.mouse |= bit
		} else {
			d.mouse &^= bit
		}
		switch {
		case e.a == 0:
			a.MouseButton(e.b != 0)
		case e.a == 3 && e.b != 0: // the one for going back
			a.Press(tw.KeyEscape)
		}
	case eventPad:
		in.gamepad(a, d, &e.pad, now)
	case eventTouch:
		x, y := in.turn(e.a, e.b)
		a.Touch(x, y, e.down)
	case eventGone:
		in.release(a, d, now)
	}
}

// release lets go of what d still holds, and puts away what only it needed.
func (in *Devices) release(a *tw.App, d *Device, now time.Time) {
	for i := range d.held {
		for held := d.held[i]; held != 0; held &= held - 1 {
			in.key(a, d, Key(32*i+lowest(held)), false, now)
		}
	}
	if d.mouse&1 != 0 {
		a.MouseButton(false)
	}
	if d.touch.down {
		x, y := in.turn(d.touch.x, d.touch.y)
		a.Touch(x, y, false)
	}
	if d.Kind&hid.IsGamepad != 0 {
		in.gamepad(a, d, &Gamepad{Name: d.Name, Vendor: d.Vendor, Product: d.Product}, now)
	}
	mouse, keyboard := false, false
	in.mu.Lock()
	for _, o := range in.list {
		mouse = mouse || o.Kind&hid.IsMouse != 0
		keyboard = keyboard || o.typed
	}
	in.mu.Unlock()
	if !mouse {
		a.HideMouse()
	}
	if d.typed && !keyboard {
		a.HasKeyboard(false)
	}
}
