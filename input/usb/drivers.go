package usb

import (
	"time"

	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/hid"
)

// startDrivers starts a driver for each interface that has one.
func (d *device) startDrivers() error {
	for i := range d.interfaces {
		f := &d.interfaces[i]
		in, out := f.find(true), f.find(false)
		if f.alternate != 0 || in == nil {
			continue
		}
		u := &use{in: in, buf: make([]byte, in.maxPacket)}
		var err error
		switch {
		case f.class == 0xFF && f.subClass == 0x5D && f.protocol == 1:
			err = d.startXbox360(u, out)
		case f.class == 0xFF && f.subClass == 0x47 && f.protocol == 0xD0 && f.number == 0 && out != nil:
			err = d.startXboxOne(u, out)
		case f.class == 3 && d.vendor == 0x057E && d.product == 0x2009 && out != nil:
			err = d.startSwitch(u, out)
		case f.class == 3:
			err = d.startHID(u, f)
		}
		if err != nil {
			return err
		}
		if u.driver != nil {
			d.uses = append(d.uses, u)
		}
	}
	return nil
}

func (d *device) connect(name string, kind hid.Kind, m *hid.Map) *input.Device {
	if d.name != "" {
		name = d.name
	}
	return d.h.in.Connect(input.Info{Name: name, Kind: kind, Vendor: d.vendor, Product: d.product}, m)
}

// hidDriver is for everything that describes its reports itself.
type hidDriver struct {
	number uint16 // of the interface
	m      *hid.Map
	lights uint8 // as they are
}

// The descriptors of the two kinds of devices that also work without one, for
// those that don't give theirs.
var (
	bootKeyboard = []byte{5, 1, 9, 6, 0xA1, 1, 5, 7, 0x19, 0xE0, 0x29, 0xE7, 0x15, 0, 0x25, 1, 0x75, 1, 0x95, 8, 0x81, 2,
		0x95, 1, 0x75, 8, 0x81, 1, 0x95, 5, 0x75, 1, 5, 8, 0x19, 1, 0x29, 5, 0x91, 2, 0x95, 1, 0x75, 3, 0x91, 1,
		0x95, 6, 0x75, 8, 0x15, 0, 0x26, 0xFF, 0, 5, 7, 0x19, 0, 0x2A, 0xFF, 0, 0x81, 0, 0xC0}
	bootMouse = []byte{5, 1, 9, 2, 0xA1, 1, 5, 9, 0x19, 1, 0x29, 3, 0x15, 0, 0x25, 1, 0x95, 8, 0x75, 1, 0x81, 2,
		5, 1, 9, 0x30, 9, 0x31, 0x15, 0x81, 0x25, 0x7F, 0x75, 8, 0x95, 2, 0x81, 6, 0xC0}
)

func (d *device) startHID(u *use, f *iface) error {
	n := uint16(f.number)
	var m *hid.Map
	if f.reportLen > 0 && f.reportLen <= 4096 {
		b := make([]byte, f.reportLen)
		if got, err := d.controlIn(0x81, 6, 0x22<<8, n, b); err == nil {
			m, _ = hid.Parse(b[:got])
		}
	}
	boot := f.subClass == 1
	if m == nil {
		if !boot || f.protocol != 1 && f.protocol != 2 {
			return nil
		}
		b := bootKeyboard
		if f.protocol == 2 {
			b = bootMouse
		}
		m, _ = hid.Parse(b)
		if err := d.request(0x21, 0x0B, 0, n); err != nil {
			return err
		}
	} else if boot {
		// The one in the descriptor is what a device starts with, but some
		// remember what the last computer wanted. Not all know the request.
		d.request(0x21, 0x0B, 1, n)
	}
	if m.Kind == 0 {
		return nil // volume keys and the like
	}
	d.request(0x21, 0x0A, 0, n) // only report changes; many mice refuse that
	// A report can take several packets.
	if packets := (m.Size + u.in.maxPacket - 1) / u.in.maxPacket; packets > 1 && packets <= 8 {
		u.buf = make([]byte, packets*u.in.maxPacket)
	}
	u.driver = &hidDriver{number: n, m: m}
	u.out = d.connect("USB device", 0, m)
	return nil
}

func (h *hidDriver) report(d *device, u *use, b []byte) error {
	u.out.Report(b)
	return nil
}

func (h *hidDriver) tick(d *device, u *use) error {
	want := u.out.Lights()
	if !h.m.LED || want == h.lights {
		return nil
	}
	h.lights = want // also if it fails; it isn't worth trying again and again
	b := []byte{h.m.LEDs, want}
	if h.m.LEDs == 0 {
		b = b[1:]
	}
	d.controlOut(0x21, 9, 2<<8|uint16(h.m.LEDs), h.number, b)
	return nil
}

// xbox360 is for the controllers of the Xbox 360, and the many for PCs that
// work like them.
type xbox360 struct{}

func (d *device) startXbox360(u *use, out *endpoint) error {
	// Linux asks for this too, because some that others make need it to start.
	// The answer doesn't matter, and some give none.
	d.tryControl([]byte{0xC1, 1, 0, 1, 0, 0, 20, 0}, true, make([]byte, 20))
	if out != nil {
		d.send(out, []byte{1, 3, 6}) // the light of player 1, instead of blinking
	}
	u.driver = xbox360{}
	u.out = d.connect("Xbox 360 controller", hid.IsGamepad, nil)
	return nil
}

func (xbox360) tick(*device, *use) error { return nil }

func (xbox360) report(_ *device, u *use, b []byte) error {
	if len(b) < 14 || b[0] != 0 || b[1] < 14 {
		return nil // about the lights
	}
	g := input.Gamepad{LTrigger: b[4], RTrigger: b[5]}
	g.Buttons = pick(uint32(le16(b[2:])), [16]input.Buttons{input.Up, input.Down, input.Left, input.Right,
		input.Start, input.Back, input.LS, input.RS, input.LB, input.RB, input.Home, 0, input.A, input.B, input.X, input.Y})
	sticks(&g, b[6:])
	u.out.Pad(triggers(g))
	return nil
}

// pick returns the buttons for the bits that are set.
func pick(bits uint32, of [16]input.Buttons) (b input.Buttons) {
	for i, o := range of {
		if bits>>i&1 != 0 {
			b |= o
		}
	}
	return b
}

// sticks reads the four values of an Xbox controller, where up is positive.
func sticks(g *input.Gamepad, b []byte) {
	v := func(i int) int16 { return max(int16(le16(b[i:])), -32767) }
	g.LX, g.LY, g.RX, g.RY = v(0), -v(2), v(4), -v(6)
}

func triggers(g input.Gamepad) input.Gamepad {
	if g.LTrigger >= 128 {
		g.Buttons |= input.LT
	}
	if g.RTrigger >= 128 {
		g.Buttons |= input.RT
	}
	return g
}

// xboxOne is for the controllers of the Xbox One and later. What to send them
// is known from Linux's xpad driver.
type xboxOne struct {
	out  *endpoint
	seq  uint8
	last input.Gamepad
	home input.Buttons
}

func (d *device) startXboxOne(u *use, out *endpoint) error {
	x := &xboxOne{out: out}
	// Turn on, for two of Microsoft's also in a second way; then the light, and
	// for some made by others the end of a check.
	if err := x.send(d, 0x05, 0x20, 0x00); err != nil {
		return err
	}
	if d.vendor == 0x045E && (d.product == 0x02EA || d.product == 0x0B00) {
		x.seq++
		d.send(out, []byte{0x05, 0x20, x.seq, 0x0F, 0x06}) // as it is, with that length
	}
	x.send(d, 0x0A, 0x20, 0x00, 0x01, 0x14)
	x.send(d, 0x06, 0x20, 0x01, 0x00)
	if d.vendor == 0x24C6 { // PowerA's want to have shaken once
		x.send(d, 0x09, 0x00, 0, 15, 0, 0, 0x1D, 0x1D, 0xFF, 0, 0)
		x.send(d, 0x09, 0x00, 0, 15, 0, 0, 0, 0, 0, 0, 0)
	}
	u.driver = x
	u.out = d.connect("Xbox controller", hid.IsGamepad, nil)
	return nil
}

func (x *xboxOne) send(d *device, command, flags uint8, data ...byte) error {
	x.seq++
	if x.seq == 0 {
		x.seq = 1
	}
	return d.send(x.out, append([]byte{command, flags, x.seq, byte(len(data))}, data...))
}

func (*xboxOne) tick(*device, *use) error { return nil }

func (x *xboxOne) report(d *device, u *use, b []byte) error {
	switch {
	case len(b) >= 18 && b[0] == 0x20:
		g := input.Gamepad{LTrigger: uint8(min(le16(b[6:])/4, 255)), RTrigger: uint8(min(le16(b[8:])/4, 255))}
		g.Buttons = pick(uint32(le16(b[4:])), [16]input.Buttons{0, 0, input.Start, input.Back, input.A, input.B, input.X, input.Y,
			input.Up, input.Down, input.Left, input.Right, input.LB, input.RB, input.LS, input.RS})
		sticks(&g, b[10:])
		x.last = triggers(g)
	case len(b) >= 5 && b[0] == 0x07: // the button with the logo
		x.home = 0
		if b[4]&1 != 0 {
			x.home = input.Home
		}
		if b[1]&0x10 != 0 { // it repeats this until it gets an answer
			ack := []byte{0x01, 0x20, b[2], 0x09, 0, 0x07, 0x20, 0x02, 0, 0, 0, 0, 0}
			if err := d.send(x.out, ack); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	g := x.last
	g.Buttons |= x.home
	u.out.Pad(g)
	return nil
}

// switchPro is for the Nintendo Switch Pro controller. It starts to talk only
// after a greeting.
type switchPro struct {
	out   *endpoint
	seq   uint8
	heard time.Time // the last report
	asked time.Time
}

func (d *device) startSwitch(u *use, out *endpoint) error {
	s := &switchPro{out: out}
	u.driver = s
	u.out = d.connect("Pro Controller", hid.IsGamepad, nil)
	return s.greet(d)
}

func (s *switchPro) greet(d *device) error {
	s.asked = time.Now()
	for _, c := range []byte{2, 3, 2, 4} { // hello, faster, hello again, and stay on USB
		if err := d.send(s.out, []byte{0x80, c}); err != nil {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Full reports, and the light of player 1.
	for _, c := range [][2]byte{{0x03, 0x30}, {0x30, 0x01}} {
		s.seq = (s.seq + 1) & 15
		b := []byte{0x01, s.seq, 0, 1, 0x40, 0x40, 0, 1, 0x40, 0x40, c[0], c[1]}
		if err := d.send(s.out, b); err != nil {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

func (s *switchPro) tick(d *device, _ *use) error {
	if time.Since(s.heard) > time.Second && time.Since(s.asked) > 2*time.Second {
		return s.greet(d)
	}
	return nil
}

func (s *switchPro) report(_ *device, u *use, b []byte) error {
	if len(b) < 12 || b[0] != 0x30 && b[0] != 0x21 {
		return nil
	}
	s.heard = time.Now()
	var g input.Gamepad
	g.Buttons = pick(uint32(b[3])|uint32(b[4])<<8, [16]input.Buttons{input.X, input.Y, input.A, input.B, 0, 0, input.RB, input.RT,
		input.Back, input.Start, input.RS, input.LS, input.Home}) |
		pick(uint32(b[5]), [16]input.Buttons{input.Down, input.Up, input.Right, input.Left, 0, 0, input.LB, input.LT})
	if g.Has(input.LT) {
		g.LTrigger = 255
	}
	if g.Has(input.RT) {
		g.RTrigger = 255
	}
	// Twelve bits each. The controller has exact limits in its memory, but
	// they are all close to these.
	stick := func(b []byte) (x, y int16) {
		scale := func(v int) int16 { return int16(min(max((v-2048)*32767/1400, -32767), 32767)) }
		return scale(int(b[0]) | int(b[1]&15)<<8), -scale(int(b[1]>>4) | int(b[2])<<4)
	}
	g.LX, g.LY = stick(b[6:])
	g.RX, g.RY = stick(b[9:])
	u.out.Pad(g)
	return nil
}
