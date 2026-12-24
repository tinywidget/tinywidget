package axs15231b

import "time"

// I2C is the part of an I2C bus that Touch needs; machine.I2C0 fits.
type I2C interface {
	Tx(addr uint16, w, r []byte) error
}

const touchAddress = 0x3B

// touchLen is a gesture, the number of fingers, and 6 bytes for each of two
// fingers.
const touchLen = 2 + 2*6

// What a report says about the finger: the top bits of its x.
const (
	landed  = 0
	lifted  = 1
	touches = 2
)

// lostAfter is how long without a report means that the finger is gone. It
// covers a report of the lift that was missed. While a finger is down, reports
// come about every 16 ms; the longest gap measured was 65 ms.
const lostAfter = 150 * time.Millisecond

// Touch reads the first finger.
//
// The chip has a report ready about every 16 ms. Read in between, it returns
// filler (A7 in every byte), and now and then a report that is cut off or
// shifted. None of that says that the finger lifted; only a report does.
type Touch struct {
	bus  I2C
	w, h int
	w11  [11]byte
	r    [touchLen]byte
	x, y int
	down bool
	up   bool      // the finger lifted at x, y, and the next Read says so
	seen time.Time // when the last report came
}

// NewTouch reads touches on a screen of w x h pixels.
func NewTouch(bus I2C, w, h int) *Touch {
	return &Touch{bus: bus, w: w, h: h, w11: [11]byte{0xB5, 0xAB, 0xA5, 0x5A, 0, 0, 0, touchLen}}
}

// now is a variable so tests can set the time.
var now = time.Now

// Read asks the chip where the finger is.
func (t *Touch) Read() (x, y int, down bool, err error) {
	if t.up { // the last Read told where it lifted
		t.up, t.down = false, false
		return t.x, t.y, false, nil
	}
	err = t.bus.Tx(touchAddress, t.w11[:], t.r[:])
	x, y, event, ok := decode(&t.r)
	switch {
	case err != nil || !ok || x >= t.w || y >= t.h:
		if t.down && now().Sub(t.seen) > lostAfter {
			t.down = false
		}
	case event == lifted:
		if t.down {
			t.x, t.y, t.up = x, y, true
		}
	case event == landed && t.down: // the lift before this was missed
		t.down = false
	default:
		t.x, t.y, t.down, t.seen = x, y, true, now()
	}
	return t.x, t.y, t.down, err
}

// decode returns the first finger of a report, or false if b holds none.
func decode(b *[touchLen]byte) (x, y int, event byte, ok bool) {
	event = b[2] >> 6
	if b[0] != 0 || b[1] == 0 || b[1] > 2 || event > touches {
		return 0, 0, 0, false
	}
	return int(b[2]&0xF)<<8 | int(b[3]), int(b[4]&0xF)<<8 | int(b[5]), event, true
}
