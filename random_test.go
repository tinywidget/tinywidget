package tinywidget_test

import (
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

type bandScreen struct {
	*widgettest.Screen
	band, pix []uint16
}

func (b *bandScreen) Band() []uint16 {
	for i := range b.band {
		b.band[i] = 0xBEEF
	}
	return b.band
}
func (b *bandScreen) ShowBand(pix []uint16, r paint.Rect) error {
	for y := range r.H() {
		copy(b.pix[(r.Y0+y)*b.W+r.X0:][:r.W()], pix[y*r.W():])
	}
	return nil
}

// randomRun is a screen that TestRandom does things to.
type randomRun struct {
	pixels func() []uint16
	t      *testing.T
	s      *widgettest.Screen
	app    *tw.App
	now    time.Time
	log    []string
}

func (f *randomRun) step(dt time.Duration) {
	f.now = f.now.Add(dt)
	if _, err := f.app.Step(); err != nil {
		f.t.Fatal(err)
	}
}

func (f *randomRun) same() bool {
	f.step(0)
	f.step(0)
	f.step(0)
	before := append([]uint16(nil), f.pixels()...)
	f.app.RepaintAll()
	f.step(0)
	x0, y0, x1, y1, n := 1<<30, 1<<30, -1, -1, 0
	for i, p := range f.pixels() {
		if p != before[i] {
			x, y := i%f.s.W, i/f.s.W
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			n++
		}
	}
	if n > 0 {
		f.t.Errorf("%d pixels differ in %d,%d-%d,%d after: %v", n, x0, y0, x1, y1, f.log[max(len(f.log)-14, 0):])
		return false
	}
	return true
}

func randomOnce(t *testing.T, seed int64, mode, kind int) bool {
	rng := rand.New(rand.NewSource(seed))
	const W, H = 240, 400
	texts := []*tw.Value[string]{tw.NewValue("alpha"), tw.NewValue("beta gamma"), tw.NewValue("x")}
	vis := []*tw.Value[bool]{tw.NewValue(true), tw.NewValue(false), tw.NewValue(true)}
	nums := []*tw.Value[int]{tw.NewValue(40), tw.NewValue(10)}
	cols := tw.NewValue(paint.Hex(0x884422))
	pct := tw.NewValue(30)
	var app *tw.App
	words := []string{"a", "hello world", "a much longer text that has to wrap around the screen at least once", "", "Zwölf\nBoxkämpfer"}

	mkStrip := func() tw.Widget {
		row := &tw.Row{Spacing: 6}
		for i := range 8 {
			row.Children = append(row.Children, &tw.Card{Padding: tw.All(8), Child: &tw.Column{MainAxisSize: tw.MainAxisMin, Children: []tw.Widget{
				&tw.Text{Data: fmt.Sprint("cell ", i)}, &tw.Text{Value: texts[i%3]},
			}}})
		}
		return &tw.SingleChildScrollView{ScrollDirection: tw.Horizontal, Child: row}
	}
	extra := &tw.Column{Children: []tw.Widget{&tw.Text{Data: "one"}}}
	body := &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Spacing: 4, Children: []tw.Widget{
		&tw.Text{Value: texts[0], Style: tw.TitleLarge},
		&tw.Visibility{Visible: vis[0], Child: &tw.Container{Color: paint.Hex(0x2244AA), Height: 30, Child: &tw.Text{Value: texts[1]}}},
		&tw.Row{Children: []tw.Widget{
			&tw.Expanded{Child: &tw.Text{Value: texts[2], MaxLines: 2}},
			&tw.Switch{Value: vis[1]},
			&tw.Checkbox{Value: vis[2]},
		}},
		&tw.Visibility{Visible: vis[1], Child: mkStrip()},
		&tw.ValueListenableBuilder[int]{Value: nums[0], Builder: func(_ *tw.Theme, n int, child tw.Widget) tw.Widget {
			if n%3 == 0 {
				return &tw.Card{Padding: tw.All(n % 17), Child: child}
			}
			if n%3 == 1 {
				return &tw.SizedBox{Height: 20 + n%50}
			}
			return &tw.Row{Children: []tw.Widget{&tw.SizedBox{Width: n % 60}, child}}
		}, Child: &tw.FilledButton{Label: "Kept", OnPressed: func() { nums[1].Set(nums[1].Get() + 7) }}},
		&tw.AnimatedValueListenableBuilder[int]{Value: nums[1], Builder: func(_ *tw.Theme, n int, _ tw.Widget) tw.Widget {
			return &tw.Container{Color: paint.Hex(0x22AA44), Height: 10 + n%40, Width: 20 + n%150}
		}},
		&tw.AnimatedValueListenableBuilder[paint.Color]{Value: cols, Builder: func(_ *tw.Theme, c paint.Color, _ tw.Widget) tw.Widget {
			return &tw.Container{Color: c, Height: 24, BorderRadius: 8}
		}},
		&tw.Stack{Children: []tw.Widget{
			&tw.Container{Color: paint.Hex(0xAA2222), Height: 60, Width: 200},
			&tw.Padding{Padding: tw.EdgeInsets{Left: 30, Top: 10}, Child: &tw.Visibility{Visible: vis[2], Child: &tw.Container{Color: paint.Hex(0x22AAAA), Height: 40, Width: 100, Child: &tw.Text{Value: texts[0]}}}},
			&tw.Align{Alignment: tw.BottomRight, Child: &tw.Container{Color: paint.Hex(0x1144FF).WithOpacity(50), Height: 30, Width: 80}},
		}},
		&tw.LinearProgressIndicator{Value: pct},
		extra,
		&tw.TextField{Label: "Name"},
		&tw.ListTile{Title: "Tile", Subtitle: "sub", Trailing: &tw.Switch{Value: vis[0]}, OnTap: func() { app.ShowSnackBar("tapped") }},
		&tw.Text{Value: texts[1]},
		&tw.Container{Color: paint.Hex(0x777777), Height: 200},
		&tw.TextButton{Label: "Dialog", OnPressed: func() {
			app.ShowDialog(&tw.AlertDialog{Title: "T", Text: "Some text", Content: &tw.Text{Value: texts[2]}, Actions: []tw.Widget{&tw.TextButton{Label: "OK", OnPressed: func() { app.Pop() }}}})
		}},
	}}
	var root tw.Widget
	var list *tw.ListView
	switch kind {
	case 0:
		root = &tw.Scaffold{AppBar: &tw.AppBar{Title: "Fuzz"}, Body: &tw.SingleChildScrollView{Child: &tw.Padding{Padding: tw.All(8), Child: body}}}
	case 1:
		body.Children = append(body.Children[:9:9], extra)
		root = &tw.Scaffold{AppBar: &tw.AppBar{Title: "Fuzz"}, Body: &tw.Padding{Padding: tw.All(8), Child: body}}
	case 2:
		list = &tw.ListView{ItemCount: 40, Separated: true, ItemBuilder: func(i int, old tw.Widget) tw.Widget {
			return &tw.ListTile{Title: fmt.Sprint("Row ", i), Leading: &tw.Checkbox{Value: vis[i%3]}, Trailing: &tw.SizedBox{Width: 60, Height: 30, Child: &tw.Text{Value: texts[i%3], MaxLines: 1}}, OnTap: func() { nums[0].Set(i) }}
		}}
		root = &tw.Scaffold{AppBar: &tw.AppBar{Title: "Fuzz"}, Body: &tw.Column{Children: []tw.Widget{
			&tw.Text{Value: texts[0]},
			&tw.Visibility{Visible: vis[0], Child: &tw.Container{Color: paint.Hex(0x2244AA), Height: 30}},
			&tw.Expanded{Child: list},
			&tw.Visibility{Visible: vis[1], Child: &tw.FilledButton{Label: "Below", OnPressed: func() {}}},
		}}}
	}
	s := widgettest.NewScreen(W, H)
	f := &randomRun{t: t, s: s, now: time.Unix(0, 0)}
	f.pixels = s.Pixels
	switch mode {
	case 0:
		app = tw.NewApp(s, s, root)
	case 1:
		app = tw.NewApp(&stripScreen{Screen: s}, s, root)
	case 2:
		b := &bandScreen{s, make([]uint16, W*24), make([]uint16, W*H)}
		f.pixels = func() []uint16 { return b.pix }
		app = tw.NewApp(b, s, root)
	}
	f.app = app
	app.Clock = func() time.Time { return f.now }
	f.step(16 * time.Millisecond)
	ok := true
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("seed %d kind %d PANIC %v after %v", seed, kind, r, f.log[max(len(f.log)-12, 0):])
				ok = false
			}
		}()
		for i := 0; i < 120 && ok; i++ {
			var op string
			switch rng.Intn(17) {
			case 0, 1:
				k := rng.Intn(3)
				w := words[rng.Intn(len(words))]
				texts[k].Set(w)
				op = fmt.Sprintf("text%d=%q", k, w)
			case 2, 3:
				k := rng.Intn(3)
				vis[k].Set(!vis[k].Get())
				op = fmt.Sprintf("vis%d=%v", k, vis[k].Get())
			case 4:
				k := rng.Intn(2)
				nums[k].Set(rng.Intn(200))
				op = fmt.Sprintf("num%d=%d", k, nums[k].Get())
			case 5:
				cols.Set(paint.Hex(uint32(rng.Intn(1 << 24))))
				op = "color"
			case 6, 7, 8:
				x0, y0 := rng.Intn(W), rng.Intn(H)
				x1, y1 := x0+rng.Intn(200)-100, y0+rng.Intn(300)-150
				n := 1 + rng.Intn(6)
				for j := 0; j <= n; j++ {
					s.X, s.Y, s.Down = x0+(x1-x0)*j/n, y0+(y1-y0)*j/n, true
					f.step(16 * time.Millisecond)
				}
				s.Down = false
				f.step(16 * time.Millisecond)
				op = fmt.Sprintf("swipe %d,%d->%d,%d/%d", x0, y0, x1, y1, n)
			case 9, 10:
				x, y := rng.Intn(W), rng.Intn(H)
				s.X, s.Y, s.Down = x, y, true
				f.step(16 * time.Millisecond)
				if rng.Intn(2) == 0 {
					f.step(80 * time.Millisecond)
				}
				s.Down = false
				f.step(16 * time.Millisecond)
				op = fmt.Sprintf("tap %d,%d", x, y)
			case 11:
				k := []tw.Key{tw.KeyTab, tw.KeyShiftTab, tw.KeyDown, tw.KeyUp, tw.KeyLeft, tw.KeyRight, tw.KeyEnter, tw.KeyEscape, tw.KeyBackspace}[rng.Intn(9)]
				app.Press(k)
				op = fmt.Sprint("key ", k)
			case 12:
				app.Type(string(rune('a' + rng.Intn(26))))
				op = "type"
			case 13:
				pct.Set(rng.Intn(120))
				op = "pct"
			case 14:
				switch rng.Intn(5) {
				case 0:
					app.ShowSnackBar(words[rng.Intn(len(words))])
					op = "snack"
				case 1:
					app.Push(&tw.Scaffold{AppBar: &tw.AppBar{Title: "Second"}, Body: &tw.Center{Child: &tw.Text{Value: texts[0]}}})
					op = "push"
				case 2:
					app.Pop()
					op = "pop"
					for range 30 {
						f.step(16 * time.Millisecond)
					}
				case 3:
					if rng.Intn(2) == 0 {
						app.SetTheme(&tw.Dark)
					} else {
						app.SetTheme(&tw.Light)
					}
					op = "theme"
				case 4:
					if list != nil {
						list.ItemCount = 1 + rng.Intn(60)
						list.Refresh()
						op = fmt.Sprint("refresh ", list.ItemCount)
					}
				}
			case 15:
				app.ScrollMouse(rng.Intn(400) - 200)
				op = "wheel"
			case 16:
				var list []tw.Widget
				for _, w := range extra.Children {
					if rng.Intn(3) > 0 {
						list = append(list, w)
					}
				}
				if len(list) < 4 {
					list = append(list, &tw.ListTile{Title: fmt.Sprint("Extra ", i), Trailing: &tw.Text{Value: texts[i%3]}, OnTap: func() {}})
				}
				rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
				extra.SetChildren(list)
				op = fmt.Sprint("children ", len(list))
			}
			f.log = append(f.log, op)
			for range rng.Intn(5) {
				f.step(16 * time.Millisecond)
			}
			if rng.Intn(3) == 0 {
				for range 40 {
					f.step(16 * time.Millisecond)
				}
			}
			ok = f.same()
		}
	}()
	if !ok {
		t.Logf("seed %d kind %d failed", seed, kind)
	}
	return ok
}

// TestRandom does random things to a screen with most widgets and compares it
// after each with the same screen painted afresh. RANDOM=1000 tries more than
// the usual number of sequences.
func TestRandom(t *testing.T) {
	most := 12
	fmt.Sscan(os.Getenv("RANDOM"), &most)
	for mode, display := range []string{"layers", "strips", "bands"} {
		for kind, body := range []string{"scrolling", "fixed", "list"} {
			t.Run(display+"/"+body, func(t *testing.T) {
				t.Parallel()
				for seed := int64(1); seed <= int64(most); seed++ {
					if !randomOnce(t, seed, mode, kind) {
						return
					}
				}
			})
		}
	}
}
