//go:build xiao_rp2350

package tft76x284

import (
	"errors"
	"machine"
	"time"

	"github.com/tinywidget/tinywidget/backend/internal/tcs34725"
)

// LightReading is what a TCS34725 measured.
type LightReading = tcs34725.Reading

// LightSensor is a TCS34725 on the board.
type LightSensor struct{ dev *tcs34725.Device }

// OpenLight starts the TCS34725, with SDA on D8 and SCL on D7. The chip's I2C
// hardware can't use these two together, so the program moves them itself.
func OpenLight() (*LightSensor, error) {
	bus := softI2C{sda: machine.D8, scl: machine.D7}
	bus.release(bus.sda)
	bus.release(bus.scl)
	dev, err := tcs34725.New(bus)
	if err != nil {
		return nil, err
	}
	return &LightSensor{dev}, nil
}

// Read returns the last measurement. ok is false while there is none. Ask
// about 10 times a second.
func (l *LightSensor) Read() (r LightReading, ok bool, err error) { return l.dev.Read() }

// softI2C is an I2C bus on any two pins, at up to 100 kHz. It doesn't wait for
// devices that hold the clock.
type softI2C struct{ sda, scl machine.Pin }

var errNoAnswer = errors.New("i2c: no answer")

func wait() {
	for start := time.Now(); time.Since(start) < 5*time.Microsecond; {
	}
}

// release lets the pull-up make a line high.
func (b softI2C) release(p machine.Pin) {
	p.Configure(machine.PinConfig{Mode: machine.PinInputPullup})
	wait()
}

func (b softI2C) low(p machine.Pin) {
	p.Low()
	p.Configure(machine.PinConfig{Mode: machine.PinOutput})
	wait()
}

func (b softI2C) start() {
	b.release(b.sda)
	b.release(b.scl)
	b.low(b.sda)
	b.low(b.scl)
}

func (b softI2C) stop() {
	b.low(b.sda)
	b.release(b.scl)
	b.release(b.sda)
}

// bit sends one, or with v true also receives one.
func (b softI2C) bit(v bool) bool {
	if v {
		b.release(b.sda)
	} else {
		b.low(b.sda)
	}
	b.release(b.scl)
	got := b.sda.Get()
	b.low(b.scl)
	return got
}

func (b softI2C) send(v byte) error {
	for i := 7; i >= 0; i-- {
		b.bit(v>>i&1 != 0)
	}
	if b.bit(true) {
		return errNoAnswer
	}
	return nil
}

func (b softI2C) Tx(addr uint16, w, r []byte) error {
	defer b.stop()
	if len(w) > 0 {
		b.start()
		if err := b.send(byte(addr << 1)); err != nil {
			return err
		}
		for _, v := range w {
			if err := b.send(v); err != nil {
				return err
			}
		}
	}
	if len(r) > 0 {
		b.start()
		if err := b.send(byte(addr<<1) | 1); err != nil {
			return err
		}
		for i := range r {
			r[i] = 0
			for range 8 {
				r[i] <<= 1
				if b.bit(true) {
					r[i] |= 1
				}
			}
			b.bit(i == len(r)-1) // low asks for more
		}
	}
	return nil
}
