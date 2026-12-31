package input

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
)

// Layout says what the keys of a keyboard type. Each of its strings has a
// character for each key from KeyA on: the letters, 1 to 0, five blanks, the
// keys with symbols, and last the one that some keyboards have next to the
// left Shift. A blank stands for nothing. See US.
type Layout struct {
	Plain, Shift, AltGr string
}

// US is the layout of keyboards in the United States.
var US = Layout{
	Plain: "abcdefghijklmnopqrstuvwxyz1234567890     -=[]\\\\;'`,./\\",
	Shift: "ABCDEFGHIJKLMNOPQRSTUVWXYZ!@#$%^&*()     _+{}||:\"~<>?|",
}

// UK is the one of the United Kingdom.
var UK = Layout{
	Plain: "abcdefghijklmnopqrstuvwxyz1234567890     -=[]##;'`,./\\",
	Shift: "ABCDEFGHIJKLMNOPQRSTUVWXYZ!\"£$%^&*()     _+{}~~:@¬<>?|",
	AltGr: "á   é   í     ó     ú        €                          ",
}

// pad is what the number block types, from 0x54 on. It always works as if Num
// Lock were on.
const pad = "/*-+\n1234567890."

// nonUS is the key next to the left Shift that US keyboards don't have, and
// layoutNonUS its place in a Layout, after the other keys.
const (
	nonUS       = 0x64
	layoutNonUS = 0x39 - 4
)

func (l *Layout) char(k Key, shift, altGr bool) rune {
	at := int(k) - int(KeyA)
	if k == nonUS {
		at = layoutNonUS
	} else if k > 0x38 {
		return 0
	}
	s := l.Plain
	if altGr {
		s = l.AltGr
	} else if shift {
		s = l.Shift
	}
	for _, r := range s {
		if at == 0 {
			if r == ' ' {
				return 0
			}
			return r
		}
		at--
	}
	return 0
}

// Held keys repeat as those on a PC do.
const (
	repeatAfter = 450 * time.Millisecond
	repeatEvery = 45 * time.Millisecond
)

type keyRepeat struct {
	key  Key // 0 if none is held
	dev  *Device
	next time.Time
}

func (r *keyRepeat) tick(in *Devices, a *tw.App, now time.Time) {
	if r.key == 0 || now.Before(r.next) {
		return
	}
	// One for a round at most, so that a slow app doesn't fall behind.
	r.next = now.Add(repeatEvery)
	in.press(a, r.key, true)
}

// held is whether any keyboard has k down.
func (in *Devices) held(k Key) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, d := range in.list {
		if d.held[k/32]>>(k%32)&1 != 0 {
			return true
		}
	}
	return false
}

func (in *Devices) key(a *tw.App, d *Device, k Key, down bool, now time.Time) {
	if bit := uint32(1) << (k % 32); down {
		d.held[k/32] |= bit
	} else {
		d.held[k/32] &^= bit
		if in.keys.key == k && in.keys.dev == d {
			in.keys = keyRepeat{}
		}
	}
	if in.OnKey != nil && in.OnKey(k, down) || !down {
		return
	}
	switch {
	case k >= KeyCtrl:
		return // it only changes what others do
	case k == KeyCapsLock:
		in.caps = !in.caps
		in.mu.Lock()
		for _, o := range in.list {
			o.wantLights &^= 2
			if in.caps {
				o.wantLights |= 2
			}
		}
		in.mu.Unlock()
		return
	}
	if !d.typed { // some mice have a keyboard's descriptor, too
		d.typed = true
		a.HasKeyboard(true)
	}
	in.keys = keyRepeat{key: k, dev: d, next: now.Add(repeatAfter)}
	in.press(a, k, false)
}

// press does what k means. again is true while it is held.
func (in *Devices) press(a *tw.App, k Key, again bool) {
	shift := in.held(KeyShift) || in.held(KeyRightShift)
	ctrl := in.held(KeyCtrl) || in.held(KeyRightCtrl)
	alt := in.held(KeyAlt) || in.held(KeyMeta) || in.held(KeyRightMeta)
	altGr := in.held(KeyAltGr)
	if ctrl || alt {
		return // shortcuts are for OnKey
	}
	switch k {
	case KeyEnter, KeyPadEnter:
		if !again {
			a.Press(tw.KeyEnter)
		}
	case KeyEscape:
		if !again {
			a.Press(tw.KeyEscape)
		}
	case KeyBackspace:
		a.Press(tw.KeyBackspace)
	case KeyTab:
		if shift {
			a.Press(tw.KeyShiftTab)
		} else {
			a.Press(tw.KeyTab)
		}
	case KeyLeft:
		a.Press(tw.KeyLeft)
	case KeyRight:
		a.Press(tw.KeyRight)
	case KeyUp:
		a.Press(tw.KeyUp)
	case KeyDown:
		a.Press(tw.KeyDown)
	case KeyPageUp, KeyPageDown:
		dy := a.Theme().TileHeight * 5
		if k == KeyPageUp {
			dy = -dy
		}
		a.ScrollMouse(dy)
	case KeySpace:
		// A held space bar types more spaces, but presses a button only once.
		if !again || a.Typing() {
			a.Type(" ")
		}
	default:
		if k >= 0x54 && int(k)-0x54 < len(pad) {
			a.Type(pad[k-0x54:][:1])
			return
		}
		l := in.Layout
		if l == nil {
			l = &US
		}
		r := l.char(k, shift, altGr)
		if in.caps {
			// Caps Lock is for letters only.
			if low := l.char(k, false, altGr); low != l.char(k, true, altGr) && isLetter(low) {
				r = l.char(k, !shift, altGr)
			}
		}
		if r != 0 {
			a.Type(string(r))
		}
	}
}

// isLetter knows small letters up to ÿ, which is as far as the fonts go.
func isLetter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 0xDF && r != 0xF7 && r <= 0xFF }
