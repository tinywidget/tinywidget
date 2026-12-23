package tinywidget_test

import (
	"math/rand"
	"strconv"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

// tester runs an app with a clock of its own.
type tester struct {
	*testing.T
	s   *widgettest.Screen
	app *tw.App
	now time.Time
}

func start(t *testing.T, w, h int, root tw.Widget) *tester {
	s := widgettest.NewScreen(w, h)
	r := &tester{t, s, tw.NewApp(s, s, root), time.Unix(0, 0)}
	r.app.Clock = func() time.Time { return r.now }
	r.step()
	return r
}

func (r *tester) step() bool {
	r.Helper()
	r.now = r.now.Add(16 * time.Millisecond)
	drawn, err := r.app.Step()
	if err != nil {
		r.Fatal(err)
	}
	return drawn
}

func (r *tester) finger(x, y int, down bool) { r.s.X, r.s.Y, r.s.Down = x, y, down; r.step() }

// settle waits until nothing moves.
func (r *tester) settle() {
	r.Helper()
	for range 2000 {
		if !r.step() && !r.app.Sliding() {
			return
		}
	}
	r.Fatal("keeps drawing")
}

// row i of the test lists. taps counts by row, and by button with 1000 added.
func testRow(i int, taps map[int]int) *tw.ListTile {
	return &tw.ListTile{
		Title: "Row " + strconv.Itoa(i), Subtitle: "Größe " + strconv.Itoa(i*i),
		Trailing: &tw.TextButton{Label: "B" + strconv.Itoa(i), OnPressed: func() { taps[1000+i]++ }},
		OnTap:    func() { taps[i]++ },
	}
}

func testList(n int, taps map[int]int) *tw.ListView {
	return &tw.ListView{ItemCount: n, ItemExtent: 50, ItemBuilder: func(i int, _ tw.Widget) tw.Widget { return testRow(i, taps) }}
}

// A list must look the same at every position as all its rows drawn at once.
func TestListViewShowsTheRightRows(t *testing.T) {
	const w, h, n = 200, 330, 60
	all := &tw.Column{}
	for i := range n {
		all.Children = append(all.Children, &tw.SizedBox{Height: 50, Child: testRow(i, nil)})
	}
	whole := start(t, w, n*50, &tw.Scaffold{Body: all}).s.Pixels()

	list := testList(n, map[int]int{})
	r := start(t, w, h, list)
	rnd := rand.New(rand.NewSource(3))
	seen := map[int]bool{}
	for range 40 {
		y, dir := 200, 1-2*rnd.Intn(2)
		speed := 5 + rnd.Intn(40)
		for range 3 + rnd.Intn(8) {
			r.finger(50, y, true)
			y += dir * speed
		}
		r.s.Down = false
		for range rnd.Intn(150) {
			r.step()
			at := list.Offset()
			seen[at] = true
			for y := range h {
				for x := range w - 8 { // without the scroll bar
					want := tw.Light.Colors.Surface.Pixel()
					if y+at >= 0 && y+at < n*50 {
						want = whole[(y+at)*w+x]
					}
					if got := r.s.Pixels()[y*w+x]; got != want {
						t.Fatalf("offset %d: pixel %d, %d is %04x, want %04x", at, x, y, got, want)
					}
				}
			}
		}
	}
	if len(seen) < 500 {
		t.Errorf("weak test: only %d positions", len(seen))
	}
}

// Whatever happens, the screen must look as if everything had been repainted.
func TestScrollViewsPartialPaintMatchesFull(t *testing.T) {
	const w, h = 220, 360
	for seed := range int64(6) {
		rnd := rand.New(rand.NewSource(seed))
		words := []string{"", "a", "two words", "a much longer text that needs lines", "x\ny\nz"}
		values := []*tw.Value[string]{tw.NewValue("one"), tw.NewValue("two"), tw.NewValue("three")}
		button := &tw.FilledButton{Label: "Go", OnPressed: func() {}}
		var body tw.Widget
		var list *tw.ListView
		if seed%2 == 0 {
			col := &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Spacing: 9, Children: []tw.Widget{button}}
			for i := range 24 {
				col.Children = append(col.Children, &tw.Text{Value: values[i%3], TextAlign: tw.TextAlign(i % 3)},
					&tw.Container{Color: paint.RGB(uint8(i*9), 99, 150), Height: 11 + i})
			}
			body = &tw.SingleChildScrollView{Child: col}
		} else {
			list = &tw.ListView{ItemCount: 30, ItemExtent: 41, Separated: true}
			list.ItemBuilder = func(i int, old tw.Widget) tw.Widget {
				tile, ok := old.(*tw.ListTile)
				if !ok || rnd.Intn(4) == 0 {
					tile = &tw.ListTile{Trailing: &tw.Text{Value: values[i%3], MaxLines: 1}, OnTap: func() {}}
				}
				tile.Title = strconv.Itoa(i) + " " + strconv.Itoa(list.ItemCount)
				return tile
			}
			body = list
		}
		r := start(t, w, h, &tw.Scaffold{Body: &tw.Column{Children: []tw.Widget{&tw.Text{Value: values[0]}, &tw.Expanded{Child: body}}}})
		y, moves := 0, 0
		for round := range 1200 {
			switch rnd.Intn(12) {
			case 0:
				values[rnd.Intn(3)].Set(words[rnd.Intn(len(words))])
			case 1:
				r.s.Down, y = !r.s.Down, 60+rnd.Intn(280)
			case 2:
				if list != nil && rnd.Intn(5) == 0 {
					list.ItemCount = rnd.Intn(40)
					list.Refresh()
				}
			case 3:
				if rnd.Intn(8) == 0 {
					r.app.SetTheme([]*tw.Theme{&tw.Light, &tw.Dark}[rnd.Intn(2)])
				}
			}
			y += rnd.Intn(31) - 15
			r.s.X, r.s.Y = 30+rnd.Intn(5), y
			if r.step() {
				moves++
			}
			got := append([]uint16(nil), r.s.Pixels()...)
			r.app.RepaintAll()
			if drawn, err := r.app.Step(); !drawn || err != nil { // at the same time
				t.Fatal(drawn, err)
			}
			for i, want := range r.s.Pixels() {
				if got[i] != want {
					t.Fatalf("seed %d round %d: pixel %d, %d was %04x, want %04x", seed, round, i%w, i/w, got[i], want)
				}
			}
		}
		if moves < 300 {
			t.Errorf("weak test: only %d frames changed", moves)
		}
	}
}

func TestTapAndDragInAList(t *testing.T) {
	taps := map[int]int{}
	list := testList(60, taps)
	r := start(t, 200, 330, list)

	r.finger(30, 75, true) // a quick tap
	r.finger(30, 75, false)
	for range 10 { // a slow, slightly unsteady one on a button
		r.finger(170, 125, true)
		r.finger(172, 130, true)
	}
	r.finger(172, 130, false)
	if taps[1] != 1 || taps[1002] != 1 || len(taps) != 2 {
		t.Fatalf("taps are %v, want row 1 and button 2", taps)
	}
	if list.Offset() != 0 {
		t.Error("tapping scrolled the list")
	}

	// Dragging from a button scrolls and doesn't tap, even back on it.
	for range 10 {
		r.finger(170, 225, true)
	}
	for y := 225; y > 125; y -= 10 {
		r.finger(170, y, true)
	}
	at := list.Offset()
	if at < 60 || at > 100 {
		t.Errorf("a drag of 90 pixels scrolled %d", at)
	}
	for y := 125; y <= 225; y += 10 {
		r.finger(170, y, true)
	}
	r.finger(170, 225, false)
	if len(taps) != 2 {
		t.Errorf("a drag tapped something: %v", taps)
	}
	r.settle()

	// A tap on a gliding list only stops it.
	for y := 300; y > 100; y -= 40 {
		r.finger(30, y, true)
	}
	r.finger(30, 100, false)
	for range 5 {
		r.step()
	}
	at = list.Offset()
	r.finger(30, 100, true)
	r.finger(30, 100, false)
	r.settle()
	if moved := list.Offset() - at; moved > 60 || at < 200 {
		t.Errorf("at %d, glided on %d after a touch", at, moved)
	}
	if len(taps) != 2 {
		t.Errorf("stopping the list tapped something: %v", taps)
	}

	// Taps go to the row that is there now.
	want := (list.Offset() + 75) / 50
	r.finger(30, 75, true)
	r.finger(30, 75, false)
	if taps[want] != 1 {
		t.Errorf("taps are %v, want row %d", taps, want)
	}
}

func TestShortListStaysPut(t *testing.T) {
	list := testList(3, map[int]int{})
	r := start(t, 200, 330, list)
	for y := 300; y > 100; y -= 20 {
		r.finger(30, y, true)
	}
	if list.Offset() != 0 {
		t.Errorf("scrolled to %d", list.Offset())
	}
}

// Scrolling with rows that are used again needs no memory, and rows that are
// not don't pile up.
func TestScrollingMemory(t *testing.T) {
	v := tw.NewValue("x")
	reuse := &tw.ListView{ItemCount: 1000, ItemBuilder: func(i int, old tw.Widget) tw.Widget {
		if old == nil {
			return &tw.ListTile{Title: "t", Trailing: &tw.Text{Value: v}}
		}
		return old
	}}
	r := start(t, 480, 800, reuse)
	n := 0
	round := func() {
		n++
		r.finger(100, 700-n%20*30, n%20 < 15)
	}
	for range 100 {
		round()
	}
	if got := testing.AllocsPerRun(300, round); got != 0 {
		t.Errorf("%v allocations a frame", got)
	}
	if reuse.Offset() < 5000 {
		t.Errorf("weak test: only got to %d", reuse.Offset())
	}

	builds := 0
	fresh := &tw.ListView{ItemCount: 1000, ItemBuilder: func(int, tw.Widget) tw.Widget {
		builds++
		return &tw.Text{Value: v}
	}}
	r = start(t, 480, 800, fresh)
	before := v.Listeners()
	for range 400 {
		round()
	}
	if got := v.Listeners(); got > before+3 || builds < 50 {
		t.Errorf("%d widgets listen, %d at first, after building %d rows", got, before, builds)
	}
}
