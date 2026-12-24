package tinywidget_test

import (
	"math/rand"
	"strings"
	"testing"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

func box(w, h int) *tw.SizedBox { return &tw.SizedBox{Width: w, Height: h} }

func rect(x0, y0, x1, y1 int) paint.Rect { return paint.Rect{X0: x0, Y0: y0, X1: x1, Y1: y1} }

// layout shows w alone on a 200 x 100 screen and lets the caller look.
func layout(t *testing.T, w tw.Widget) {
	t.Helper()
	s := widgettest.NewScreen(200, 100)
	if _, err := tw.NewApp(s, nil, w).Step(); err != nil {
		t.Fatal(err)
	}
}

func TestLayout(t *testing.T) {
	row := func(r *tw.Row, kids ...tw.Widget) *tw.Row { r.Children = kids; return r }
	col := func(r *tw.Column, kids ...tw.Widget) *tw.Column { r.Children = kids; return r }
	for _, c := range []struct {
		name string
		w    tw.Widget
		want []paint.Rect // of the children
	}{
		{"row starts left, centred across", row(&tw.Row{}, box(30, 20), box(10, 40)),
			[]paint.Rect{rect(0, 40, 30, 60), rect(30, 30, 40, 70)}},
		{"spacing and end", row(&tw.Row{Spacing: 5, MainAxisAlignment: tw.MainAxisEnd}, box(30, 20), box(10, 20)),
			[]paint.Rect{rect(155, 40, 185, 60), rect(190, 40, 200, 60)}},
		{"space between", row(&tw.Row{MainAxisAlignment: tw.MainAxisSpaceBetween}, box(20, 100), box(20, 100), box(20, 100)),
			[]paint.Rect{rect(0, 0, 20, 100), rect(90, 0, 110, 100), rect(180, 0, 200, 100)}},
		{"space evenly", col(&tw.Column{MainAxisAlignment: tw.MainAxisSpaceEvenly}, box(200, 20), box(200, 20)),
			[]paint.Rect{rect(0, 20, 200, 40), rect(0, 60, 200, 80)}},
		{"expanded shares, losing no pixel", row(&tw.Row{CrossAxisAlignment: tw.CrossAxisStretch},
			box(33, 0), &tw.Expanded{Child: box(1, 1)}, &tw.Expanded{Flex: 2, Child: box(1, 1)}),
			[]paint.Rect{rect(0, 0, 33, 100), rect(33, 0, 88, 100), rect(88, 0, 200, 100)}},
		{"spacer pushes", row(&tw.Row{CrossAxisAlignment: tw.CrossAxisStart}, box(10, 10), &tw.Spacer{}, box(20, 10)),
			[]paint.Rect{rect(0, 0, 10, 10), rect(10, 0, 180, 0), rect(180, 0, 200, 10)}},
		{"padding", &tw.Padding{Padding: tw.EdgeInsets{Left: 1, Top: 2, Right: 3, Bottom: 4}, Child: &tw.Container{}},
			[]paint.Rect{rect(1, 2, 197, 96)}},
		{"centre", &tw.Center{Child: box(50, 20)}, []paint.Rect{rect(75, 40, 125, 60)}},
		{"align", &tw.Align{Alignment: tw.BottomRight, Child: box(50, 20)}, []paint.Rect{rect(150, 80, 200, 100)}},
		{"too big is cut to the parent", &tw.Center{Child: box(500, 20)}, []paint.Rect{rect(0, 40, 200, 60)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			layout(t, c.w)
			for i, want := range c.want {
				if got := c.w.ChildAt(i).Base().Bounds(); got != want {
					t.Errorf("child %d is at %v, want %v", i, got, want)
				}
			}
		})
	}
}

func TestTextWrapsAndIsCut(t *testing.T) {
	long := strings.Repeat("word ", 20)
	free := &tw.Text{Data: long}
	layout(t, &tw.Align{Alignment: tw.TopLeft, Child: &tw.SizedBox{Width: 150, Child: free}})
	one := &tw.Text{Data: "word"}
	layout(t, &tw.Center{Child: one})
	if free.Size().H != 100 { // more lines than fit on the screen
		t.Errorf("wrapped text is %v", free.Size())
	}
	cut := &tw.Text{Data: long, MaxLines: 2}
	layout(t, &tw.Center{Child: cut})
	if got, want := cut.Size().H, 2*one.Size().H; got != want {
		t.Errorf("two lines are %d high, want %d", got, want)
	}
}

// page has things that change size, move others, overlap and overflow.
type page struct {
	root    tw.Widget
	texts   []*tw.Value[string]
	buttons []tw.Widget
	tapped  int
}

func newPage(words []string) *page {
	p := &page{}
	for _, w := range words {
		p.texts = append(p.texts, tw.NewValue(w))
	}
	tap := func() { p.tapped++ }
	p.buttons = []tw.Widget{
		&tw.FilledButton{Label: "Go", OnPressed: tap},
		&tw.TextButton{Label: "Text", OnPressed: tap},
		&tw.FilledButton{Label: "Off"},
	}
	p.root = &tw.Scaffold{
		AppBar: &tw.AppBar{Title: "Page"},
		Body: &tw.Padding{Padding: tw.All(7), Child: &tw.Column{Spacing: 3, Children: []tw.Widget{
			&tw.Text{Value: p.texts[0], TextAlign: tw.AlignCenter},
			&tw.Row{Children: []tw.Widget{
				&tw.Container{Color: paint.Hex(0xFFD0A0), BorderRadius: 12, Padding: tw.All(9), Child: &tw.Text{Value: p.texts[1], Style: tw.TitleLarge}},
				&tw.Expanded{Child: &tw.Text{Value: p.texts[2], MaxLines: 1, TextAlign: tw.AlignRight}},
			}},
			&tw.Row{MainAxisAlignment: tw.MainAxisSpaceBetween, Children: p.buttons},
			&tw.Text{Value: p.texts[3], Style: tw.DisplayLarge},
		}}},
	}
	return p
}

// Repainting only what changed must look like painting everything.
func TestPartialPaintMatchesFull(t *testing.T) {
	const w, h = 320, 400
	words := []string{"", "a", "two words", "Größe", "a much longer text that needs lines", "x\ny"}
	rnd := rand.New(rand.NewSource(1))
	texts := []string{"start", "b", "c", "0"}
	p := newPage(texts)
	s := widgettest.NewScreen(w, h)
	app := tw.NewApp(s, s, p.root)
	dark := false
	for round := range 1500 {
		for range rnd.Intn(3) {
			i := rnd.Intn(len(texts))
			texts[i] = words[rnd.Intn(len(words))]
			p.texts[i].Set(texts[i])
		}
		if rnd.Intn(100) == 0 {
			dark = !dark
			if dark {
				app.SetTheme(&tw.Dark)
			} else {
				app.SetTheme(&tw.Light)
			}
		}
		if rnd.Intn(4) == 0 {
			b := p.buttons[rnd.Intn(3)].Base().Bounds()
			s.X, s.Y, s.Down = b.X0+rnd.Intn(80), b.Y0+rnd.Intn(80), !s.Down
		}
		if _, err := app.Step(); err != nil {
			t.Fatal(err)
		}

		fresh := newPage(texts)
		fs := widgettest.NewScreen(w, h)
		fapp := tw.NewApp(fs, fs, fresh.root)
		if dark {
			fapp.SetTheme(&tw.Dark)
		}
		fapp.Step()
		// Give it the same pressed button, by the same finger.
		for i, b := range p.buttons {
			if pressed(b) {
				r := fresh.buttons[i].Base().Bounds()
				fs.X, fs.Y, fs.Down = r.X0+1, r.Y0+1, true
				fapp.Step()
			}
		}
		for i, got := range s.Pixels() {
			if want := fs.Pixels()[i]; got != want {
				t.Fatalf("round %d, texts %q: pixel %d, %d is %04x, want %04x", round, texts, i%w, i/w, got, want)
			}
		}
	}
	if p.tapped == 0 || app.Stats.Pixels > app.Stats.Frames*w*h*9/10 {
		t.Errorf("weak test: %d taps, %d pixels in %d frames", p.tapped, app.Stats.Pixels, app.Stats.Frames)
	}
}

func pressed(w tw.Widget) bool {
	switch b := w.(type) {
	case *tw.FilledButton:
		return b.Pressed()
	case *tw.TextButton:
		return b.Pressed()
	}
	return false
}

func TestFinger(t *testing.T) {
	taps := 0
	b := &tw.FilledButton{Label: "Go", OnPressed: func() { taps++ }}
	s := widgettest.NewScreen(300, 300)
	app := tw.NewApp(s, s, &tw.Center{Child: b})
	app.Step()
	r := b.Bounds()
	finger := func(x, y int, down bool) { s.X, s.Y, s.Down = x, y, down; app.Step() }

	finger(r.X0+5, r.Y0+5, true)
	if !b.Pressed() {
		t.Error("not pressed under a finger")
	}
	finger(r.X0-10, r.Y0-10, true) // slips a little
	finger(r.X0-10, r.Y0-10, false)
	if taps != 1 {
		t.Errorf("%d taps after one", taps)
	}
	finger(r.X0+5, r.Y0+5, true)
	finger(0, 0, true) // changes its mind
	finger(r.X0+5, r.Y0+5, true)
	finger(r.X0+5, r.Y0+5, false)
	finger(0, 0, true) // lands elsewhere and slides on
	finger(r.X0+5, r.Y0+5, true)
	finger(r.X0+5, r.Y0+5, false)
	if taps != 1 || b.Pressed() {
		t.Errorf("%d taps, pressed %v after sliding off and on", taps, b.Pressed())
	}
}

func TestPost(t *testing.T) {
	v := tw.NewValue("a")
	s := widgettest.NewScreen(100, 100)
	app := tw.NewApp(s, s, &tw.Center{Child: &tw.Text{Value: v}})
	app.Step()
	done := make(chan bool)
	go func() { app.Post(func() { v.Set("b") }); close(done) }()
	<-done
	if v.Get() != "a" {
		t.Error("ran too early")
	}
	if drawn, _ := app.Step(); !drawn || v.Get() != "b" {
		t.Error("did not run")
	}
}

func TestFramesDontAllocate(t *testing.T) {
	p := newPage([]string{"some words that wrap around", "b", "a text too long for its line", "7"})
	s := widgettest.NewScreen(320, 400)
	app := tw.NewApp(s, s, p.root)
	app.Step()
	b := p.buttons[0].Base().Bounds()
	s.X, s.Y = b.X0+5, b.Y0+5
	n := 0
	round := func() {
		s.Down = !s.Down
		p.texts[3].Set([]string{"7", "18"}[n%2])
		p.texts[0].Set([]string{"short", "a longer text that needs two lines"}[n%2])
		n++
		app.Step()
	}
	round()
	round()
	if got := testing.AllocsPerRun(100, round); got != 0 {
		t.Errorf("%v allocations a frame", got)
	}
}

// oneBuffer is a display with a single framebuffer.
type oneBuffer struct {
	*widgettest.Screen
	pix   []uint16
	drawn int // pixels in what Show was told
}

func (o *oneBuffer) Back() []uint16 { return o.pix }

func (o *oneBuffer) Show(changed []paint.Rect) error {
	o.drawn = 0
	for _, r := range changed {
		o.drawn += r.Area()
	}
	return nil
}

func TestOneFramebuffer(t *testing.T) {
	const w, h = 200, 100
	value := tw.NewValue("a")
	build := func() tw.Widget {
		return &tw.Scaffold{Body: &tw.Column{Children: []tw.Widget{&tw.Text{Value: value}, &tw.Text{Data: "still"}}}}
	}
	two := widgettest.NewScreen(w, h)
	one := &oneBuffer{Screen: two, pix: make([]uint16, w*h)}
	appOne, appTwo := tw.NewApp(one, one, build()), tw.NewApp(two, two, build())
	for i, s := range []string{"a", "wide", "b", "", "c"} {
		value.Set(s)
		for _, a := range []*tw.App{appOne, appTwo} {
			if _, err := a.Step(); err != nil {
				t.Fatal(err)
			}
		}
		for j, p := range two.Pixels() {
			if one.pix[j] != p {
				t.Fatalf("%q: pixel %d,%d differs from that with two framebuffers", s, j%w, j/w)
			}
		}
		// Nothing is painted again only because it changed the time before.
		if two := area(two.Changed); i == 1 && one.drawn >= two {
			t.Errorf("painted %d pixels, not fewer than %d", one.drawn, two)
		}
	}
}

func area(rs []paint.Rect) (n int) {
	for _, r := range rs {
		n += r.Area()
	}
	return n
}
