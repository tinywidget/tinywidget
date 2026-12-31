package input

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input/hid"
)

// Buttons is a set of a controller's buttons. They are named after their
// place on an Xbox controller: A is the lowest of the four on the right, which
// is Cross on a PlayStation controller and B on a Nintendo one.
type Buttons uint32

const (
	A  Buttons = 1 << iota // lowest
	B                      // right
	X                      // left
	Y                      // highest
	LB                     // shoulders
	RB
	LT // triggers, once they are pulled halfway
	RT
	Back  // also View, Share, Create and Minus
	Start // also Menu, Options and Plus
	LS    // the sticks themselves
	RS
	Up
	Down
	Left
	Right
	Home // the one with the logo
)

// Gamepad is the state of a controller.
type Gamepad struct {
	Name            string
	Vendor, Product uint16

	Buttons Buttons
	// The sticks go from -32767 to 32767, to the right and down.
	LX, LY, RX, RY     int16
	LTrigger, RTrigger uint8 // 0 is not pulled
}

// pushed is a bit for each direction in which the left stick is pushed far.
func (g *Gamepad) pushed() (p uint8) {
	for i, v := range [4]int16{g.LX, -g.LX, g.LY, -g.LY} {
		if v >= stickOn {
			p |= 1 << i
		}
	}
	return p
}

// Has reports whether all of b are pressed.
func (g *Gamepad) Has(b Buttons) bool { return g.Buttons&b == b }

// mapping turns the values of one kind of controller into a Gamepad.
type mapping struct {
	buttons [16]Buttons // the meaning of each, from 1 on
	// The right stick and the triggers.
	rx, ry, lt, rt uint32
}

// The order of the buttons that most controllers for Android and all of
// Xbox's have over Bluetooth, and the one of PlayStation's, which most cheap
// ones for PCs have.
var (
	androidButtons = [16]Buttons{A, B, 0, X, Y, 0, LB, RB, LT, RT, Back, Start, Home, LS, RS}
	sonyButtons    = [16]Buttons{X, A, B, Y, LB, RB, LT, RT, Back, Start, LS, RS, Home}
)

// mappingFor picks a mapping by what the controller has. It returns nil for a
// device that isn't one.
func mappingFor(i *Info, m *hid.Map) *mapping {
	if m.Kind&hid.IsGamepad == 0 {
		return nil
	}
	has := func(usage uint32) bool {
		for j := range m.Fields {
			if f := &m.Fields[j]; f.First <= usage && usage <= f.Last {
				return true
			}
		}
		return false
	}
	p := &mapping{buttons: sonyButtons, rx: hid.Z, ry: hid.Rz, lt: hid.Rx, rt: hid.Ry}
	pedals := has(hid.Accelerator) && has(hid.Brake)
	switch {
	case i.Vendor == 0x054C: // Sony
	case pedals || i.Vendor == 0x045E: // Microsoft
		p.buttons = androidButtons
	case has(hid.PageButton<<16 | 15):
		p.buttons = androidButtons
	}
	switch {
	case pedals:
		p.lt, p.rt = hid.Brake, hid.Accelerator
		if !has(hid.Z) {
			p.rx, p.ry = hid.Rx, hid.Ry
		}
	case !has(hid.Rx) || !has(hid.Ry):
		p.lt, p.rt = 0, 0
	case !has(hid.Z) || !has(hid.Rz):
		p.rx, p.ry, p.lt, p.rt = hid.Rx, hid.Ry, 0, 0
	}
	return p
}

const cross = Up | Down | Left | Right

// value takes one value of a report.
func (p *mapping) value(g *Gamepad, f *hid.Field, usage uint32, v int32) {
	if usage>>16 == hid.PageButton {
		if n := usage&0xFFFF - 1; n < 16 && !f.Array {
			// Triggers that say how far they are pulled are read below.
			if b := p.buttons[n]; p.lt == 0 || b&(LT|RT) == 0 {
				g.set(b, v != 0)
			}
		}
		return
	}
	switch usage {
	case hid.Hat:
		// Eight directions clockwise from up. Any other value is none.
		g.Buttons &^= cross
		if n := v - f.Min; n >= 0 && n < 8 {
			g.Buttons |= [8]Buttons{Up, Up | Right, Right, Right | Down, Down, Down | Left, Left, Left | Up}[n]
		}
	case 0:
	case hid.X:
		g.LX = axis(f, v)
	case hid.Y:
		g.LY = axis(f, v)
	case p.rx:
		g.RX = axis(f, v)
	case p.ry:
		g.RY = axis(f, v)
	case p.lt:
		g.LTrigger = trigger(f, v)
		g.set(LT, g.LTrigger >= 128)
	case p.rt:
		g.RTrigger = trigger(f, v)
		g.set(RT, g.RTrigger >= 128)
	case hid.PageDesktop<<16 | 0x90, hid.PageDesktop<<16 | 0x91, hid.PageDesktop<<16 | 0x92, hid.PageDesktop<<16 | 0x93:
		g.set([4]Buttons{Up, Down, Right, Left}[usage&3], v != 0)
	case hid.PageDesktop<<16 | 0x85: // System Main Menu
		g.set(Home, v != 0)
	}
}

// end makes up for triggers that are only buttons.
func (p *mapping) end(g *Gamepad) {
	if p.lt == 0 {
		g.LTrigger, g.RTrigger = 0, 0
		if g.Has(LT) {
			g.LTrigger = 255
		}
		if g.Has(RT) {
			g.RTrigger = 255
		}
	}
}

func (g *Gamepad) set(b Buttons, on bool) {
	g.Buttons &^= b
	if on {
		g.Buttons |= b
	}
}

func axis(f *hid.Field, v int32) int16 {
	size := int64(f.Max) - int64(f.Min)
	if size <= 0 {
		return 0
	}
	// Eight bits have no middle: 127 and 128 are both it.
	at := (int64(v)-int64(f.Min))*2 - size
	if at == 1 || at == -1 {
		return 0
	}
	return int16(min(max(at*32767/size, -32767), 32767))
}

func trigger(f *hid.Field, v int32) uint8 {
	size := int64(f.Max) - int64(f.Min)
	if size <= 0 {
		return 0
	}
	return uint8(min(max((int64(v)-int64(f.Min))*255/size, 0), 255))
}

// padKeys turns a controller into keys, which repeat while they are held.
type padKeys struct {
	held Buttons // of those that move, with the stick
	key  tw.Key
	on   bool
	next time.Time
}

// How far a stick has to go to count, and to stop counting.
const (
	stickOn  = 20000
	stickOff = 14000
)

var padMeans = [...]struct {
	b Buttons
	k tw.Key
}{
	{Up, tw.KeyUp}, {Down, tw.KeyDown}, {Left, tw.KeyLeft}, {Right, tw.KeyRight},
	{LB, tw.KeyShiftTab}, {RB, tw.KeyTab}, {X, tw.KeyBackspace},
	{A, tw.KeyEnter}, {B, tw.KeyEscape},
}

const padRepeats = cross | LB | RB | X

func (in *Devices) gamepad(a *tw.App, d *Device, g *Gamepad, now time.Time) {
	if in.OnGamepad != nil && in.OnGamepad(g) {
		// What is held now does nothing later either, until it is let go.
		d.stick.on = false
		d.stick.held = d.stick.read(g)
		return
	}
	s := &d.stick
	held := s.read(g)
	pressed := held &^ s.held
	s.held = held
	for _, m := range padMeans {
		if m.k == s.key && held&m.b == 0 {
			s.on = false
		}
	}
	for _, m := range padMeans {
		if pressed&m.b != 0 {
			a.PressButton(m.k)
			if padRepeats&m.b != 0 {
				s.key, s.on, s.next = m.k, true, now.Add(repeatAfter)
			}
		}
	}
}

// read is the buttons of g, with the left stick as another cross.
func (s *padKeys) read(g *Gamepad) Buttons {
	b := g.Buttons
	stick := func(v int16, less, more Buttons) {
		limit := func(b Buttons) int16 {
			if s.held&b != 0 {
				return stickOff
			}
			return stickOn
		}
		// Straight only: a stick that is a bit off would go two ways.
		if v <= -limit(less) {
			b |= less
		} else if v >= limit(more) {
			b |= more
		}
	}
	x, y := max(g.LX, -g.LX), max(g.LY, -g.LY)
	if x >= y {
		stick(g.LX, Left, Right)
	} else {
		stick(g.LY, Up, Down)
	}
	return b
}

func (s *padKeys) tick(a *tw.App, now time.Time) {
	if s.on && !now.Before(s.next) {
		s.next = now.Add(2 * repeatEvery)
		a.PressButton(s.key)
	}
}
