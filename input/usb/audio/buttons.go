package audio

import (
	"time"

	"github.com/tinywidget/tinywidget/input/usb"
)

const (
	repeatAfter = 400 * time.Millisecond
	repeatEvery = 120 * time.Millisecond
)

// Buttons has f called for each press of a button on the loudspeaker, and again and
// again while one for the volume is held down. They do nothing by themselves. Call it
// where Open may be called. It returns false if the loudspeaker has no buttons that it
// knows.
func (s *Speaker) Buttons(f func(b Button)) bool {
	// The endpoints, from the configuration descriptor.
	var number uint8
	var report int
	for b := s.dev.Config(); len(b) >= 2 && b[0] >= 2 && int(b[0]) <= len(b); b = b[b[0]:] {
		switch {
		case b[1] == 4 && b[0] >= 9:
			number, report = b[2], 0
		case b[1] == 0x21 && b[0] >= 9:
			report = int(b[7]) | int(b[8])<<8
		case b[1] == 5 && b[0] >= 7 && report > 0 && report <= 4096 && b[2]&0x80 != 0 && b[3]&3 == 3:
			d := make([]byte, report)
			n, err := s.dev.ControlIn(0x01, 6, 0x2200, uint16(number), d)
			if err != nil {
				continue
			}
			if list := parseHID(d[:n]); len(list) > 0 {
				s.listen(s.dev.Listen(b[2], int(b[4])), int(b[4]), list, f)
				return true
			}
		}
	}
	return false
}

func (s *Speaker) listen(l *usb.Listener, size int, list []field, f func(b Button)) {
	b := make([]byte, min(size, 64))
	var down Button
	var again, next time.Time
	s.dev.Each = func(now time.Time) {
		if now.Before(next) {
			return
		}
		next = now.Add(8 * time.Millisecond)
		if n, err := l.Read(b); err == nil {
			is := pressed(list, b[:n])
			if is != down && is != 0 {
				f(is)
				again = now.Add(repeatAfter)
			}
			down = is
		}
		if (down == Louder || down == Softer) && now.After(again) {
			f(down)
			again = now.Add(repeatEvery)
		}
	}
}
