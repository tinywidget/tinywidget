package widgettest

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
)

// frame is how far the clock moves for each App.Step.
const frame = 16 * time.Millisecond

// Start makes an app that shows root on the screen, with a clock that only
// moves with Tap, TapAt and Wait. So a test never waits for real.
func (s *Screen) Start(root tw.Widget) *tw.App {
	s.app = tw.NewApp(s, s, root)
	s.now = time.Unix(0, 0)
	s.app.Clock = func() time.Time { return s.now }
	s.step()
	return s.app
}

func (s *Screen) step() {
	if s.app == nil {
		panic("widgettest: call Start first")
	}
	s.now = s.now.Add(frame)
	if _, err := s.app.Step(); err != nil {
		panic(err)
	}
}

// Wait lets d go by on the app's clock, such as for a page to slide in, which
// takes less than a second.
func (s *Screen) Wait(d time.Duration) {
	for ; d > 0; d -= frame {
		s.step()
	}
}

// Tap taps the middle of w. It panics if that isn't on the screen.
func (s *Screen) Tap(w tw.Widget) {
	if s.app == nil {
		panic("widgettest: call Start first")
	}
	b := s.app.OnScreen(w)
	x, y := (b.X0+b.X1)/2, (b.Y0+b.Y1)/2
	if w.Base().App() != s.app || x < 0 || x >= s.W || y < 0 || y >= s.H {
		panic("widgettest: Tap on a widget that isn't on the screen")
	}
	s.TapAt(x, y)
}

// TapAt puts the finger down at x, y and lifts it.
func (s *Screen) TapAt(x, y int) {
	s.X, s.Y, s.Down = x, y, true
	s.step()
	s.Down = false
	s.step()
}
