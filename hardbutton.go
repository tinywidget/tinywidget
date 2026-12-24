package tinywidget

import "time"

// hardButton is a button on the device.
type hardButton struct {
	key     Key
	pressed func() bool
	down    bool
	since   time.Time // when down changed
	repeat  time.Time // when to press the key again
}

const (
	bounceTime        = 20 * time.Millisecond // contacts chatter for a moment
	buttonRepeatEvery = 100 * time.Millisecond
)

// AddButton lets a button on the device work as a key. pressed tells whether
// it is held down, and is asked in every round. For one that connects a pin
// to ground:
//
//	pin.Configure(machine.PinConfig{Mode: machine.PinInputPullup})
//	app.AddButton(tw.KeyDown, func() bool { return !pin.Get() })
//
// Three are enough for everything: KeyShiftTab, KeyTab and KeyEnter. Four
// arrows, KeyEnter and KeyEscape are more comfortable. Keys that move or
// delete repeat while they are held.
func (a *App) AddButton(k Key, pressed func() bool) {
	a.buttons = append(a.buttons, hardButton{key: k, pressed: pressed})
}

func (a *App) readButtons(now time.Time) {
	for i := range a.buttons {
		b := &a.buttons[i]
		down := b.pressed()
		switch {
		case down != b.down && now.Sub(b.since) >= bounceTime:
			b.down, b.since, b.repeat = down, now, now.Add(repeatAfter)
			if down {
				a.PressButton(b.key)
			}
		case down && b.down && b.key != KeyEnter && b.key != KeyEscape && !now.Before(b.repeat):
			b.repeat = now.Add(buttonRepeatEvery)
			a.PressButton(b.key)
		}
	}
}

// picked is the key that the buttons are at.
func (k *keyboard) picked() keySpot { return k.find(k.pick.X, k.pick.Y) }

// button handles a button while the keyboard is up. It returns false for keys
// that mean the same as without it.
func (k *keyboard) button(key Key) bool {
	if !k.up || key == KeyBackspace || key == KeyEscape {
		return false
	}
	if k.app.input != inputButtons { // the first one shows where it is
		k.app.setInput(inputButtons)
		return true
	}
	s := k.picked()
	at := 0
	for i := range k.keys {
		if k.keys[i] == s {
			at = i
		}
	}
	rowH := k.sizes[0]
	switch key {
	case KeyEnter:
		if s.r == keyDelete {
			k.app.edit(KeyBackspace)
		}
		k.act(s.r, k.app.last)
		return true
	case KeyUp, KeyDown: // straight, past keys of other widths
		row := s.row + 1
		if key == KeyUp {
			row = s.row + 3
		}
		k.pick.Y = k.sizes[1] + row%4*rowH + rowH/2
	case KeyTab, KeyShiftTab:
		step := 1
		if key == KeyShiftTab {
			step = len(k.keys) - 1
		}
		k.pickKey(k.keys[(at+step)%len(k.keys)])
	case KeyLeft, KeyRight: // round and round in the row
		first, last := at, at
		for first > 0 && k.keys[first-1].row == s.row {
			first--
		}
		for last < len(k.keys)-1 && k.keys[last+1].row == s.row {
			last++
		}
		n := last - first + 1
		step := 1
		if key == KeyLeft {
			step = n - 1
		}
		k.pickKey(k.keys[first+(at-first+step)%n])
	}
	k.paint(s.at)
	k.paint(k.picked().at)
	return true
}

func (k *keyboard) pickKey(s keySpot) {
	k.pick.X, k.pick.Y = (s.at.X0+s.at.X1)/2, (s.at.Y0+s.at.Y1)/2
}
