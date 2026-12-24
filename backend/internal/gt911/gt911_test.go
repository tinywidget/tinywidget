package gt911

import (
	"errors"
	"testing"
)

// fakeChip is a GT911 as seen from the bus: a register file at one address.
type fakeChip struct {
	addr uint16
	mem  map[uint16]byte
	fail int // how many transfers fail first
}

func (c *fakeChip) Tx(addr uint16, w, r []byte) error {
	if c.fail > 0 {
		c.fail--
		return errors.New("nack")
	}
	if addr != c.addr {
		return errors.New("nack")
	}
	reg := uint16(w[0])<<8 | uint16(w[1])
	for i, b := range w[2:] {
		c.mem[reg+uint16(i)] = b
	}
	for i := range r {
		r[i] = c.mem[reg+uint16(i)]
	}
	return nil
}

func (c *fakeChip) set(reg uint16, b ...byte) {
	for i, v := range b {
		c.mem[reg+uint16(i)] = v
	}
}

func TestRead(t *testing.T) {
	c := &fakeChip{addr: 0x14, mem: map[uint16]byte{}}
	c.set(regProductID, '9', '1', '1', 0)
	c.set(regXMax, 0xE0, 0x01, 0x20, 0x03)
	d, err := New(c)
	if err != nil || d.XMax != 480 || d.YMax != 800 {
		t.Fatalf("New: %+v, %v", d, err)
	}

	c.set(regStatus, 0x81, 0, 0x2C, 0x01, 0xBC, 0x02)
	if r, _ := d.Read(); r != (Report{Fresh: true, Down: true, X: 300, Y: 700}) {
		t.Errorf("touch: %+v", r)
	}
	if r, _ := d.Read(); r.Fresh {
		t.Errorf("status was not cleared: %+v", r)
	}
	c.set(regStatus, 0x80)
	if r, _ := d.Read(); !r.Fresh || r.Down {
		t.Errorf("release: %+v", r)
	}
}

func TestNotFound(t *testing.T) {
	if _, err := New(&fakeChip{addr: 0x40}); err != ErrNotFound {
		t.Error(err)
	}
}

func TestFirstTransferFails(t *testing.T) {
	for _, addr := range addresses {
		c := &fakeChip{addr: addr, mem: map[uint16]byte{}, fail: 1}
		c.set(regProductID, '9', '1', '1', 0)
		if d, err := New(c); err != nil || d.Address() != addr {
			t.Errorf("%#x: %v", addr, err)
		}
	}
}
