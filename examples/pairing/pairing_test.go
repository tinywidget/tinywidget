package pairing

import (
	"errors"
	"flag"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/ble"
	"github.com/tinywidget/tinywidget/input/hid"
	"github.com/tinywidget/tinywidget/widgettest"
)

var save = flag.String("png", "", "write pictures to this folder")

type tester struct {
	*testing.T
	s    *widgettest.Screen
	app  *tw.App
	root *screen
	w    int
}

func start(t *testing.T, w, h int, root *screen) *tester {
	r := &tester{T: t, s: widgettest.NewScreen(w, h), root: root, w: w}
	if w < 480 {
		r.s.Density = &tw.Compact
	}
	r.app = r.s.Start(root)
	return r
}

func (r *tester) until(what string, ok func() bool) {
	r.Helper()
	for range 3000 {
		if _, err := r.app.Step(); err != nil {
			r.Fatal(err)
		}
		if ok() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	r.Fatal("still waiting for", what, "- status:", r.root.status.Get(), r.root.hint.Get())
}

func (r *tester) shot(name string) {
	r.s.Wait(100 * time.Millisecond)
	if *save != "" {
		if err := r.s.SavePNG(filepath.Join(*save, "pairing-"+strconv.Itoa(r.w)+"-"+name+".png")); err != nil {
			r.Error(err)
		}
	}
}

func (r *tester) status(s string) {
	r.Helper()
	r.until(s, func() bool { return r.root.status.Get() == s })
}

func TestPairing(t *testing.T) {
	for _, size := range [][2]int{{480, 800}, {320, 480}, {172, 320}} {
		t.Run(strconv.Itoa(size[0]), func(t *testing.T) {
			// The devices do their next step when the test says so.
			gate := make(chan struct{})
			next := func() { gate <- struct{}{} }
			r := start(t, size[0], size[1], newFake(func(int) { <-gate }, func(time.Time) bool {
				select {
				case <-gate:
					return true
				default:
					return false
				}
			}))
			r.status("Starting")
			next()
			r.status("Ready")
			r.shot("1-ready")
			r.app.Press(tw.KeyTab) // the button, without a touchscreen
			r.app.Press(tw.KeyEnter)
			r.status("Looking for devices")
			r.shot("2-looking")
			next()
			r.until("the digits", func() bool { return r.root.asking.Get() })
			if r.root.digits.Get() != "482 913" || r.root.typeOn.Get() != "Type this on Keyboard K380" {
				t.Error(r.root.digits.Get(), r.root.typeOn.Get())
			}
			r.shot("3-digits")
			next()
			r.until("no digits", func() bool { return !r.root.asking.Get() })
			next()
			r.status("Ready")
			if r.root.asking.Get() || r.root.busy.Get() {
				t.Error("the digits or the circle stay")
			}
			for i := range 3 {
				r.root.pair()
				r.status("Looking for devices")
				next()
				r.status("Connecting")
				next()
				r.status("Ready")
				if i == 1 {
					if h := r.root.hint.Get(); h != "Old Remote: it doesn't answer. Is it on, and near?" {
						t.Error(h)
					}
					r.shot("5-failed")
				}
			}
			if n := len(r.root.host.State().Paired); n != 3 {
				t.Error(n, "devices")
			}
			r.shot("4-paired")
			r.root.pair()
			r.status("Looking for devices")
			r.root.pair() // stops
			r.status("Ready")
			r.root.host.Forget()
			r.until("nothing", func() bool { return len(r.root.host.State().Paired) == 0 && len(r.root.in.List()) == 0 })
		})
	}
}

func TestEvents(t *testing.T) {
	r := start(t, 480, 800, NewFake(0).(*screen))
	r.status("Ready")
	d := r.root.in.Connect(input.Info{Name: "K", Kind: hid.IsKeyboard}, nil)
	d.Keys(0, []input.Key{4})
	r.until("the key", func() bool { return r.root.event.Get() == "Key 4" })
	d = r.root.in.Connect(input.Info{Name: "G", Kind: hid.IsGamepad}, nil)
	d.Pad(input.Gamepad{Buttons: input.A | input.Home, LX: 32767, RY: -16384})
	r.until("the controller", func() bool { return r.root.event.Get() == "Sticks 100, 0 and 0, -50  A  Home" })
	d = r.root.in.Connect(input.Info{Name: "M", Kind: hid.IsMouse}, nil)
	d.Mouse(0, 1, 0, 0)
	d.Mouse(0, 60, -130, 0)
	r.shot("6-arrow")
}

func TestNoRadio(t *testing.T) {
	r := start(t, 480, 800, New(Config{
		Open: func() (ble.Transport, error) { return nil, errors.New("no chip") },
		USB: func(in *input.Devices) error {
			in.Connect(input.Info{Name: "Wired mouse", Kind: hid.IsMouse}, nil)
			return errors.New("unplugged")
		},
	}).(*screen))
	r.status("No Bluetooth")
	if r.root.busy.Get() || r.root.button.Get() != "" || r.root.hint.Get() != "The radio stopped: no chip" {
		t.Error(r.root.hint.Get())
	}
	r.until("the end of USB", func() bool { return r.root.event.Get() == "USB stopped: unplugged" })
	r.shot("no-radio")
}

func TestUSBOnly(t *testing.T) {
	root := New(Config{USB: func(in *input.Devices) error {
		in.Connect(input.Info{Name: "Mouse", Kind: hid.IsMouse}, nil)
		return errors.New("no more")
	}}).(*screen)
	r := start(t, 480, 800, root)
	r.until("the mouse", func() bool { return len(root.in.List()) == 1 })
	r.until("the end", func() bool { return root.event.Get() == "USB stopped: no more" })
	r.status("Ready")
	if root.button.Get() != "" || root.busy.Get() {
		t.Error("it offers Bluetooth")
	}
	r.shot("usb")
}
