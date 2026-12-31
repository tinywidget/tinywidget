// Package ble connects to keyboards, mice and game controllers over Bluetooth
// Low Energy, pairs with them and listens to them.
//
//	h := ble.New(transport)
//	h.Store = store // remembers the devices it has paired with
//	go h.Run(in)
//	h.Pair(time.Minute) // when the user asks for it
//
// Older devices, and the controllers of PlayStation and Nintendo, use classic
// Bluetooth, which is a different radio protocol. They can't be found here.
package ble

import (
	"encoding/binary"
	"errors"
	"sync"
	"time"

	"github.com/tinywidget/tinywidget/input"
)

// Transport moves HCI packets to and from the radio. The first byte is their
// type, as on a serial line: 1 for a command, 2 for data and 4 for an event.
type Transport interface {
	Send(packet []byte) error
	// Receive returns the length of the next packet, or 0 if there is none
	// yet. It doesn't wait.
	Receive(buf []byte) (int, error)
}

// Store keeps the devices that are paired. The bytes contain the keys that
// protect what is typed, so keep them out of logs.
type Store interface {
	// Load returns what Save was given last, or nothing.
	Load() ([]byte, error)
	Save(b []byte) error
}

var (
	ErrTimeout = errors.New("ble: no answer in time")
	ErrRadio   = errors.New("ble: the radio refused a command")
	ErrGone    = errors.New("ble: the device is gone")
	ErrPairing = errors.New("ble: pairing failed")
	ErrPasskey = errors.New("ble: the wrong passkey")
	ErrProfile = errors.New("ble: not a keyboard, mouse or controller")
)

// maxDevices is how many can be connected at once. Many radios can do no more.
const maxDevices = 3

// Host looks for devices and listens to them. Set its fields before Run. Its
// functions are called on the goroutine of Run and must not wait.
type Host struct {
	Store Store // nil: every start begins without devices

	// OnPasskey is called for a keyboard that wants to be sure who it is
	// talking to: show the six digits, for the user to type on it. done is
	// true once they can go away again. If it is nil, such keyboards pair
	// without.
	OnPasskey func(name string, digits string, done bool)
	// OnChange is called when what State returns has changed.
	OnChange func()
	// OnError is told what went wrong with a device. Most of it is nothing to
	// worry about, such as one that went out of range.
	OnError func(what string, err error)

	t   Transport
	in  *input.Devices
	own address

	mu        sync.Mutex // guards what follows
	pairUntil time.Time
	forget    bool
	state     State
	bonds     []bond // changed by Run only

	conns    []*conn
	scanning uint8 // 0 not, 1 for known devices, 2 for new ones
	found    []sighting
	resting  []rest
	buf      []byte
	answer   []byte // to the last command
	answered uint16 // which one that was
	status   uint8
	opened   *conn // by the last attempt to connect
	openFail uint8
	aclSize  int // of a packet to the radio
	aclFree  int // how many it can take
	failed   error
}

// State is what the user may want to see.
type State struct {
	Pairing bool     // looking for new devices
	Joining string   // the device being connected or paired, or ""
	Paired  []string // the names of the known devices
}

type sighting struct {
	at     address
	name   string
	device bool // it says that it is something to type or play with
	can    bool // one can connect to it
	looks  int  // how often its name was missing
}

// rest keeps a device that didn't work from being tried all the time.
type rest struct {
	at    address
	until time.Time
}

type bond struct {
	at     address
	ltk    key
	rand   [8]byte
	ediv   [2]byte
	irk    key
	hasIRK bool
	name   string
}

// New returns a Host for a radio.
func New(t Transport) *Host { return &Host{t: t, buf: make([]byte, 300)} }

// Pair looks for new devices for some time, or until one was added. 0 stops
// that. The user has to put the device in its pairing mode.
func (h *Host) Pair(d time.Duration) {
	h.mu.Lock()
	h.pairUntil = time.Now().Add(d)
	h.mu.Unlock()
}

// Forget drops all devices. They have to be paired again.
func (h *Host) Forget() {
	h.mu.Lock()
	h.forget = true
	h.mu.Unlock()
}

// State can be called from any goroutine.
func (h *Host) State() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.state
	for i := range h.bonds {
		s.Paired = append(s.Paired, h.bonds[i].name)
	}
	return s
}

func (h *Host) setState(f func(s *State) bool) {
	h.mu.Lock()
	changed := f(&h.state)
	h.mu.Unlock()
	if changed && h.OnChange != nil {
		h.OnChange()
	}
}

func (h *Host) report(what string, err error) {
	if h.OnError != nil && err != nil {
		h.OnError(what, err)
	}
}

// Run starts the radio and passes what the devices say to in. It returns only
// if the radio fails.
func (h *Host) Run(in *input.Devices) error {
	h.in = in
	if h.Store != nil {
		b, err := h.Store.Load()
		h.report("loading the paired devices", err)
		bonds := readBonds(b)
		h.mu.Lock()
		h.bonds = bonds
		h.mu.Unlock()
	}
	if err := h.start(); err != nil {
		return err
	}
	for h.failed == nil {
		h.pump(20 * time.Millisecond)
		h.look()
	}
	for _, c := range h.conns {
		c.drop()
	}
	return h.failed
}

// look does what is due: a new device, or a known one that is there again.
func (h *Host) look() {
	now := time.Now()
	h.mu.Lock()
	pairing, forget := now.Before(h.pairUntil), h.forget
	h.forget = false
	if forget {
		h.bonds = nil
	}
	h.mu.Unlock()
	if forget {
		h.save()
		for _, c := range h.conns {
			h.disconnect(c)
		}
	}
	h.setState(func(s *State) bool {
		changed := s.Pairing != pairing || forget
		s.Pairing = pairing
		return changed
	})
	for _, c := range h.conns {
		c.lights()
	}

	want := uint8(0)
	if len(h.conns) < maxDevices {
		if pairing {
			want = 2
		} else if len(h.bonds) > len(h.conns) {
			want = 1
		}
	}
	if want != h.scanning {
		h.scan(want)
	}
	for i := 0; i < len(h.resting); {
		if now.After(h.resting[i].until) {
			h.resting = append(h.resting[:i], h.resting[i+1:]...)
		} else {
			i++
		}
	}
	found := h.found
	h.found = nil
	for _, s := range found {
		if !s.can || h.rests(s.at) {
			continue
		}
		b := h.bondFor(s.at)
		if b == nil && !(pairing && s.device) {
			continue
		}
		if b == nil && s.name == "" && s.looks < 10 && len(h.found) < 16 {
			s.looks++ // it comes separately, right after the rest
			h.found = append(h.found, s)
			continue
		}
		h.join(s, b, pairing)
		return // what was seen before that is old by now
	}
}

func (h *Host) rests(a address) bool {
	for i := range h.resting {
		if h.resting[i].at == a {
			return true
		}
	}
	return false
}

// bondFor returns the bond with a device, also if it uses a random address.
func (h *Host) bondFor(a address) *bond {
	for i := range h.bonds {
		if b := &h.bonds[i]; b.at == a || b.hasIRK && resolves(b.irk, a) {
			return b
		}
	}
	return nil
}

// join connects to a device and gets everything ready.
func (h *Host) join(s sighting, b *bond, pairing bool) {
	name := s.name
	if b != nil {
		name = b.name
	}
	if name == "" {
		name = "Bluetooth device"
	}
	h.setState(func(s *State) bool { s.Joining = name; return true })
	h.scan(0)
	c, err := h.open(s.at)
	if err == nil {
		c.name = name
		if err = c.setUp(b, pairing); err != nil {
			h.disconnect(c)
		}
	}
	if err != nil {
		h.report(name, err)
		h.resting = append(h.resting, rest{s.at, time.Now().Add(5 * time.Second)})
	} else if b == nil {
		h.Pair(0) // the one that the user wanted
	}
	h.setState(func(s *State) bool { s.Joining = ""; return true })
}

// setUp makes the connection safe, and finds out what the device can do.
func (c *conn) setUp(b *bond, pairing bool) error {
	h := c.h
	if b != nil {
		err := c.encrypt(b.ltk, b.ediv, b.rand)
		if err != nil {
			// The device may have forgotten this one. Pairing again takes the
			// user, or else anybody could take the device's place.
			if !pairing || !c.forgotten() {
				return err
			}
			h.drop(b.at)
			if c.gone {
				return err // the next attempt pairs
			}
			b = nil
		}
	}
	var fresh *bond
	if b == nil {
		var err error
		if fresh, err = c.pair(); err != nil {
			return err
		}
	}
	if err := c.discover(); err != nil {
		return err
	}
	if fresh != nil {
		fresh.name = c.name
		h.mu.Lock()
		kept := h.bonds[:0:0]
		for _, o := range h.bonds {
			if o.at != fresh.at && !(o.hasIRK && resolves(o.irk, c.at)) {
				kept = append(kept, o)
			}
		}
		if len(kept) == 8 {
			kept = kept[1:] // the oldest
		}
		h.bonds = append(kept, *fresh)
		h.mu.Unlock()
		h.save()
	}
	return nil
}

// drop removes a bond that the device no longer has.
func (h *Host) drop(at address) {
	h.mu.Lock()
	var kept []bond
	for _, o := range h.bonds {
		if o.at != at {
			kept = append(kept, o)
		}
	}
	h.bonds = kept
	h.mu.Unlock()
	h.save()
}

func (h *Host) save() {
	if h.Store != nil {
		h.report("saving the paired devices", h.Store.Save(writeBonds(h.bonds)))
	}
}

const (
	bondVersion = 1
	bondSize    = 7 + 16 + 8 + 2 + 16 + 1 // and the name, with its length
)

func writeBonds(bonds []bond) []byte {
	b := []byte{bondVersion, byte(len(bonds))}
	for i := range bonds {
		o := &bonds[i]
		b = append(append(append(append(append(b, o.at[:]...), o.ltk[:]...), o.rand[:]...), o.ediv[:]...), o.irk[:]...)
		has := byte(0)
		if o.hasIRK {
			has = 1
		}
		name := o.name[:min(len(o.name), 255)]
		b = append(append(b, has, byte(len(name))), name...)
	}
	return b
}

// readBonds returns what it can make sense of.
func readBonds(b []byte) (bonds []bond) {
	if len(b) < 2 || b[0] != bondVersion {
		return nil
	}
	n := int(b[1])
	b = b[2:]
	for range n {
		if len(b) < bondSize+1 || len(b) < bondSize+1+int(b[bondSize]) {
			break
		}
		var o bond
		at := b
		for _, to := range [][]byte{o.at[:], o.ltk[:], o.rand[:], o.ediv[:], o.irk[:]} {
			at = at[copy(to, at):]
		}
		o.hasIRK = at[0] != 0
		o.name = string(at[2 : 2+int(at[1])])
		b = at[2+int(at[1]):]
		bonds = append(bonds, o)
	}
	return bonds
}

func le16(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }

func put16(v uint16) (lo, hi byte) { return byte(v), byte(v >> 8) }
