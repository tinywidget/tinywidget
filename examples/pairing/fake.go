package pairing

import (
	"slices"
	"sync"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/ble"
	"github.com/tinywidget/tinywidget/input/hid"
)

// NewFake builds the screen with pretend devices, for a PC and for tests. They
// turn up one after the other: a keyboard that wants digits, a mouse, one that
// fails and a controller. wait is how long each step takes.
func NewFake(wait time.Duration) tw.Widget {
	return newFake(func(n int) { time.Sleep(time.Duration(n) * wait) },
		func(since time.Time) bool { return time.Since(since) >= wait })
}

func newFake(step func(n int), found func(since time.Time) bool) *screen {
	return newScreen(func(e events) (host, error) {
		step(1)
		return &fake{events: e, step: step, found: found}, nil
	})
}

type fake struct {
	events
	step  func(n int)                // waits for so many steps
	found func(since time.Time) bool // a device has turned up

	mu     sync.Mutex
	state  ble.State
	until  time.Time
	forget bool
}

func (f *fake) Pair(d time.Duration) { f.mu.Lock(); f.until = time.Now().Add(d); f.mu.Unlock() }
func (f *fake) Forget()              { f.mu.Lock(); f.forget = true; f.mu.Unlock() }

func (f *fake) State() ble.State {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.state
	s.Paired = slices.Clone(s.Paired)
	return s
}

func (f *fake) set(change func(s *ble.State)) {
	f.mu.Lock()
	change(&f.state)
	f.mu.Unlock()
	f.changed()
}

func (f *fake) Run(in *input.Devices) error {
	turn := 0
	var there []*input.Device
	var since time.Time
	for {
		time.Sleep(20 * time.Millisecond)
		f.mu.Lock()
		pairing, was, forget := time.Now().Before(f.until), f.state.Pairing, f.forget
		f.forget = false
		f.mu.Unlock()
		if forget {
			for _, d := range there {
				d.Close()
			}
			there = nil
			f.set(func(s *ble.State) { s.Paired = nil })
		}
		if pairing != was {
			since = time.Now()
			f.set(func(s *ble.State) { s.Pairing = pairing })
		}
		if !pairing || !f.found(since) {
			continue
		}
		info := []input.Info{
			{Name: "Keyboard K380", Kind: hid.IsKeyboard, Bluetooth: true},
			{Name: "M720 Triathlon", Kind: hid.IsMouse, Bluetooth: true},
			{Name: "Old Remote", Bluetooth: true},
			{Name: "Xbox Wireless Controller", Kind: hid.IsGamepad, Bluetooth: true},
		}[turn%4]
		turn++
		f.set(func(s *ble.State) { s.Joining = info.Name })
		if info.Kind == hid.IsKeyboard {
			f.passkey(info.Name, "482913", false)
			f.step(3)
			f.passkey(info.Name, "", true)
		}
		f.step(1)
		if info.Kind == 0 {
			f.failed(info.Name, ble.ErrTimeout)
		} else {
			there = append(there, in.Connect(info, nil))
		}
		f.Pair(0)
		f.set(func(s *ble.State) {
			s.Joining = ""
			s.Pairing = false
			if info.Kind != 0 {
				s.Paired = append(s.Paired, info.Name)
			}
		})
	}
}
