// Package tcs34725 reads the TCS34725 light and colour sensor over I2C. The
// formulas are from the maker's design note DN40.
package tcs34725

import (
	"errors"
	"time"
)

// Address is where the sensor is on the bus.
const Address = 0x29

// Bus is an I2C bus; machine.I2C0 fits.
type Bus interface {
	Tx(addr uint16, w, r []byte) error
}

const (
	command = 0xA0 // with auto-increment

	regEnable  = 0x00
	regTime    = 0x01
	regControl = 0x0F
	regID      = 0x12
	regStatus  = 0x13 // then clear, red, green and blue, low byte first

	powerOn, measure = 1, 2

	cycles = 42 // of 2.4 ms, so about 10 measurements a second
	full   = cycles * 1024
)

var gains = [...]int{1, 4, 16, 60}

var ErrNotFound = errors.New("tcs34725: no sensor found")

// sleep is a variable so that tests can skip the real delays.
var sleep = time.Sleep

// Reading is one measurement. The colours are counts, with the infrared part
// taken off.
type Reading struct {
	R, G, B  int
	Lux      int
	Kelvin   int  // colour temperature; 0 when it is too dark to tell
	TooLight bool // more than the sensor can measure, so the rest is wrong
}

// Device is one sensor.
type Device struct {
	bus  Bus
	gain int // index into gains
	skip int // measurements that began with another gain
	w    [2]byte
	r    [9]byte
}

// New finds the sensor and starts it.
func New(bus Bus) (*Device, error) {
	d := &Device{bus: bus, gain: 1}
	if d.read(regID, d.r[:1]) != nil || d.r[0] != 0x44 && d.r[0] != 0x4D && d.r[0] != 0x10 {
		return nil, ErrNotFound
	}
	if err := d.write(regEnable, powerOn); err != nil {
		return nil, err
	}
	sleep(3 * time.Millisecond)
	if err := d.write(regTime, 256-cycles); err != nil {
		return nil, err
	}
	if err := d.write(regControl, byte(d.gain)); err != nil {
		return nil, err
	}
	return d, d.write(regEnable, powerOn|measure)
}

func (d *Device) write(reg, v byte) error {
	d.w = [2]byte{command | reg, v}
	return d.bus.Tx(Address, d.w[:], nil)
}

func (d *Device) read(reg byte, to []byte) error {
	d.w[0] = command | reg
	return d.bus.Tx(Address, d.w[:1], to)
}

// Read returns the last measurement. ok is false while there is none, such as
// just after the sensitivity changed. Ask about 10 times a second.
func (d *Device) Read() (r Reading, ok bool, err error) {
	if err := d.read(regStatus, d.r[:]); err != nil || d.r[0]&1 == 0 {
		return r, false, err
	}
	if d.skip > 0 {
		d.skip--
		return r, false, nil
	}
	at := func(i int) int { return int(d.r[i]) | int(d.r[i+1])<<8 }
	clear := at(1)
	gain := gains[d.gain]
	want := d.gain
	switch {
	case clear > full*3/4 && d.gain > 0:
		want--
	case clear < full/16 && d.gain < len(gains)-1: // so also not too light at the next
		want++
	}
	if want != d.gain {
		d.gain, d.skip = want, 2
		if err := d.write(regControl, byte(want)); err != nil {
			return r, false, err
		}
		if clear >= full*3/4 {
			return r, false, nil // may be cut off, so wait for the next
		}
	}
	return convert(clear, at(3), at(5), at(7), gain), true, nil
}

func convert(c, r, g, b, gain int) Reading {
	ir := max((r+g+b-c)/2, 0)
	r, g, b = max(r-ir, 0), max(g-ir, 0), max(b-ir, 0)
	out := Reading{R: r, G: g, B: b, TooLight: c >= full*99/100}
	// Counts per lux: milliseconds times gain, over the 310 of DN40.
	perLux := float32(cycles) * 2.4 * float32(gain) / 310
	out.Lux = max(int((0.136*float32(r)+float32(g)-0.444*float32(b))/perLux+0.5), 0)
	if r > 20 && b > 0 {
		out.Kelvin = 3810*b/r + 1391
	}
	return out
}
