// Package usb is a USB host for keyboards, mice and game controllers, also
// behind hubs. It works by polling and does one transfer at a time.
//
//	c, err := usb.Open()
//	go usb.New(c).Run(in)
//
// It started as the host of github.com/tinywidget/tinygo_rk3506.
package usb

import (
	"errors"
	"time"

	"github.com/tinywidget/tinywidget/input"
)

var (
	ErrNoDevice = errors.New("usb: nothing is connected")
	ErrStall    = errors.New("usb: the device refused the request")
	ErrTimeout  = errors.New("usb: no answer in time")
	ErrBus      = errors.New("usb: transmission error")
	ErrNAK      = errors.New("usb: the device has nothing to say")

	errShort      = errors.New("usb: the answer is too short")
	errDescriptor = errors.New("usb: damaged descriptor")
	errFull       = errors.New("usb: too many devices")
)

type Speed uint8

const (
	High Speed = iota // 480 Mbit/s
	Full              // 12 Mbit/s
	Low               // 1.5 Mbit/s
)

// Endpoint types.
const (
	control   = 0
	interrupt = 3
)

// PID is the kind of a packet, as Synopsys's controllers number them.
type PID uint8

const (
	Data0 PID = 0
	Data1 PID = 2
	Setup PID = 3
)

// Pipe says where a transfer goes.
type Pipe struct {
	Address   uint8 // of the device
	Endpoint  uint8 // without the direction
	In        bool  // the device sends
	Interrupt bool  // or else it is a control transfer
	MaxPacket int
	Speed     Speed
	PID       PID // of the next packet; a Controller moves it on
}

// Controller is the hardware. Its port must not be faster than Full, because
// a faster one can't talk to slow devices behind a hub in the same way.
type Controller interface {
	// Connected reports whether something is plugged into the port.
	Connected() bool
	// Reset resets what is connected and returns its speed.
	Reset() (Speed, error)
	// Transfer moves data and returns how much, which for reading can be less
	// than asked for. An interrupt transfer returns ErrNAK as soon as the
	// device says that it has nothing. Waiting lets other goroutines run.
	Transfer(p *Pipe, data []byte, timeout time.Duration) (int, error)
}

// Host finds devices and listens to them.
type Host struct {
	// OnError, if set, is told about devices that don't work. It is called on
	// the goroutine of Run.
	OnError func(what string, err error)

	// OnDevice, if set, gets every device but hubs, also those that are no input
	// devices, for what else they can do. It is called on the goroutine of Run.
	OnDevice func(d *Connected)

	c    Controller
	in   *input.Devices
	root port
	used [4]uint32 // the addresses in use
}

// New returns a Host for a controller that was started.
func New(c Controller) *Host { return &Host{c: c} }

// Run passes what the devices say to in. It doesn't return.
func (h *Host) Run(in *input.Devices) {
	h.in = in
	for {
		if h.step(time.Now()) {
			time.Sleep(time.Millisecond)
		} else {
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// step does what is due. It returns whether there is anything to listen to.
func (h *Host) step(now time.Time) bool {
	h.root.look(h, h.c.Connected(), now, h.c.Reset)
	if h.root.dev == nil {
		return false
	}
	h.root.dev.step(now)
	return true
}

// maxTries is after how many attempts they don't get further apart.
const maxTries = 5

// retry is how long a device that doesn't work is left alone.
const retry = 2 * time.Second

// port is where a device can be: at the controller or at a hub.
type port struct {
	dev   *device
	after time.Time // don't try before
	tries int
}

// look starts a new device, or drops one that is gone or broken.
func (p *port) look(h *Host, connected bool, now time.Time, reset func() (Speed, error)) {
	if d := p.dev; d != nil && (!connected || d.broken) {
		d.close()
		p.dev, p.after = nil, now.Add(retry/4)
	}
	if !connected {
		p.tries = 0
		return
	}
	if p.dev != nil || now.Before(p.after) {
		return
	}
	speed, err := reset()
	if err == nil {
		var d *device
		if d, err = h.start(speed); err == nil {
			p.dev, p.tries = d, 0
			return
		}
	}
	// Some are slow to start, and a bad contact may get better. But don't
	// disturb the others all the time.
	if p.tries < maxTries {
		p.tries++
	}
	p.after = time.Now().Add(retry / 8 << p.tries)
	if h.OnError != nil && err != ErrNoDevice {
		h.OnError("starting a device", err)
	}
}

type endpoint struct {
	address   uint8 // bit 7 is set if the device sends
	kind      uint8
	maxPacket int
	interval  time.Duration
	pid       PID
}

type iface struct {
	number, alternate         uint8
	class, subClass, protocol uint8
	reportLen                 int // of the HID report descriptor
	endpoints                 []endpoint
}

// find returns the first interrupt endpoint in a direction, or nil.
func (i *iface) find(in bool) *endpoint {
	for j := range i.endpoints {
		if e := &i.endpoints[j]; e.kind == interrupt && (e.address&0x80 != 0) == in && e.maxPacket > 0 {
			return e
		}
	}
	return nil
}

// device is something connected.
type device struct {
	h               *Host
	link            Device // if another driver runs the bus
	address         uint8
	speed           Speed
	ep0             int // largest packet of endpoint 0
	vendor, product uint16
	class           uint8
	config          uint8
	name            string
	raw             []byte // the configuration descriptor
	interfaces      []iface

	hub    *hub
	uses   []*use
	errors int // in a row
	broken bool
	other  *Connected
}

// use is one of the device's interfaces that is listened to.
type use struct {
	driver driver
	in     *endpoint
	next   time.Time
	buf    []byte
	out    *input.Device
}

// driver knows what the data of an interface mean.
type driver interface {
	// report gets what came in.
	report(d *device, u *use, b []byte) error
	// tick is called at every turn, also if nothing came.
	tick(d *device, u *use) error
}

func (h *Host) start(speed Speed) (*device, error) {
	d := &device{h: h, speed: speed, ep0: 8}
	err := d.identify()
	if err == nil {
		if d.class == 9 {
			err = d.startHub()
		} else {
			err = d.startDrivers()
			if err == nil && h.OnDevice != nil {
				d.other = &Connected{d: d}
				h.OnDevice(d.other)
			}
		}
	}
	if err != nil {
		d.close()
		return nil, err
	}
	return d, nil
}

func (d *device) close() {
	if d.hub != nil {
		for i := range d.hub.ports {
			if c := d.hub.ports[i].dev; c != nil {
				c.close()
			}
		}
		d.hub = nil
	}
	for _, u := range d.uses {
		if u.out != nil {
			u.out.Close()
		}
	}
	d.uses = nil
	if d.other != nil {
		d.other.close()
	}
	if d.address != 0 {
		d.h.used[d.address/32] &^= 1 << (d.address % 32)
	}
}

func (d *device) step(now time.Time) {
	if d.hub != nil {
		d.stepHub(now)
		return
	}
	for _, u := range d.uses {
		if now.Before(u.next) {
			continue
		}
		u.next = now.Add(u.in.interval)
		n, err := d.interrupt(u.in, u.buf)
		if err == nil && n > 0 {
			err = u.driver.report(d, u, u.buf[:n])
		}
		if err == nil || err == ErrNAK {
			err = u.driver.tick(d, u)
		}
		d.result(err)
		if err == ErrStall { // make it go on
			if d.link != nil {
				d.link.Resume(u.in.address)
			} else {
				d.request(0x02, 1, 0, uint16(u.in.address))
				u.in.pid = Data0
			}
		}
		if d.broken {
			return
		}
	}
	if d.other != nil && d.other.Each != nil {
		d.other.Each(now)
	}
}

// result counts errors. One in a while is normal, but many in a row mean that
// the device has to be started again.
func (d *device) result(err error) {
	if err == nil || err == ErrNAK {
		d.errors = 0
		return
	}
	if d.errors++; d.errors == 10 {
		d.broken = true
		if d.h.OnError != nil {
			d.h.OnError(d.name, err)
		}
	}
}

func (d *device) identify() error {
	var b [18]byte
	if err := d.descriptor(1, 0, 0, b[:8]); err != nil {
		return err
	}
	d.ep0 = int(b[7])
	if d.ep0 < 8 || d.ep0 > 64 {
		return errDescriptor
	}
	addr := uint8(1)
	for d.h.used[addr/32]>>(addr%32)&1 != 0 {
		if addr++; addr == 128 {
			return errFull
		}
	}
	if err := d.request(0x00, 5, uint16(addr), 0); err != nil {
		return err
	}
	d.address = addr
	d.h.used[addr/32] |= 1 << (addr % 32)
	time.Sleep(10 * time.Millisecond) // it has 2 ms to change over
	if err := d.descriptor(1, 0, 0, b[:]); err != nil {
		return err
	}
	d.class = b[4]
	d.vendor, d.product = le16(b[8:]), le16(b[10:])
	d.name = d.text(b[15])

	var head [9]byte
	if err := d.descriptor(2, 0, 0, head[:]); err != nil {
		return err
	}
	size := int(le16(head[2:]))
	if size < len(head) || size > 4096 {
		return errDescriptor
	}
	config := make([]byte, size)
	if err := d.descriptor(2, 0, 0, config); err != nil {
		return err
	}
	d.config, d.raw = config[5], config
	var err error
	if d.interfaces, err = parseConfig(config, d.speed); err != nil {
		return err
	}
	return d.request(0x00, 9, uint16(d.config), 0)
}

func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }

// parseConfig reads the interfaces and endpoints from a configuration
// descriptor. It skips the kinds of descriptor that it doesn't know.
func parseConfig(b []byte, speed Speed) ([]iface, error) {
	var list []iface
	for len(b) > 0 {
		n := int(b[0])
		if n < 2 || n > len(b) {
			return nil, errDescriptor
		}
		var last *iface
		if len(list) > 0 {
			last = &list[len(list)-1]
		}
		switch {
		case b[1] == 4 && n >= 9:
			list = append(list, iface{number: b[2], alternate: b[3], class: b[5], subClass: b[6], protocol: b[7]})
		case b[1] == 5 && n >= 7 && last != nil:
			// In milliseconds. Faster than 4 would keep the bus busy for
			// something that nobody sees.
			every := max(time.Duration(b[6]), 4) * time.Millisecond
			last.endpoints = append(last.endpoints, endpoint{address: b[2], kind: b[3] & 3,
				maxPacket: min(int(le16(b[4:])&0x7FF), 64), interval: min(every, 16*time.Millisecond)})
		case b[1] == 0x21 && n >= 9 && last != nil && last.class == 3:
			if b[6] == 0x22 {
				last.reportLen = int(le16(b[7:]))
			}
		}
		b = b[n:]
	}
	return list, nil
}

// controlIn asks for data on endpoint 0 and returns how many bytes came.
func (d *device) controlIn(requestType, request uint8, value, index uint16, data []byte) (int, error) {
	return d.control(requestType|0x80, request, value, index, data)
}

// controlOut sends a request on endpoint 0, with data or nil.
func (d *device) controlOut(requestType, request uint8, value, index uint16, data []byte) error {
	_, err := d.control(requestType&0x7F, request, value, index, data)
	return err
}

func (d *device) control(requestType, request uint8, value, index uint16, data []byte) (n int, err error) {
	setup := [8]byte{requestType, request, byte(value), byte(value >> 8),
		byte(index), byte(index >> 8), byte(len(data)), byte(len(data) >> 8)}
	for range 3 {
		n, err = d.tryControl(setup[:], requestType&0x80 != 0, data)
		if err != ErrBus && err != ErrTimeout {
			break
		}
		time.Sleep(time.Millisecond)
	}
	return n, err
}

func (d *device) tryControl(setup []byte, in bool, data []byte) (n int, err error) {
	if d.link != nil {
		if in {
			return d.link.ControlIn(setup[0], setup[1], le16(setup[2:]), le16(setup[4:]), data)
		}
		return len(data), d.link.ControlOut(setup[0], setup[1], le16(setup[2:]), le16(setup[4:]), data)
	}
	const timeout = 500 * time.Millisecond
	p := Pipe{Address: d.address, MaxPacket: d.ep0, Speed: d.speed, PID: Setup}
	if _, err = d.h.c.Transfer(&p, setup, timeout); err != nil {
		return 0, err
	}
	if len(data) > 0 {
		p.PID, p.In = Data1, in
		if n, err = d.h.c.Transfer(&p, data, timeout); err != nil {
			return n, err
		}
	}
	// An empty packet the other way ends it.
	p.PID, p.In = Data1, !in || len(data) == 0
	_, err = d.h.c.Transfer(&p, nil, timeout)
	return n, err
}

func (d *device) request(requestType, request uint8, value, index uint16) error {
	return d.controlOut(requestType, request, value, index, nil)
}

// descriptor fills b with the start of a descriptor.
func (d *device) descriptor(kind, number uint8, language uint16, b []byte) error {
	n, err := d.controlIn(0x80, 6, uint16(kind)<<8|uint16(number), language, b)
	if err == nil && (n < len(b) || b[1] != kind) {
		err = errShort
	}
	return err
}

// text returns one of the device's names. Some have none, and none matter
// enough to fail.
func (d *device) text(number uint8) string {
	if number == 0 {
		return ""
	}
	b := make([]byte, 255)
	n, err := d.controlIn(0x80, 6, 3<<8, 0, b) // its languages
	if err != nil || n < 4 {
		return ""
	}
	n, err = d.controlIn(0x80, 6, 3<<8|uint16(number), le16(b[2:]), b)
	if err != nil || n < 2 {
		return ""
	}
	var s []rune
	for i := 2; i+1 < min(n, int(b[0])); i += 2 {
		c := rune(le16(b[i:]))
		if c < ' ' || c >= 0xD800 && c < 0xE000 {
			c = '?'
		}
		s = append(s, c)
	}
	for len(s) > 0 && s[len(s)-1] == ' ' {
		s = s[:len(s)-1]
	}
	return string(s)
}

// interrupt reads from or writes to an interrupt endpoint.
func (d *device) interrupt(e *endpoint, data []byte) (int, error) {
	if d.link != nil {
		return d.link.Interrupt(e.address, e.maxPacket, data)
	}
	p := Pipe{Address: d.address, Endpoint: e.address & 15, In: e.address&0x80 != 0, Interrupt: true,
		MaxPacket: e.maxPacket, Speed: d.speed, PID: e.pid}
	n, err := d.h.c.Transfer(&p, data, 20*time.Millisecond)
	e.pid = p.PID
	return n, err
}

// send writes to an interrupt endpoint, and waits until the device takes it.
func (d *device) send(e *endpoint, data []byte) error {
	for start := time.Now(); ; time.Sleep(time.Millisecond) {
		_, err := d.interrupt(e, data)
		if err == nil || err != ErrNAK && err != ErrBus || time.Since(start) > 200*time.Millisecond {
			return err
		}
	}
}
