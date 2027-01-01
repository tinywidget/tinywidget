package input

import "github.com/tinywidget/tinywidget/input/hid"

// maxFingers is how many fingers of a report count. The app follows one.
const maxFingers = 10

// A touchscreen's report has a place for each finger, with these fields.
const (
	fieldTip = iota
	fieldContact
	fieldX
	fieldY
	touchFields
)

type contact struct {
	id   int32
	down bool
	x, y int // in 1/65536 of the screen
}

// touchReport is what one report says about the fingers.
type touchReport struct {
	n       [touchFields]int // how many fingers have that field
	fingers [maxFingers]contact
}

// field takes a field. The first of a kind is for the first finger, and so on.
func (t *touchReport) field(f *hid.Field, b []byte) {
	kind := 0
	switch f.First {
	case hid.Tip:
		kind = fieldTip
	case hid.Contact:
		kind = fieldContact
	case hid.X:
		kind = fieldX
	case hid.Y:
		kind = fieldY
	default:
		return
	}
	i := t.n[kind]
	v, ok := f.Value(b, 0)
	if i == maxFingers || !ok {
		return
	}
	t.n[kind]++
	c := &t.fingers[i]
	switch kind {
	case fieldTip:
		c.down = v != 0
	case fieldContact:
		c.id = v
	case fieldX:
		c.x = part(f, v)
	case fieldY:
		c.y = part(f, v)
	}
}

// part is where v is between the limits of f, in 1/65536.
func part(f *hid.Field, v int32) int {
	size := int64(f.Max) - int64(f.Min) + 1
	if size <= 1 {
		return 0
	}
	return int(min(max((int64(v)-int64(f.Min))<<16/size, 0), 1<<16-1))
}

// touch is the finger that the app follows: the first one, until it is up.
type touch struct {
	down  bool
	id    int32
	x, y  int
	ended bool // it is up, but others still touch
}

// fingers takes a report with at least one place for a finger.
func (d *Device) fingers(t *touchReport) {
	s := &d.touch
	any, found := false, -1
	for i := range t.n[fieldTip] {
		c := &t.fingers[i]
		any = any || c.down
		// A place that isn't in use may have the number of a finger that is.
		if c.id == s.id && (found < 0 || c.down) {
			found = i
		}
	}
	if !s.down {
		if s.ended = s.ended && any; s.ended || !any {
			return
		}
		for i := range t.n[fieldTip] {
			if c := &t.fingers[i]; c.down {
				s.id, s.ended = c.id, false
				d.Touch(c.x, c.y, true)
				return
			}
		}
	}
	switch {
	case found >= 0 && t.fingers[found].down:
		d.Touch(t.fingers[found].x, t.fingers[found].y, true)
	case found < 0 && t.n[fieldTip] == 1:
		// This screen sends a report for each finger, and it is another one.
	default:
		s.ended = any
		d.Touch(s.x, s.y, false)
	}
}

// Touch says where a finger touches the screen, for a driver without a hid.Map.
// x and y go from 0 at the left and top to 65535.
func (d *Device) Touch(x, y int, down bool) {
	in, s := d.in, &d.touch
	in.mu.Lock()
	defer in.mu.Unlock()
	if d.gone || !down && !s.down || down && s.down && x == s.x && y == s.y {
		return
	}
	s.down, s.x, s.y = down, x, y
	in.add(event{dev: d, kind: eventTouch, a: x, b: y, down: down}, !down)
}

// turn applies TouchTurns.
func (in *Devices) turn(x, y int) (int, int) {
	const end = 1<<16 - 1
	switch in.TouchTurns & 3 {
	case 1:
		return end - y, x
	case 2:
		return end - x, end - y
	case 3:
		return y, end - x
	}
	return x, y
}
