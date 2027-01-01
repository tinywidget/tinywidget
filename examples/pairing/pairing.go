// Package pairing is a page that adds keyboards, mice and game controllers
// over Bluetooth, and shows what they send.
//
// The Bluetooth stack runs on a goroutine of its own and hands its news to the
// app with App.Post.
package pairing

import (
	"errors"
	"strconv"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/ble"
	"github.com/tinywidget/tinywidget/input/hid"
)

// lookFor is how long the page looks for new devices.
const lookFor = time.Minute

// host is what the page needs of a ble.Host.
type host interface {
	Pair(time.Duration)
	Forget()
	State() ble.State
	Run(in *input.Devices) error
}

// events are the functions that a host calls, on its own goroutine.
type events struct {
	changed func()
	passkey func(name, digits string, done bool)
	failed  func(what string, err error)
}

type screen struct {
	tw.Scaffold
	open    func(events) (host, error)
	usb     func(in *input.Devices) error
	in      *input.Devices
	host    host   // nil until the radio runs
	joining string // what the page knows
	problem string // with the last device, or ""

	status, hint   *tw.Value[string]
	button         *tw.Value[string] // its label, or "" if there is none
	busy           *tw.Value[bool]
	asking         *tw.Value[bool] // for the digits
	digits, typeOn *tw.Value[string]
	list           *tw.Value[int] // counts the changes
	event          *tw.Value[string]
}

// Config is what the page needs of a board.
type Config struct {
	// Open starts the radio. It is called on a goroutine once the page is
	// shown, so it can take its time. Without it, the page is about USB only.
	Open func() (ble.Transport, error)
	// Store keeps the paired devices. Without it, they have to be paired again
	// after a restart.
	Store ble.Store
	// USB, if set, runs a USB host. Its devices are on the page, too.
	USB func(in *input.Devices) error
}

// New builds the app's screen.
func New(c Config) tw.Widget {
	if c.Open == nil {
		s := newScreen(nil)
		s.usb = c.USB
		return s
	}
	s := newScreen(func(e events) (host, error) {
		t, err := c.Open()
		if err != nil {
			return nil, err
		}
		h := ble.New(t)
		h.Store = c.Store
		h.OnChange, h.OnPasskey, h.OnError = e.changed, e.passkey, e.failed
		return h, nil
	})
	s.usb = c.USB
	return s
}

func newScreen(open func(events) (host, error)) *screen {
	s := &screen{open: open, in: input.New(),
		status: tw.NewValue("Starting"), hint: tw.NewValue("The radio needs a moment."), button: tw.NewValue(""),
		busy: tw.NewValue(true), asking: tw.NewValue(false), digits: tw.NewValue(""), typeOn: tw.NewValue(""),
		list: tw.NewValue(0), event: tw.NewValue("Press a key, or move something."),
	}
	title := "Bluetooth"
	if open == nil {
		title = "USB"
		s.busy.Set(false)
		s.status.Set("Ready")
		s.hint.Set("Plug in a keyboard, a mouse or a game controller.")
	}
	s.AppBar = &tw.AppBar{Title: title}
	s.Body = &tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
		return &tw.SingleChildScrollView{Child: &tw.Padding{Padding: tw.All(t.Px(24)), Child: &tw.Column{
			CrossAxisAlignment: tw.CrossAxisStretch,
			Spacing:            t.Px(20),
			Children: []tw.Widget{
				&tw.Row{Spacing: t.Px(16), Children: []tw.Widget{
					&tw.Expanded{Child: &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Spacing: t.Px(4), Children: []tw.Widget{
						&tw.Text{Value: s.status, Style: tw.TitleLarge},
						&tw.Text{Value: s.hint},
					}}},
					&tw.Visibility{Visible: s.busy, Child: &tw.CircularProgressIndicator{Diameter: t.Px(48)}},
				}},
				&tw.Visibility{Visible: s.asking, Child: &tw.Card{Padding: tw.All(t.Px(16)), Child: &tw.Column{
					Spacing: t.Px(8),
					Children: []tw.Widget{
						&tw.Text{Value: s.typeOn},
						&tw.Text{Value: s.digits, Style: tw.DisplayLarge},
						&tw.Text{Data: "and then press Enter"},
					},
				}}},
				&tw.ValueListenableBuilder[string]{Value: s.button, Builder: func(_ *tw.Theme, label string, _ tw.Widget) tw.Widget {
					if label == "" {
						return &tw.SizedBox{}
					}
					return &tw.FilledButton{Label: label, OnPressed: s.pair}
				}},
				&tw.ValueListenableBuilder[int]{Value: s.list, Builder: s.devices},
				&tw.Divider{},
				&tw.Text{Data: "Try them", Style: tw.TitleLarge},
				&tw.Text{Value: s.event},
				&tw.TextField{Label: "Type here"},
			},
		}}}
	}}
	return s
}

// Mount runs when the app takes the page in.
func (s *screen) Mount() {
	app := s.App()
	app.AddInput(s.in)
	s.in.OnChange = func() { s.update() } // on the app's goroutine, like the next two
	s.in.OnKey = func(k input.Key, down bool) bool {
		if down {
			s.event.Set("Key " + strconv.Itoa(int(k)))
		}
		return false
	}
	s.in.OnGamepad = func(g *input.Gamepad) bool { s.event.Set(describe(g)); return false }
	if s.open != nil {
		go s.run(app)
	}
	if s.usb != nil {
		go func() {
			if err := s.usb(s.in); err != nil {
				app.Post(func() { s.event.Set("USB stopped: " + err.Error()) })
			}
		}()
	}
}

// run is the goroutine of the Bluetooth stack.
func (s *screen) run(app *tw.App) {
	h, err := s.open(events{
		changed: func() { app.Post(s.update) },
		passkey: func(name, digits string, done bool) {
			app.Post(func() {
				s.typeOn.Set("Type this on " + name)
				if len(digits) == 6 {
					digits = digits[:3] + " " + digits[3:] // two lines on a narrow screen
				}
				s.digits.Set(digits)
				s.asking.Set(!done)
			})
		},
		failed: func(what string, err error) {
			app.Post(func() {
				s.problem = what + ": " + explain(err)
				s.update()
			})
		},
	})
	if err == nil {
		app.Post(func() { s.host = h; s.update() })
		err = h.Run(s.in)
	}
	app.Post(func() {
		s.host = nil
		s.asking.Set(false)
		s.busy.Set(false)
		s.button.Set("")
		s.status.Set("No Bluetooth")
		s.hint.Set("The radio stopped: " + err.Error())
	})
}

func (s *screen) pair() {
	switch {
	case s.host == nil:
	case s.host.State().Pairing:
		s.host.Pair(0)
	default:
		s.problem = ""
		s.host.Pair(lookFor)
	}
}

// update shows what the host is doing.
func (s *screen) update() {
	s.list.Set(s.list.Get() + 1)
	if s.host == nil {
		return
	}
	st := s.host.State()
	if st.Joining != s.joining {
		if s.joining = st.Joining; s.joining != "" {
			s.problem = "" // of the last attempt
		}
	}
	s.busy.Set(st.Pairing || st.Joining != "")
	button := "Stop"
	switch {
	case st.Joining != "":
		s.status.Set("Connecting")
		s.hint.Set(st.Joining)
		button = "" // it is too late to stop
	case st.Pairing:
		s.status.Set("Looking for devices")
		s.hint.Set("Hold the pairing button of the device until its light blinks.")
	default:
		button = "Add a device"
		s.status.Set("Ready")
		s.hint.Set("Keyboards, mice and game controllers with Bluetooth Low Energy")
	}
	if s.problem != "" {
		s.hint.Set(s.problem)
	}
	s.button.Set(button)
}

// devices builds the list of them.
func (s *screen) devices(t *tw.Theme, _ int, _ tw.Widget) tw.Widget {
	c := &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch}
	var paired []string
	if s.host != nil {
		paired = s.host.State().Paired
	}
	there := s.in.List()
	for _, name := range paired {
		text := "Not connected. It comes back when you use it."
		for i, d := range there {
			if d.Name == name {
				text = "Connected, " + kind(d.Kind)
				there = append(there[:i:i], there[i+1:]...) // two may have the same name
				break
			}
		}
		c.Children = append(c.Children, &tw.ListTile{Title: name, Subtitle: text})
	}
	for _, d := range there {
		if !d.Bluetooth {
			c.Children = append(c.Children, &tw.ListTile{Title: d.Name, Subtitle: "Connected by USB, " + kind(d.Kind)})
		}
	}
	if len(paired) == 0 {
		return c
	}
	c.Children = append(c.Children, &tw.Center{Child: &tw.TextButton{Label: "Forget all", OnPressed: func() {
		if s.host != nil {
			s.host.Forget()
		}
	}}})
	return c
}

func kind(k hid.Kind) string {
	switch {
	case k&hid.IsGamepad != 0:
		return "a game controller"
	case k&hid.IsKeyboard != 0 && k&hid.IsMouse != 0:
		return "a keyboard and mouse"
	case k&hid.IsKeyboard != 0:
		return "a keyboard"
	case k&hid.IsMouse != 0:
		return "a mouse"
	case k&hid.IsTouch != 0:
		return "a touchscreen"
	}
	return "something else"
}

var buttonNames = [...]string{"A", "B", "X", "Y", "LB", "RB", "LT", "RT", "Back", "Start", "LS", "RS", "Up", "Down", "Left", "Right", "Home"}

// describe says what is pressed on a controller.
func describe(g *input.Gamepad) string {
	text := "Sticks " + percent(g.LX) + ", " + percent(g.LY) + " and " + percent(g.RX) + ", " + percent(g.RY)
	for i, name := range buttonNames {
		if g.Has(1 << i) {
			text += "  " + name
		}
	}
	return text
}

func percent(v int16) string { return strconv.Itoa(int(v) * 100 / 32767) }

// explain says what went wrong.
func explain(err error) string {
	switch {
	case errors.Is(err, ble.ErrPasskey):
		return "the digits were wrong. Try again."
	case errors.Is(err, ble.ErrPairing):
		return "pairing failed. Try again."
	case errors.Is(err, ble.ErrProfile):
		return "not a keyboard, mouse or controller."
	case errors.Is(err, ble.ErrTimeout), errors.Is(err, ble.ErrGone):
		return "it doesn't answer. Is it on, and near?"
	}
	return err.Error()
}
