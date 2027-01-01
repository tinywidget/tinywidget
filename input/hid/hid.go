// Package hid reads the reports of keyboards, mice, touchscreens and game controllers. A
// device describes them itself, in the same way over USB and Bluetooth.
package hid

import "errors"

// Usage pages.
const (
	PageDesktop    = 0x01
	PageSimulation = 0x02 // the pedals of a car, and the triggers of some controllers
	PageKeyboard   = 0x07
	PageLED        = 0x08
	PageButton     = 0x09
	PageConsumer   = 0x0C
	PageDigitizer  = 0x0D
)

// Usages, with the page in the upper half.
const (
	Mouse    = PageDesktop<<16 | 0x02
	Joystick = PageDesktop<<16 | 0x04
	Gamepad  = PageDesktop<<16 | 0x05
	Keyboard = PageDesktop<<16 | 0x06

	X     = PageDesktop<<16 | 0x30
	Y     = PageDesktop<<16 | 0x31
	Z     = PageDesktop<<16 | 0x32
	Rx    = PageDesktop<<16 | 0x33
	Ry    = PageDesktop<<16 | 0x34
	Rz    = PageDesktop<<16 | 0x35
	Wheel = PageDesktop<<16 | 0x38
	Hat   = PageDesktop<<16 | 0x39

	Accelerator = PageSimulation<<16 | 0xC4
	Brake       = PageSimulation<<16 | 0xC5

	TouchScreen = PageDigitizer<<16 | 0x04
	Tip         = PageDigitizer<<16 | 0x42 // the finger touches
	Contact     = PageDigitizer<<16 | 0x51 // a number that a finger keeps until it is up
)

// Kind is a set of what a device is. One that is several things at once, such
// as the receiver of a wireless keyboard and mouse, is common.
type Kind uint8

const (
	IsKeyboard Kind = 1 << iota
	IsMouse
	IsGamepad
	IsTouch // a touchscreen
)

// Field is a row of Count equal values in a report.
type Field struct {
	App    uint32 // what the values are for: Mouse, Gamepad, Keyboard or something else
	Report uint8  // the ID of the report, or 0 if the device has only one
	Bit    int    // where the first one starts, after the ID
	Size   int    // bits of each
	Count  int
	// Min and Max are the limits of a value. If Min is less than 0, they have
	// a sign.
	Min, Max int32
	Relative bool // movement since the last report
	// In an array, a value says which usage is on: Min is First. Otherwise the
	// first value belongs to First, the second to the next usage, and so on.
	Array       bool
	First, Last uint32
}

// Map is what a device's descriptor says.
type Map struct {
	Kind   Kind
	Fields []Field // of the input reports, without padding
	IDs    bool    // a report starts with its ID
	// LEDs is the ID of the report that a keyboard takes for its lights: Num
	// Lock, Caps Lock and Scroll Lock from the lowest bit up. LED says whether
	// there is one.
	LEDs uint8
	LED  bool
	// Size is how long the longest report is in bytes, with its ID.
	Size int
}

var ErrDescriptor = errors.New("hid: damaged descriptor")

// maxFields keeps a strange device from taking all the memory.
const maxFields = 128

// globals is what an item can save and restore.
type globals struct {
	page     uint32
	min, max int32
	size     int
	count    int
	report   uint8
}

// Parse reads a report descriptor.
func Parse(b []byte) (*Map, error) {
	m := &Map{}
	var g globals
	var stack []globals
	var usages []uint32
	var first, last uint32
	var ranged bool
	var apps []uint32       // of the collections that are open
	bits := map[uint8]int{} // how long each report is so far
	for len(b) > 0 {
		head := b[0]
		if head == 0xFE { // a long item, which nobody uses
			if len(b) < 3 || len(b) < 3+int(b[1]) {
				return nil, ErrDescriptor
			}
			b = b[3+int(b[1]):]
			continue
		}
		n := int(head & 3)
		if n == 3 {
			n = 4
		}
		if len(b) < 1+n {
			return nil, ErrDescriptor
		}
		var u uint32
		for i := range n {
			u |= uint32(b[1+i]) << (8 * i)
		}
		s := int32(u)
		if n > 0 && n < 4 {
			s = int32(u<<(32-8*n)) >> (32 - 8*n)
		}
		b = b[1+n:]
		usage := u
		if n < 4 {
			usage |= g.page << 16
		}

		switch head &^ 3 {
		// Global items hold until they change.
		case 0x04:
			g.page = u & 0xFFFF
		case 0x14:
			g.min = s
		case 0x24:
			g.max = s
			if s < 0 && g.min >= 0 { // 255 in one byte looks like -1
				g.max = int32(u)
			}
		case 0x74:
			g.size = int(u)
		case 0x84:
			g.report, m.IDs = uint8(u), true
		case 0x94:
			g.count = int(u)
		case 0xA4:
			if len(stack) == 8 {
				return nil, ErrDescriptor
			}
			stack = append(stack, g)
		case 0xB4:
			if len(stack) == 0 {
				return nil, ErrDescriptor
			}
			g, stack = stack[len(stack)-1], stack[:len(stack)-1]

		// Local ones hold until the next main item.
		case 0x08:
			if len(usages) < 256 {
				usages = append(usages, usage)
			}
		case 0x18:
			first, ranged = usage, true
		case 0x28:
			last, ranged = usage, true

		// Main items.
		case 0xA0:
			app := uint32(0)
			if len(apps) > 0 {
				app = apps[len(apps)-1]
			}
			if u == 1 && len(usages) > 0 { // an application
				app = usages[0]
				switch app {
				case Keyboard, PageDesktop<<16 | 0x07:
					app = Keyboard
				}
			}
			apps = append(apps, app)
			usages, ranged = usages[:0], false
		case 0xC0:
			if len(apps) == 0 {
				return nil, ErrDescriptor
			}
			apps = apps[:len(apps)-1]
			usages, ranged = usages[:0], false
		case 0x80, 0x90, 0xB0:
			if g.size > 64 || g.count > 4096 || g.size*g.count > 1<<15 {
				return nil, ErrDescriptor
			}
			app := uint32(0)
			if len(apps) > 0 {
				app = apps[len(apps)-1]
			}
			if head&^3 == 0x90 && app == Keyboard && (ranged && first>>16 == PageLED || len(usages) > 0 && usages[0]>>16 == PageLED) {
				m.LEDs, m.LED = g.report, true
			}
			if head&^3 == 0x80 {
				f := Field{App: app, Report: g.report, Bit: bits[g.report], Size: g.size, Count: g.count,
					Min: g.min, Max: g.max, Array: u&2 == 0, Relative: u&4 != 0}
				bits[g.report] += g.size * g.count
				size := (bits[g.report] + 7) / 8
				if m.IDs {
					size++
				}
				m.Size = max(m.Size, size)
				// Constant ones are padding. Nothing here has more than 32 bits.
				if u&1 == 0 && g.size > 0 && g.size <= 32 && len(m.Fields)+max(len(usages), 1) <= maxFields {
					m.add(f, usages, first, last, ranged)
				}
			}
			usages, ranged = usages[:0], false
		}
	}
	return m, nil
}

// add adds f, or one field for each usage that is listed by itself.
func (m *Map) add(f Field, usages []uint32, first, last uint32, ranged bool) {
	if len(usages) == 0 {
		if !ranged || last < first {
			return
		}
		f.First, f.Last = first, last
		m.fields(f)
		return
	}
	if f.Array {
		// The first value stands for the first usage, and so on. Rows without
		// gaps are enough for keys; lists are for media keys, which nothing
		// here uses.
		for i, u := range usages {
			if u != usages[0]+uint32(i) {
				return
			}
		}
		f.First, f.Last = usages[0], usages[len(usages)-1]
		m.fields(f)
		return
	}
	for i := 0; i < f.Count; i++ {
		one := f
		one.Bit += i * f.Size
		one.Count = 1
		if i == len(usages)-1 { // the last one is for all the rest
			one.Count = f.Count - i
			one.First, one.Last = usages[i], usages[i]
			m.fields(one)
			break
		}
		one.First, one.Last = usages[i], usages[i]
		m.fields(one)
	}
}

func (m *Map) fields(f Field) {
	switch {
	case f.First>>16 == PageKeyboard:
		m.Kind |= IsKeyboard
	case f.App == Mouse && f.First == X && f.Relative:
		m.Kind |= IsMouse
	case (f.App == Gamepad || f.App == Joystick) && f.First>>16 == PageButton:
		m.Kind |= IsGamepad
	case f.App == TouchScreen && f.First == X && !f.Relative && f.Max > f.Min:
		m.Kind |= IsTouch
	}
	m.Fields = append(m.Fields, f)
}

// Value is value i of f in a report without its ID. ok is false if the report
// is too short.
func (f *Field) Value(report []byte, i int) (v int32, ok bool) {
	at := f.Bit + i*f.Size
	if i < 0 || i >= f.Count || at+f.Size > 8*len(report) {
		return 0, false
	}
	var u uint64
	for j := at / 8; j <= (at+f.Size-1)/8; j++ {
		u |= uint64(report[j]) << (8 * (j - at/8))
	}
	u = u >> (at % 8) & (1<<f.Size - 1)
	if f.Min < 0 && u>>(f.Size-1) != 0 {
		u |= ^uint64(0) << f.Size
	}
	return int32(u), true
}

// Usage is what value i of f is about, or 0 for nothing. For an array, v is
// the value.
func (f *Field) Usage(i int, v int32) uint32 {
	u := f.First + uint32(i)
	if f.Array {
		if v < f.Min || v > f.Max {
			return 0
		}
		u = f.First + uint32(v-f.Min)
	}
	if u > f.Last {
		if f.Array {
			return 0
		}
		return f.Last
	}
	return u
}
