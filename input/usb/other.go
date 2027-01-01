package usb

import (
	"errors"
	"sync/atomic"
	"time"
)

// Connected is a device, for what this package doesn't do itself. Except for Gone
// and the Senders, use it only on the goroutine of Host.Run: in OnDevice and Each.
type Connected struct {
	// Each, if set, is called about every millisecond. Everything on the bus waits
	// for it.
	Each func(now time.Time)

	d       *device
	gone    atomic.Bool
	senders []Sender
}

// Gone returns whether it was disconnected.
func (c *Connected) Gone() bool { return c.gone.Load() }

// Name is what the device calls itself.
func (c *Connected) Name() string { return c.d.name }

// Speed is how fast it is.
func (c *Connected) Speed() Speed { return c.d.speed }

// Config is the whole configuration descriptor.
func (c *Connected) Config() []byte { return c.d.raw }

// ControlIn asks for data on endpoint 0 and returns how many bytes came.
func (c *Connected) ControlIn(requestType, request uint8, value, index uint16, data []byte) (int, error) {
	return c.d.controlIn(requestType, request, value, index, data)
}

// ControlOut sends a request on endpoint 0, with data or nil.
func (c *Connected) ControlOut(requestType, request uint8, value, index uint16, data []byte) error {
	return c.d.controlOut(requestType, request, value, index, data)
}

// SetInterface chooses one of the ways in which an interface works.
func (c *Connected) SetInterface(number, alternate uint8) error {
	return c.d.request(0x01, 11, uint16(alternate), uint16(number))
}

// Listener reads from an interrupt endpoint.
type Listener struct {
	d *device
	e endpoint
}

// Listen returns a Listener for an endpoint, whose address has bit 7 set.
func (c *Connected) Listen(address uint8, maxPacket int) *Listener {
	return &Listener{c.d, endpoint{address: address | 0x80, kind: interrupt, maxPacket: min(maxPacket, 64)}}
}

// Read returns ErrNAK if the device has nothing to say.
func (l *Listener) Read(b []byte) (int, error) { return l.d.interrupt(&l.e, b) }

// Sender sends a piece of data in each millisecond, without a break and without
// sending again what gets lost ("isochronous").
type Sender interface {
	// Send adds a piece, which can be empty. It returns false if there is no room,
	// or the piece is too long. Start has to follow.
	Send(data []byte) bool
	// Start begins to send, if it isn't going on already.
	Start()
	// Waiting returns how many pieces are still to be sent.
	Waiting() int
	// Failed returns how many were not sent well, or later than they should.
	Failed() int
	Close()
}

// sends is a Controller that has Senders.
type sends interface {
	openSender(p Pipe, n int) (Sender, error)
}

// OpenSender gets ready to send up to n pieces ahead. The endpoint's interface has
// to be set before. It is closed when the device is disconnected.
func (c *Connected) OpenSender(address uint8, maxPacket, n int) (Sender, error) {
	s, ok := c.d.h.c.(sends)
	if !ok || c.d.speed != Full {
		return nil, errors.New("usb: this port can't send sound")
	}
	if address&0x80 != 0 || maxPacket < 1 || maxPacket > 1023 || n < 2 {
		return nil, errDescriptor
	}
	t, err := s.openSender(Pipe{Address: c.d.address, Endpoint: address & 15, MaxPacket: maxPacket, Speed: c.d.speed}, n)
	if err == nil {
		c.senders = append(c.senders, t)
	}
	return t, err
}

func (c *Connected) close() {
	c.gone.Store(true)
	for _, s := range c.senders {
		s.Close()
	}
	c.senders = nil
}
