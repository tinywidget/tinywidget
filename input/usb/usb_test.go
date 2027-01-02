package usb

import (
	"encoding/hex"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tinywidget/tinywidget/input"
)

// fake is a device on a pretend bus.
type fake struct {
	speed           Speed
	class           uint8
	vendor, product uint16
	name            string
	config, report  string      // in hex
	ports           []*fakePort // for a hub
	noReport        bool        // it refuses to give its report descriptor
	dead            bool        // it answers nothing

	addr, next uint8
	setup      [8]byte
	in         [][]byte // what it has to say
	out        [][]byte // what it was sent
	requests   [][8]byte
	bad        int // so many errors come next
	toggle     map[uint8]PID
	data       []byte
}

type fakePort struct {
	dev     *fake
	changed bool
	reset   bool
}

// bus is a Controller with a device or a hub on its port.
// turns tells the race detector that the test and the code it tests take turns.
// They do, by sleeping in a synctest bubble, but it only sees that one way.
// Whoever changes what the other looks at calls pass before it sleeps, and the
// other one calls it after that.
type turns struct{ sync.Mutex }

func (t *turns) pass() {
	t.Lock()
	t.Unlock()
}

type bus struct {
	turns
	t    *testing.T
	root *fake
}

func (b *bus) Connected() bool { return b.root != nil }

func (b *bus) Reset() (Speed, error) {
	if b.root == nil {
		return 0, ErrNoDevice
	}
	b.root.restart()
	return b.root.speed, nil
}

func (f *fake) restart() {
	f.addr, f.next, f.toggle = 0, 0, map[uint8]PID{}
	for _, p := range f.ports {
		p.changed, p.reset = p.dev != nil, false
	}
}

func (f *fake) find(addr uint8) *fake {
	if f == nil {
		return nil
	}
	if f.addr == addr {
		return f
	}
	for _, p := range f.ports {
		if p.reset {
			if d := p.dev.find(addr); d != nil {
				return d
			}
		}
	}
	return nil
}

func (b *bus) Transfer(p *Pipe, data []byte, timeout time.Duration) (int, error) {
	time.Sleep(50 * time.Microsecond)
	b.pass()
	f := b.root.find(p.Address)
	if f == nil || f.dead {
		return 0, ErrBus
	}
	if p.Speed != f.speed {
		b.t.Errorf("%s: wrong speed", f.name)
	}
	if f.bad > 0 {
		f.bad--
		return 0, ErrBus
	}
	if p.Interrupt {
		ep := p.Endpoint
		if p.In {
			ep |= 0x80
			if len(f.in) == 0 {
				return 0, ErrNAK
			}
			if len(data)%p.MaxPacket != 0 {
				b.t.Error("no room for whole packets")
			}
		}
		if f.toggle[ep] != p.PID {
			b.t.Errorf("%s: packet %d instead of %d", f.name, p.PID, f.toggle[ep])
		}
		p.PID ^= Data1
		f.toggle[ep] = p.PID
		if !p.In {
			f.out = append(f.out, append([]byte(nil), data...))
			return len(data), nil
		}
		n := copy(data, f.in[0])
		f.in = f.in[1:]
		return n, nil
	}
	if p.PID == Setup {
		copy(f.setup[:], data)
		f.requests = append(f.requests, f.setup)
		f.data = f.answer()
		if f.data == nil {
			return 8, nil
		}
		return 8, nil
	}
	if f.data == nil && f.setup[0]&0x80 != 0 {
		return 0, ErrStall
	}
	if len(data) == 0 {
		if f.next != 0 {
			f.addr, f.next = f.next, 0
		}
		return 0, nil
	}
	if p.In {
		return copy(data, f.data), nil
	}
	f.out = append(f.out, append([]byte(nil), data...))
	return len(data), nil
}

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// answer is what the device sends for its last request, or nil to refuse.
func (f *fake) answer() []byte {
	s := f.setup
	value, index := le16(s[2:]), int(s[4])
	config := unhex(f.config)
	switch [2]byte{s[0], s[1]} {
	case [2]byte{0x80, 6}:
		switch value >> 8 {
		case 1:
			return []byte{18, 1, 0, 2, f.class, 0, 0, 8, byte(f.vendor), byte(f.vendor >> 8), byte(f.product), byte(f.product >> 8), 0, 1, 1, 2, 0, 1}
		case 2:
			all := append([]byte{9, 2, byte(len(config) + 9), 0, 1, 7, 0, 0xA0, 50}, config...)
			return all[:min(len(all), int(le16(s[6:])))]
		case 3:
			if value&0xFF == 0 {
				return []byte{4, 3, 9, 4}
			}
			b := []byte{byte(2 + 2*len(f.name)), 3}
			for _, c := range []byte(f.name) {
				b = append(b, c, 0)
			}
			return b
		}
	case [2]byte{0x00, 5}:
		f.next = byte(value)
	case [2]byte{0x81, 6}:
		if f.noReport {
			return nil
		}
		return unhex(f.report)
	case [2]byte{0xA0, 6}:
		return []byte{9, 0x29, byte(len(f.ports)), 0, 0, 1, 0, 0, 0xFF}
	case [2]byte{0xA3, 0}:
		p := f.ports[index-1]
		b := []byte{0, 1, 0, 0}
		if p.dev != nil {
			b[0] = 1
			if p.reset {
				b[0], b[2] = 3, 16
			}
			if p.dev.speed == Low {
				b[1] |= 2
			}
		}
		if p.changed {
			b[2] |= 1
		}
		return b
	case [2]byte{0x23, 1}:
		if value == portEnable {
			f.ports[index-1].reset = false
		}
		if value == portConnected {
			f.ports[index-1].changed = false
		}
	case [2]byte{0x23, 3}:
		if p := f.ports[index-1]; value == portReset && p.dev != nil {
			p.dev.restart()
			p.reset = true
		}
	}
	return []byte{}
}

func (p *fakePort) plug(f *fake) { p.dev, p.changed, p.reset = f, true, false }

const (
	keyboardReport = "05010906a101050719e029e71500250175019508810295017508810195037501050819012903910295017505910195067508150026ff00050719002aff008100c0"
	mouseReport    = "05010902a1010901a1000509190129031500250195037501810295017505810305010930093109381581257f750895038106c0c0"
)

func newKeyboard() *fake {
	return &fake{speed: Low, vendor: 0x413C, name: "Keyboard", report: keyboardReport,
		config: "0904000001030101000921100100012241000705810308000a"}
}

func newMouse() *fake {
	return &fake{speed: Low, name: "Mouse ", report: mouseReport, config: "0904000001030102000921110100012234000705810304000a"}
}

// run starts a host on b, with a clock that only moves when all is waiting.
func run(t *testing.T, b *bus, test func(in *input.Devices, wait func(time.Duration))) {
	synctest.Test(t, func(t *testing.T) {
		b.t = t
		in := input.New()
		h := New(b)
		h.in = in
		stop := make(chan struct{})
		done := make(chan struct{})
		// The test and the host take turns, so that they can share the bus.
		turn := make(chan time.Duration)
		go func() {
			defer close(done)
			for {
				select {
				case d := <-turn:
					for start := time.Now(); time.Since(start) < d; time.Sleep(time.Millisecond) {
						h.step(time.Now())
					}
					turn <- 0
				case <-stop:
					return
				}
			}
		}()
		test(in, func(d time.Duration) { turn <- d; <-turn })
		close(stop)
		<-done
	})
}

func names(in *input.Devices) (s string) {
	for _, i := range in.List() {
		s += i.Name + ";"
	}
	return s
}

func want(t *testing.T, in *input.Devices, s string) {
	t.Helper()
	if got := names(in); got != s {
		t.Errorf("connected: %q, not %q", got, s)
	}
}

func TestHub(t *testing.T) {
	ports := []*fakePort{{}, {}, {}, {}}
	inner := []*fakePort{{}, {}}
	root := &fake{speed: Full, class: 9, ports: ports, config: "0904000001090000000705810301000c"}
	second := &fake{speed: Full, class: 9, ports: inner, config: "0904000001090000000705810301000c"}
	b := &bus{}
	run(t, b, func(in *input.Devices, wait func(time.Duration)) {
		wait(time.Second)
		want(t, in, "")
		kb, mouse := newKeyboard(), newMouse()
		ports[1].plug(kb)
		b.root = root
		wait(2 * time.Second)
		want(t, in, "Keyboard;")
		ports[3].plug(second)
		inner[0].plug(mouse)
		wait(2 * time.Second)
		want(t, in, "Keyboard;Mouse;")

		// Out and in again so quickly that only the hub noticed.
		kb2 := newKeyboard()
		ports[1].plug(kb2)
		wait(2 * time.Second)
		want(t, in, "Mouse;Keyboard;")
		ports[3].dev, ports[3].changed = nil, true
		wait(time.Second)
		want(t, in, "Keyboard;")

		// Something that never works doesn't disturb the others.
		ports[0].plug(&fake{speed: Full, dead: true})
		wait(5 * time.Second)
		want(t, in, "Keyboard;")
		n := len(kb2.requests)
		wait(5 * time.Second)
		if len(kb2.requests) != n {
			t.Error("the keyboard was started again")
		}
		// A few errors are no reason to give up. Many are.
		kb2.bad = 4
		wait(time.Second)
		if len(kb2.requests) != n {
			t.Error("a few errors were too many")
		}
		kb2.bad = 12
		wait(5 * time.Second)
		if len(kb2.requests) == n {
			t.Error("many errors changed nothing")
		}
		want(t, in, "Keyboard;")
		b.root = nil
		wait(time.Second)
		want(t, in, "")
		// All addresses are free again.
		b.root = root
		root.restart()
		wait(3 * time.Second)
		if root.addr != 1 {
			t.Error("address", root.addr)
		}
	})
}

// recorder collects the keys, without an app.
func TestKeyboardReports(t *testing.T) {
	for _, noReport := range []bool{false, true} {
		kb := newKeyboard()
		kb.noReport = noReport
		run(t, &bus{root: kb}, func(in *input.Devices, wait func(time.Duration)) {
			wait(time.Second)
			want(t, in, "Keyboard;")
			kb.in = [][]byte{{0, 0, 0x39, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0, 0, 0}}
			wait(100 * time.Millisecond)
			if len(kb.in) != 0 {
				t.Error("not read")
			}
			protocol := false
			for _, r := range kb.requests {
				if r[0] == 0x21 && r[1] == 0x0B {
					protocol = r[2] == 0 == noReport
				}
			}
			if !protocol {
				t.Error("the wrong protocol")
			}
		})
	}
}

func pad(t *testing.T, in *input.Devices, want input.Gamepad) {
	t.Helper()
	g, ok := in.Gamepad(0)
	g.Name, g.Vendor, g.Product = "", 0, 0
	if !ok || g != want {
		t.Errorf("%+v\nnot %+v", g, want)
	}
}

func TestXbox360(t *testing.T) {
	f := &fake{speed: Full, vendor: 0x045E, product: 0x028E, config: "09040000 02ff5d0100 07058103200004 07050103200008"}
	f.config = "0904000002ff5d01000705810320000407050103200008"
	run(t, &bus{root: f}, func(in *input.Devices, wait func(time.Duration)) {
		wait(time.Second)
		want(t, in, "Xbox 360 controller;")
		if len(f.out) != 1 || f.out[0][0] != 1 {
			t.Error("lights", f.out)
		}
		if !slices.Contains(f.requests, [8]byte{0xC1, 1, 0, 1, 0, 0, 20, 0}) {
			t.Error("not asked to start")
		}
		f.in = [][]byte{{0, 20, 0x11, 0x10, 0xFF, 10, 0xFF, 0x7F, 0xFF, 0x7F, 0, 0x80, 0, 0x80, 0, 0, 0, 0, 0, 0}, {1, 3, 6}}
		wait(100 * time.Millisecond)
		pad(t, in, input.Gamepad{Buttons: input.Up | input.Start | input.A | input.LT, LTrigger: 255, RTrigger: 10,
			LX: 32767, LY: -32767, RX: -32767, RY: 32767})
	})
}

func TestXboxOne(t *testing.T) {
	f := &fake{speed: Full, vendor: 0x045E, product: 0x0B12, name: "Controller",
		config: "0904000002ff47d00007050203400004" + "07058203400004" + "0904010000ff47d000"}
	run(t, &bus{root: f}, func(in *input.Devices, wait func(time.Duration)) {
		wait(time.Second)
		want(t, in, "Controller;")
		if len(f.out) != 3 || string(f.out[0]) != "\x05\x20\x01\x01\x00" {
			t.Errorf("% x", f.out)
		}
		f.in = [][]byte{{0x07, 0x30, 9, 2, 1, 0x5B},
			{0x20, 0, 1, 14, 0x14, 0x22, 0xFF, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF, 0x7F}}
		wait(100 * time.Millisecond)
		pad(t, in, input.Gamepad{Buttons: input.Start | input.A | input.Down | input.RB | input.LT | input.Home, LTrigger: 255, RY: -32767})
		if ack := f.out[len(f.out)-1]; len(ack) != 13 || ack[0] != 1 || ack[2] != 9 {
			t.Errorf("answer % x", ack)
		}
		f.in = [][]byte{{0x07, 0x30, 10, 2, 0, 0x5B}}
		wait(100 * time.Millisecond)
		if g, _ := in.Gamepad(0); g.Has(input.Home) || !g.Has(input.A) {
			t.Error(g.Buttons)
		}
	})
}

func TestSwitchPro(t *testing.T) {
	f := &fake{speed: Full, vendor: 0x057E, product: 0x2009, name: "Pro Controller", report: keyboardReport,
		config: "09040000020300000009211101000122410007058103400008" + "07050103400008"}
	run(t, &bus{root: f}, func(in *input.Devices, wait func(time.Duration)) {
		wait(time.Second)
		want(t, in, "Pro Controller;")
		if len(f.out) != 6 || f.out[3][1] != 4 || f.out[4][10] != 3 {
			t.Errorf("% x", f.out)
		}
		b := make([]byte, 64)
		copy(b, []byte{0x30, 1, 0x91, 0x04, 0x02, 0x42, 0x00, 0x08, 0x80, 0xFF, 0x0F, 0x80})
		f.in = [][]byte{b}
		wait(100 * time.Millisecond)
		pad(t, in, input.Gamepad{Buttons: input.A | input.Start | input.Up | input.LB, RX: 32767})
		wait(3 * time.Second) // it fell silent
		if len(f.out) <= 6 {
			t.Error("no new greeting")
		}
	})
}

func TestDamagedConfig(t *testing.T) {
	for _, b := range [][]byte{{0, 2}, {1}, {9, 4, 0}, {9, 2, 0, 0, 0, 0, 0, 0, 0, 200, 4}} {
		if _, err := parseConfig(b, Full); err == nil {
			t.Errorf("% x: no error", b)
		}
	}
}
