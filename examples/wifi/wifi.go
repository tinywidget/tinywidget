// Package wifi is an app that shows the Wi-Fi networks around and joins one.
//
// Its parts run on two goroutines. The app's own builds and changes widgets.
// The worker calls the Radio, which can take many seconds, and hands results
// back with App.Post.
package wifi

import (
	"cmp"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/icons"
)

// signalEvery is how often the page about the connection measures it.
const signalEvery = 5 * time.Second

// screen is the first page: the connection and the networks around.
type screen struct {
	tw.Scaffold
	radio Radio
	jobs  chan func()

	networks []Network // each name once, the strongest first
	busy     bool      // a scan, a join or a disconnect is waiting or running
	spin     *tw.Value[bool]
	header   tw.ListTile
	list     tw.ListView

	state, ip, gateway, signal *tw.Value[string] // for the page about the connection
	watching                   atomic.Bool       // that page is there
}

// New builds the app's screen. It uses the radio as soon as it is shown.
func New(radio Radio) tw.Widget {
	s := &screen{radio: radio, jobs: make(chan func(), 4), spin: tw.NewValue(false)}
	s.state, s.ip, s.gateway, s.signal = tw.NewValue(""), tw.NewValue(""), tw.NewValue(""), tw.NewValue("")
	s.header.OnTap = func() {
		if s.radio.Status().SSID != "" {
			s.App().Push(s.connectionPage())
		}
	}
	s.header.Trailing = &tw.Visibility{Visible: s.spin, Child: &tw.CircularProgressIndicator{Diameter: 48}}
	s.list.ItemBuilder = s.row
	s.AppBar = &tw.AppBar{Title: "Wi-Fi", Actions: []tw.Widget{&tw.IconButton{Icon: icons.Refresh, OnPressed: s.scan}}}
	s.Body = &tw.Column{
		CrossAxisAlignment: tw.CrossAxisStretch,
		Children:           []tw.Widget{&s.header, &tw.Divider{}, &tw.Expanded{Child: &s.list}},
	}
	return s
}

// Mount runs when the app takes the screen in.
func (s *screen) Mount() {
	app := s.App()
	s.radio.OnChange(func() { app.Post(s.showStatus) })
	go s.work(app)
	s.scan()
}

// work runs one job after the other, and measures the signal in between.
func (s *screen) work(app *tw.App) {
	timer := time.NewTimer(signalEvery)
	for {
		timer.Reset(signalEvery)
		select {
		case job := <-s.jobs:
			job()
		case <-timer.C:
		}
		if s.watching.Load() && s.radio.Status().State == Connected {
			dBm, err := s.radio.Signal()
			if err == nil {
				app.Post(func() { s.signal.Set(strconv.Itoa(dBm) + " dBm, " + strength(dBm)) })
			}
		}
	}
}

// start gives the worker a job, unless one is under way already. done gets
// the job's error on the app's goroutine.
func (s *screen) start(job func() error, done func(error)) {
	if s.busy {
		return
	}
	s.busy = true
	s.spin.Set(true)
	app := s.App()
	s.jobs <- func() {
		err := job()
		app.Post(func() {
			s.busy = false
			s.spin.Set(false)
			s.showStatus()
			done(err)
		})
	}
}

func (s *screen) scan() {
	// A scan would disturb a join, also one that the radio began by itself.
	if st := s.radio.Status().State; st == Connecting || st == Reconnecting {
		s.App().ShowSnackBar("Not while connecting")
		return
	}
	var found []Network
	s.start(
		func() (err error) {
			found, err = s.radio.Scan()
			return err
		},
		func(err error) {
			if err != nil {
				s.App().ShowSnackBar("The scan failed: " + err.Error())
				return
			}
			s.networks = tidy(found)
			s.list.ItemCount = len(s.networks)
			s.list.Refresh()
			s.showStatus()
		})
	s.showStatus()
}

// tidy sorts networks by strength, and drops hidden ones and second access
// points of the same network.
func tidy(found []Network) []Network {
	found = slices.Clone(found)
	slices.SortStableFunc(found, func(a, b Network) int { return cmp.Compare(b.Signal, a.Signal) })
	var list []Network
	for _, n := range found {
		if n.SSID != "" && !slices.ContainsFunc(list, func(m Network) bool { return m.SSID == n.SSID }) {
			list = append(list, n)
		}
	}
	return list
}

// showStatus brings everything about the connection up to date.
func (s *screen) showStatus() {
	st := s.radio.Status()
	title, sub := "Not connected", strconv.Itoa(len(s.networks))+" networks nearby"
	switch st.State {
	case Connecting:
		title, sub = "Connecting", st.SSID
	case Connected:
		title, sub = st.SSID, "Connected, "+st.IP
	case Reconnecting:
		title, sub = st.SSID, "Connection lost, trying again"
	case Failed:
		title, sub = "The radio stopped", "Switch the device off and on"
	default:
		switch {
		case s.busy:
			sub = "Please wait"
		case len(s.networks) == 0:
			sub = "No networks found"
		case len(s.networks) == 1:
			sub = "1 network nearby"
		}
	}
	if title != s.header.Title || sub != s.header.Subtitle {
		s.header.Title, s.header.Subtitle = title, sub
		s.header.MarkPaint()
	}

	names := [...]string{"Not connected", "Connecting", "Connected", "Lost, trying again", "Radio stopped"}
	s.state.Set(names[st.State])
	s.ip.Set(orDash(st.IP))
	s.gateway.Set(orDash(st.Gateway))
	if st.State != Connected {
		s.signal.Set("-")
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// row builds a row of the list, or changes one that isn't needed any more.
func (s *screen) row(i int, old tw.Widget) tw.Widget {
	n := s.networks[i]
	r, ok := old.(*row)
	if !ok || r.secure != n.Secure { // children must stay the same
		r = &row{secure: n.Secure}
		r.Leading = &r.bars
		if n.Secure {
			r.Trailing = &tw.Icon{Icon: icons.Lock}
		}
		r.OnTap = func() { s.choose(r.network) }
	}
	r.network = n
	r.Title = n.SSID
	r.bars.Icon = bars(n.Signal)
	return r
}

type row struct {
	tw.ListTile
	network Network
	secure  bool
	bars    tw.Icon
}

func bars(dBm int) *paint.Icon {
	switch {
	case dBm >= -55:
		return icons.Wifi4
	case dBm >= -67:
		return icons.Wifi3
	case dBm >= -78:
		return icons.Wifi2
	}
	return icons.Wifi1
}

func strength(dBm int) string {
	switch bars(dBm) {
	case icons.Wifi4:
		return "strong"
	case icons.Wifi3:
		return "good"
	case icons.Wifi2:
		return "fair"
	}
	return "weak"
}

// choose is a tap on a network in the list.
func (s *screen) choose(n Network) {
	st := s.radio.Status()
	switch {
	case s.busy:
		s.App().ShowSnackBar("One moment, still busy")
	case st.SSID == n.SSID && st.State != Disconnected:
		s.App().Push(s.connectionPage())
	case n.Secure:
		s.App().Push(s.passwordPage(n.SSID))
	default:
		s.connect(n.SSID, "", func(problem string) {
			s.App().ShowDialog(&tw.AlertDialog{
				Title: "Not connected", Text: problem,
				Actions: []tw.Widget{&tw.TextButton{Label: "OK", OnPressed: s.App().Pop}},
			})
		})
	}
}

// connect joins a network while a dialog shows that this takes time. If it
// doesn't work, failed gets the reason, with the page as it was before.
func (s *screen) connect(ssid, password string, failed func(problem string)) {
	if s.busy {
		return
	}
	app := s.App()
	wait := &tw.AlertDialog{
		Title: "Connecting", Persistent: true,
		Content: &tw.Row{Spacing: app.Theme().Px(24), Children: []tw.Widget{
			&tw.CircularProgressIndicator{},
			&tw.Expanded{Child: &tw.Text{Data: "This can take up to a minute.", Style: tw.BodySmall}},
		}},
	}
	app.ShowDialog(wait)
	s.start(
		func() error { return s.radio.Connect(ssid, password) },
		func(err error) {
			if wait.App() != nil { // still there; Escape on a PC closes it
				app.Pop()
			}
			if err != nil {
				failed(explain(err))
				return
			}
			app.PopTo(s)
			app.Push(s.connectionPage())
		})
}

func (s *screen) passwordPage(ssid string) tw.Widget {
	problem := tw.NewValue("")
	field := &tw.TextField{Label: "Password", ObscureText: true, MaxLength: 63, Error: problem}
	send := func() {
		password := field.Controller.Text()
		if len(password) < 8 {
			problem.Set("Wi-Fi passwords have at least 8 characters")
			return
		}
		s.App().Unfocus()
		s.connect(ssid, password, problem.Set)
	}
	field.OnChanged = func(string) { problem.Set("") }
	field.OnSubmitted = func(string) { send() }
	gap := s.App().Theme().Px(24)
	return &tw.Scaffold{
		AppBar: &tw.AppBar{Title: ssid},
		Body: &tw.SingleChildScrollView{Child: &tw.Padding{Padding: tw.All(gap), Child: &tw.Column{
			CrossAxisAlignment: tw.CrossAxisStretch,
			Spacing:            gap,
			Children: []tw.Widget{
				&tw.Text{Data: "This network needs a password."},
				field,
				&tw.FilledButton{Label: "Connect", OnPressed: send},
			},
		}}},
	}
}

// details is the page about the connection.
type details struct {
	tw.Scaffold
	s *screen
}

func (d *details) Mount() {
	d.s.watching.Store(true)
	select {
	case d.s.jobs <- func() {}: // wakes the worker, which measures the signal
	default: // it has something to do, and measures after that
	}
}

func (d *details) Unmount() { d.s.watching.Store(false) }

func (s *screen) connectionPage() tw.Widget {
	s.showStatus()
	line := func(name string, v *tw.Value[string]) tw.Widget {
		return &tw.Column{
			CrossAxisAlignment: tw.CrossAxisStart, MainAxisSize: tw.MainAxisMin,
			Children: []tw.Widget{&tw.Text{Data: name, Style: tw.BodySmall}, &tw.Text{Value: v}},
		}
	}
	result := tw.NewValue("")
	test := func() {
		if s.busy {
			return
		}
		result.Set("Testing")
		var line string
		s.start(
			func() (err error) {
				line, err = s.radio.Test()
				return err
			},
			func(err error) {
				if err != nil {
					line = "The test failed: " + err.Error()
				}
				result.Set(line)
			})
	}
	d := &details{s: s}
	d.AppBar = &tw.AppBar{Title: s.radio.Status().SSID}
	leave := func() {
		s.start(s.radio.Disconnect, func(err error) {
			if err != nil {
				s.App().ShowSnackBar("That didn't work: " + err.Error())
				return
			}
			s.App().PopTo(s)
		})
	}
	px := s.App().Theme().Px
	d.Body = &tw.SingleChildScrollView{Child: &tw.Padding{Padding: tw.All(px(24)), Child: &tw.Column{
		CrossAxisAlignment: tw.CrossAxisStretch,
		Spacing:            px(20),
		Children: []tw.Widget{
			line("State", s.state),
			line("Signal", s.signal),
			line("IP address", s.ip),
			line("Gateway", s.gateway),
			&tw.FilledButton{Label: "Test the connection", OnPressed: test},
			&tw.Text{Value: result},
			&tw.TextButton{Label: "Disconnect", OnPressed: leave},
		},
	}}}
	return d
}
