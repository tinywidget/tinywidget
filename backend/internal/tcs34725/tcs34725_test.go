package tcs34725

import (
	"errors"
	"testing"
	"time"
)

// chip is a sensor in light that gives these counts at a gain of 1.
type chip struct {
	mem   [32]byte
	light [4]int
}

func (c *chip) Tx(addr uint16, w, r []byte) error {
	if addr != Address {
		return errors.New("nack")
	}
	reg := int(w[0] &^ command)
	if len(w) == 2 {
		c.mem[reg] = w[1]
	}
	c.mem[regStatus] = 1
	for i, n := range c.light {
		n = min(n*gains[c.mem[regControl]&3], full)
		c.mem[regStatus+1+2*i], c.mem[regStatus+2+2*i] = byte(n), byte(n>>8)
	}
	copy(r, c.mem[reg:])
	return nil
}

// settle reads until the gain stays, and returns the last answer.
func settle(t *testing.T, d *Device) (r Reading) {
	for range 20 {
		if got, ok, err := d.Read(); err != nil {
			t.Fatal(err)
		} else if ok {
			r = got
		}
	}
	return r
}

func TestRead(t *testing.T) {
	sleep = func(time.Duration) {}
	c := &chip{}
	if _, err := New(c); err != ErrNotFound {
		t.Error("found a sensor without its ID:", err)
	}
	c.mem[regID] = 0x44
	d, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	// The same light, 100 times as strong, is 100 times as many lux of the
	// same colour, whatever the gain.
	c.light = [4]int{300, 120, 110, 70}
	dim := settle(t, d)
	c.light = [4]int{30000, 12000, 11000, 7000}
	bright := settle(t, d)
	if dim.Lux != 293 {
		t.Errorf("dim: %+v, want 293 lux (95.24 counts at 0.3252 per lux)", dim)
	}
	if n := bright.Lux; n < dim.Lux*98 || n > dim.Lux*102 {
		t.Errorf("bright: %d lux, dim: %d", n, dim.Lux)
	}
	if dim.Kelvin != bright.Kelvin || dim.Kelvin != 3810*70/120+1391 {
		t.Errorf("%d K and %d K", dim.Kelvin, bright.Kelvin)
	}
	if bright.TooLight {
		t.Error("30000 counts are not too light")
	}
	c.light = [4]int{full, full, full, full}
	if r := settle(t, d); !r.TooLight || d.gain != 0 {
		t.Errorf("%+v at gain %d, want too light at 0", r, d.gain)
	}
	c.light = [4]int{}
	if r := settle(t, d); r.Lux != 0 || r.Kelvin != 0 || d.gain != 3 {
		t.Errorf("dark: %+v at gain %d", r, d.gain)
	}
}
