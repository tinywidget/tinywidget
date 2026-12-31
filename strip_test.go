package tinywidget_test

import (
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

// stripScreen paints in strips. Like DMA, it copies one only when it has to.
type stripScreen struct {
	*widgettest.Screen
	pix   [2][480 * 7]uint16
	now   int
	later func()
	n     int
}

func (s *stripScreen) NewLayer(w, h int) []uint16    { return make([]uint16, w*h) }
func (s *stripScreen) Flush(paint.Image, paint.Rect) {}
func (s *stripScreen) Copy(dst paint.Image, x, y int, src paint.Image, from paint.Rect) error {
	if s.later != nil {
		panic("a copy while a strip is on its way")
	}
	for i := range from.H() {
		copy(dst.Pix[(y+i)*dst.W+x:][:from.W()], src.Pix[(from.Y0+i)*src.W+from.X0:])
	}
	return nil
}
func (s *stripScreen) Strip() []uint16 { return s.pix[s.now][:] }
func (s *stripScreen) CopyStrip(dst paint.Image, x, y int, strip paint.Image) error {
	s.WaitStrip()
	s.now = 1 - s.now
	s.n++
	s.later = func() {
		s.later = nil
		s.Copy(dst, x, y, strip, paint.Rect{X1: strip.W, Y1: strip.H})
		clear(strip.Pix) // whoever still needs it finds out
	}
	return nil
}
func (s *stripScreen) WaitStrip() error {
	if s.later != nil {
		s.later()
	}
	return nil
}

// ring is a screen with any number of framebuffers.
type ring struct {
	*widgettest.Screen
	pix [][]uint16
	now int
}

func (r *ring) Back() []uint16          { return r.pix[r.now%len(r.pix)] }
func (r *ring) Show([]paint.Rect) error { r.now++; return nil }

func TestBuffers(t *testing.T) {
	for n := 1; n <= 4; n++ {
		r := &ring{Screen: widgettest.NewScreen(120, 200)}
		for range n {
			r.pix = append(r.pix, make([]uint16, 120*200))
		}
		plain := widgettest.NewScreen(120, 200)
		var apps [2]*tw.App
		var values [2][5]*tw.Value[bool]
		for k, d := range []tw.Display{plain, r} {
			col := &tw.Column{}
			for i := range values[k] {
				values[k][i] = tw.NewValue(false)
				col.Children = append(col.Children, &tw.SizedBox{Height: 40, Child: &tw.Checkbox{Value: values[k][i]}})
			}
			apps[k] = tw.NewApp(d, nil, col)
		}
		for step := range 40 {
			for k, a := range apps {
				if v := values[k][step*step%5]; step > 0 {
					v.Set(!v.Get())
				}
				if _, err := a.Step(); err != nil {
					t.Fatal(err)
				}
			}
			got := r.pix[(r.now-1)%n]
			for i, p := range plain.Pixels() {
				if got[i] != p {
					t.Fatalf("%d framebuffers, frame %d: pixel %d, %d is old", n, step, i%120, i/120)
				}
			}
		}
	}
}

func TestStrips(t *testing.T) {
	page := func() tw.Widget {
		list := &tw.ListView{ItemCount: 40, ItemBuilder: func(i int, _ tw.Widget) tw.Widget { return &tw.ListTile{Title: "Row"} }}
		blue := &tw.Container{Color: paint.Hex(0x2040A0), Child: &tw.Center{Child: &tw.Text{Data: "On blue, and long enough for more lines than one", Color: paint.Hex(0xFFFFFF)}}}
		pages := &tw.PageView{Children: []tw.Widget{blue, &tw.Text{Data: "Second"}}}
		return &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Children: []tw.Widget{&tw.SizedBox{Height: 300, Child: pages}, &tw.Expanded{Child: list}}}
	}
	plain := widgettest.NewScreen(480, 800)
	strips := &stripScreen{Screen: widgettest.NewScreen(480, 800)}
	now := time.Unix(0, 0)
	run := func(d tw.Display, p tw.Pointer) *tw.App {
		a := tw.NewApp(d, p, page())
		a.Clock = func() time.Time { return now }
		return a
	}
	a, b := run(plain, plain), run(strips, strips)
	for i := range 200 {
		x, y, down := 400-i%50*8, 200, i%50 < 20
		if i >= 100 {
			x, y = 200, 700-i%50*15
		}
		plain.X, plain.Y, plain.Down = x, y, down
		strips.X, strips.Y, strips.Down = x, y, down
		if i == 150 {
			a.Push(page())
			b.Push(page())
		}
		now = now.Add(16 * time.Millisecond)
		for _, app := range []*tw.App{a, b} {
			if _, err := app.Step(); err != nil {
				t.Fatal(err)
			}
		}
		for j, p := range plain.Pixels() {
			if strips.Pixels()[j] != p {
				t.Fatalf("frame %d: pixel %d, %d differs", i, j%480, j/480)
			}
		}
	}
	if strips.n == 0 {
		t.Error("nothing was painted in strips")
	}
}
