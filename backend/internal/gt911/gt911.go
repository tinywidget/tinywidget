// Package gt911 reads the Goodix GT911 capacitive touch controller over I2C.
package gt911

import "errors"

// Bus is the part of an I2C bus the driver needs; machine.I2C0 fits.
type Bus interface {
	Tx(addr uint16, w, r []byte) error
}

// The chip answers on one of two addresses, depending on the level of its INT
// pin when it was reset.
var addresses = [...]uint16{0x5D, 0x14}

// Registers have 16-bit addresses, sent high byte first.
const (
	regXMax      = 0x8048 // then YMax, both little-endian
	regProductID = 0x8140
	regStatus    = 0x814E // bit 7: new report; bits 0-3: finger count
)

var ErrNotFound = errors.New("gt911: no controller found")

// Device is one touch controller.
type Device struct {
	bus        Bus
	addr       uint16
	XMax, YMax int // the coordinate range the chip is set up for
	w          [3]byte
	r          [8]byte
}

// New finds the controller on the bus.
func New(bus Bus) (*Device, error) {
	d := &Device{bus: bus}
	// On the Waveshare ESP32-P4-WIFI6-Touch-LCD-4.3, the first transfer after
	// setting up the bus always fails, so each address gets more than one try.
	for i := range 3 * len(addresses) {
		d.addr = addresses[i%len(addresses)]
		if d.read(regProductID, d.r[:4]) != nil || string(d.r[:3]) != "911" {
			continue
		}
		if err := d.read(regXMax, d.r[:4]); err != nil {
			return nil, err
		}
		d.XMax = int(d.r[0]) | int(d.r[1])<<8
		d.YMax = int(d.r[2]) | int(d.r[3])<<8
		return d, nil
	}
	return nil, ErrNotFound
}

// Address is the I2C address the controller was found on.
func (d *Device) Address() uint16 { return d.addr }

// Report is what the chip saw since the last read.
type Report struct {
	Fresh bool // false: no new scan yet, so the other fields say nothing
	Down  bool
	X, Y  int // first finger, valid when Down
}

// Read polls for a new report.
func (d *Device) Read() (Report, error) {
	// Status and the first finger's position are adjacent, so one transfer
	// gets both: status, track ID, X low, X high, Y low, Y high.
	b := d.r[:6]
	if err := d.read(regStatus, b); err != nil {
		return Report{}, err
	}
	if b[0]&0x80 == 0 {
		return Report{}, nil
	}
	rep := Report{
		Fresh: true,
		Down:  b[0]&0x0F > 0,
		X:     int(b[2]) | int(b[3])<<8,
		Y:     int(b[4]) | int(b[5])<<8,
	}
	// The chip holds this report until the status is cleared.
	d.w = [3]byte{regStatus >> 8, regStatus & 0xFF, 0}
	return rep, d.bus.Tx(d.addr, d.w[:], nil)
}

func (d *Device) read(reg uint16, buf []byte) error {
	d.w[0], d.w[1] = byte(reg>>8), byte(reg)
	return d.bus.Tx(d.addr, d.w[:2], buf)
}
