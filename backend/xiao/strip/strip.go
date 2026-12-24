// Package strip is an app for a small, wide screen without touch or buttons.
// It is one long page that scrolls by itself and starts again at the end, the
// next time in the other theme.
package strip

import (
	"strconv"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

const (
	glide = 900 * time.Millisecond // from one part to the next
	speed = 40                     // of the list, in pixels a second
)

// parts are as high as the screen; the list of colours comes after them.
var parts = [...]time.Duration{8 * time.Second, 4 * time.Second, 4 * time.Second, 4 * time.Second}

var colors = [...]struct {
	name string
	rgb  uint32
}{
	{"Red", 0xFF0000}, {"Orange", 0xFF8000}, {"Yellow", 0xFFFF00}, {"Green", 0x00FF00},
	{"Cyan", 0x00FFFF}, {"Blue", 0x0000FF}, {"Purple", 0x8000FF}, {"Magenta", 0xFF00FF},
	{"White", 0xFFFFFF}, {"Grey", 0x808080}, {"Black", 0x000000},
}

// Strip is the app. Call Tick before each App.Step.
type Strip struct {
	Widget tw.Widget

	// What a light sensor measures, for the app to show.
	Color       *tw.Value[paint.Color]
	Lux, Kelvin *tw.Value[string]

	h, row           int
	view             *tw.SingleChildScrollView
	seconds, percent *tw.Value[int]
	on, off          *tw.Value[bool]
	began, round     time.Time // the start of the app, and of this time through it
	light            bool      // the theme
}

// New makes the app for a screen h pixels high.
func New(h int) *Strip {
	s := &Strip{
		Color: tw.NewValue(paint.RGB(0, 0, 0)), Lux: tw.NewValue("No sensor"), Kelvin: tw.NewValue(""),
		h: h, seconds: tw.NewValue(0), percent: tw.NewValue(0), on: tw.NewValue(true), off: tw.NewValue(false),
	}
	s.view = &tw.SingleChildScrollView{Child: &tw.Builder{Builder: s.page}}
	s.Widget = &tw.Scaffold{Body: s.view}
	return s
}

func (s *Strip) page(t *tw.Theme) tw.Widget {
	s.row = t.TileHeight
	patch := &tw.Container{BorderRadius: t.CardRadius, Width: t.Px(180)}
	part := func(cross tw.CrossAxisAlignment, w ...tw.Widget) tw.Widget {
		return &tw.SizedBox{Height: s.h, Child: &tw.Padding{Padding: tw.Symmetric(t.Px(24), t.Px(16)), Child: &tw.Row{
			CrossAxisAlignment: cross, Spacing: t.Px(32), Children: w,
		}}}
	}
	lines := func(w ...tw.Widget) tw.Widget {
		return &tw.Expanded{Child: &tw.Column{
			MainAxisSize: tw.MainAxisMin, MainAxisAlignment: tw.MainAxisCenter,
			CrossAxisAlignment: tw.CrossAxisStretch, Spacing: t.Px(8), Children: w,
		}}
	}
	all := []tw.Widget{
		part(tw.CrossAxisStretch,
			&tw.ValueListenableBuilder[paint.Color]{
				Value: s.Color,
				Builder: func(_ *tw.Theme, c paint.Color, _ tw.Widget) tw.Widget {
					patch.Color = c
					return patch
				},
			},
			lines(&tw.Text{Value: s.Lux, Style: tw.TitleLarge}, &tw.Text{Value: s.Kelvin}),
		),
		part(tw.CrossAxisCenter,
			&tw.Text{Value: tw.Map(s.seconds, strconv.Itoa), Style: tw.DisplayLarge},
			lines(&tw.Text{Data: "seconds", Style: tw.TitleLarge}, &tw.Text{Data: "since it started"}),
		),
		part(tw.CrossAxisCenter, lines(
			&tw.Text{Value: tw.Map(s.percent, func(n int) string { return "Level " + strconv.Itoa(n) + "%" }), Style: tw.TitleLarge},
			&tw.LinearProgressIndicator{Value: s.percent},
		)),
		part(tw.CrossAxisCenter,
			&tw.CircularProgressIndicator{}, &tw.Switch{Value: s.on}, &tw.Switch{Value: s.off},
			&tw.Checkbox{Value: s.on}, &tw.Checkbox{Value: s.off},
		),
	}
	for _, c := range colors {
		all = append(all, &tw.ListTile{Title: c.name, Leading: &tw.Container{
			Color: paint.Hex(c.rgb), BorderRadius: t.Px(6), Width: t.Px(120), Height: t.TileHeight - t.Px(12),
		}})
	}
	return &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, MainAxisSize: tw.MainAxisMin, Children: all}
}

// Tick moves everything along.
func (s *Strip) Tick(now time.Time) {
	if s.began.IsZero() {
		s.began, s.round = now, now
	}
	run := now.Sub(s.began)
	s.seconds.Set(int(run / time.Second))
	s.on.Set(run/time.Second%2 == 0)
	s.off.Set(run/time.Second%2 != 0)
	n := int(run / (30 * time.Millisecond) % 200) // up and down again
	s.percent.Set(min(n, 200-n))

	at, done := s.at(now.Sub(s.round))
	s.view.ScrollTo(at)
	if done {
		s.round = now
		s.light = !s.light
		theme := &tw.Dark
		if s.light {
			theme = &tw.Light
		}
		s.view.App().SetTheme(theme)
	}
}

// at is where the page should be after t of a round, and whether that is over.
func (s *Strip) at(t time.Duration) (y int, done bool) {
	for i, stay := range parts {
		if t < stay {
			return i * s.h, false
		}
		if t -= stay; t < glide {
			x := float32(t) / float32(glide)
			return i*s.h + int(x*x*(3-2*x)*float32(s.h)), false
		}
		t -= glide
	}
	list := len(colors)*s.row - s.h
	y = max(int((t-time.Second).Seconds()*speed), 0)
	if y > list+2*speed { // two seconds at the end
		return 0, true
	}
	return len(parts)*s.h + min(y, list), false
}
