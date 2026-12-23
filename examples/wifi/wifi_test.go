package wifi

import (
	"flag"
	"path/filepath"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/widgettest"
)

var save = flag.String("png", "", "write pictures of the app to this folder")

type tester struct {
	*testing.T
	s     *widgettest.Screen
	app   *tw.App
	now   time.Time
	radio *Fake
	root  *screen
}

func start(t *testing.T) *tester {
	s := widgettest.NewScreen(480, 800)
	radio := &Fake{Delay: 20 * time.Millisecond}
	root := New(radio).(*screen)
	r := &tester{T: t, s: s, now: time.Unix(0, 0), radio: radio, root: root}
	r.app = tw.NewApp(s, s, root)
	r.app.Clock = func() time.Time { return r.now }
	return r
}

func (r *tester) steps(n int) {
	r.Helper()
	for range n {
		r.now = r.now.Add(16 * time.Millisecond)
		if _, err := r.app.Step(); err != nil {
			r.Fatal(err)
		}
	}
}

// until runs the app until ok, and then some, for slides to end.
func (r *tester) until(what string, ok func() bool) {
	r.Helper()
	for range 3000 {
		if ok() {
			r.steps(40)
			return
		}
		r.steps(1)
		time.Sleep(time.Millisecond)
	}
	r.Fatal("waited in vain for: " + what)
}

func (r *tester) idle() { r.Helper(); r.until("the radio", func() bool { return !r.root.busy }) }

func (r *tester) tap(x, y int) {
	r.s.X, r.s.Y, r.s.Down = x, y, true
	r.steps(1)
	r.s.Down = false
	r.steps(1)
}

func (r *tester) shot(name string) {
	if *save != "" {
		if err := r.s.SavePNG(filepath.Join(*save, name+".png")); err != nil {
			r.Error(err)
		}
	}
}

func (r *tester) choose(ssid string) {
	r.Helper()
	for _, n := range r.root.networks {
		if n.SSID == ssid {
			r.root.choose(n)
			return
		}
	}
	r.Fatal("no network " + ssid)
}

func (r *tester) state(want State) {
	r.Helper()
	if got := r.radio.Status().State; got != want {
		r.Errorf("the state is %d, want %d", got, want)
	}
}

func TestTidy(t *testing.T) {
	list := tidy([]Network{{"b", -70, true}, {"", -10, true}, {"a", -50, true}, {"b", -60, true}})
	if len(list) != 2 || list[0].SSID != "a" || list[1].Signal != -60 {
		t.Error(list)
	}
}

func TestJoinWithPassword(t *testing.T) {
	r := start(t)
	r.idle()
	r.shot("1-networks")
	r.tap(200, 190) // the first network
	r.steps(40)
	if !r.app.CanPop() {
		t.Fatal("no password page")
	}
	r.tap(200, 200) // the field
	r.steps(40)
	r.app.Type("short")
	r.app.Press(tw.KeyEnter)
	r.steps(40)
	r.state(Disconnected)
	r.shot("2-too-short")

	r.tap(200, 200)
	r.steps(40)
	r.app.Type("12345") // makes "short12345": long enough, but wrong
	r.steps(1)
	r.shot("3-typing")
	r.app.Press(tw.KeyEnter)
	r.steps(3)
	r.shot("4-connecting")
	r.idle()
	r.state(Disconnected)
	r.shot("5-wrong")

	r.tap(200, 200)
	r.steps(40)
	for range 10 {
		r.app.Press(tw.KeyBackspace)
	}
	r.app.Type("password")
	r.app.Press(tw.KeyEnter)
	r.steps(3)
	r.idle()
	r.state(Connected)
	r.until("a signal", func() bool { return r.root.signal.Get() != "-" })
	r.shot("6-connected")

	go r.radio.Drop()
	r.until("a lost connection", func() bool { return r.root.state.Get() == "Lost, trying again" })
	if r.root.ip.Get() != "-" {
		t.Error("the IP address is still there")
	}
	r.until("the connection", func() bool { return r.root.state.Get() == "Connected" })

	r.app.Pop()
	r.steps(40)
	r.shot("7-networks")
	r.tap(200, 110) // the header leads back
	r.steps(40)
	if !r.root.watching.Load() {
		t.Error("the header doesn't open the connection's page")
	}
	r.app.Pop()
	r.steps(40)
	if r.app.CanPop() || r.root.watching.Load() {
		t.Error("a page is left over")
	}
	if err := r.radio.Disconnect(); err != nil {
		t.Error(err)
	}
}

func TestOpenNetworks(t *testing.T) {
	r := start(t)
	r.idle()
	r.choose("No addresses here")
	r.steps(3)
	r.root.scan() // while busy: nothing
	r.tap(5, 700) // next to the dialog: nothing
	if !r.app.CanPop() {
		t.Error("a tap closed the dialog")
	}
	r.idle()
	r.state(Disconnected)
	r.shot("8-failed")
	if !r.app.CanPop() {
		t.Fatal("nobody is told that it failed")
	}
	r.app.Pop()
	r.steps(5)

	r.choose("Café Zürich")
	r.steps(3)
	r.app.Press(tw.KeyEscape) // someone with a PC closes the dialog
	r.idle()
	r.state(Connected)
	if !r.root.watching.Load() {
		t.Error("not on the connection's page")
	}
	r.app.Pop()
	r.steps(40)
	if r.app.CanPop() {
		t.Error("too many pages")
	}
}

func TestDarkPictures(t *testing.T) {
	r := start(t)
	r.app.SetTheme(&tw.Dark)
	r.idle()
	r.choose("Café Zürich")
	r.steps(3)
	r.idle()
	r.shot("9-dark")
}
