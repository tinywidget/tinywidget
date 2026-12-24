package tinywidget_test

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

// TestBuilderButton is a button that makes itself wider.
func TestBuilderButton(t *testing.T) {
	width := tw.NewValue(120)
	button := &tw.FilledButton{Label: "Hi", OnPressed: func() { width.Set(width.Get() + 10) }}
	builds := 0
	r := start(t, 320, 480, &tw.Center{Child: &tw.ValueListenableBuilder[int]{
		Value: width, Child: button,
		Builder: func(_ *tw.Theme, w int, child tw.Widget) tw.Widget {
			builds++
			return &tw.SizedBox{Width: w, Child: child}
		},
	}})
	if button.Size().W != 120 || builds != 1 {
		t.Fatal(button.Size(), builds)
	}
	for range 2 {
		r.finger(160, 240, true)
		r.finger(160, 240, false)
	}
	r.settle()
	if button.Size().W != 140 || builds != 3 {
		t.Error(button.Size(), builds)
	}
	r.finger(160, 240, true)
	width.Set(200) // while the finger is on the button
	width.Set(210)
	r.step()
	if !button.Pressed() || builds != 4 {
		t.Error("the button was let go, or built too often:", builds)
	}
	r.finger(160, 240, false)
	if width.Get() != 220 {
		t.Error("the tap was lost:", width.Get())
	}
	r.settle()
	r.samePicture()
}

// samePicture fails if painting everything afresh changes the screen.
func (r *tester) samePicture() {
	r.Helper()
	_, _ = r.step(), r.step()
	before := append([]uint16(nil), r.s.Pixels()...)
	r.app.RepaintAll()
	r.step()
	for i, p := range r.s.Pixels() {
		if p != before[i] {
			r.Fatalf("pixel %d, %d wasn't repainted", i%r.s.W, i/r.s.W)
		}
	}
}

// TestBuilderStructure puts the child in other places, or in none.
func TestBuilderStructure(t *testing.T) {
	where := tw.NewValue("box")
	field := &tw.TextField{Label: "Name"}
	page := &tw.Column{Children: []tw.Widget{
		&tw.ValueListenableBuilder[string]{Value: where, Child: field,
			Builder: func(_ *tw.Theme, s string, child tw.Widget) tw.Widget {
				switch s {
				case "box":
					return &tw.Container{Color: paint.Hex(0xFF0000), Padding: tw.All(20), Child: child}
				case "list":
					return &tw.SizedBox{Height: 100, Child: &tw.SingleChildScrollView{Child: child}}
				case "bare":
					return child
				case "text":
					return &tw.Text{Data: "no field"}
				}
				return nil
			}},
		&tw.Text{Data: "below"},
	}}
	r := start(t, 320, 480, page)
	field.Focus()
	r.settle()
	for _, s := range []string{"bare", "box", "list", "box", "text", "none", "bare", "text", "list", "none", "box"} {
		where.Set(s)
		r.settle()
		r.samePicture()
		if on := field.App() != nil; on != (s != "text" && s != "none") {
			t.Errorf("%s: mounted is %v", s, on)
		}
	}
	if n := where.Listeners(); n != 1 {
		t.Error(n, "listeners")
	}
	r.app.Push(&tw.Text{Data: "page"})
	r.settle()
	where.Set("bare") // while it can't be seen
	r.settle()
	r.app.Pop()
	r.settle()
	r.samePicture()
	if field.App() == nil {
		t.Error("the field isn't there")
	}
}

func TestBuilderKeepsKeyboard(t *testing.T) {
	wide := tw.NewValue(false)
	field := &tw.TextField{Label: "Name"}
	r := start(t, 320, 480, &tw.ValueListenableBuilder[bool]{Value: wide, Child: field,
		Builder: func(_ *tw.Theme, on bool, child tw.Widget) tw.Widget {
			if on {
				return &tw.Padding{Padding: tw.All(8), Child: child}
			}
			return &tw.Align{Child: child}
		}})
	field.Focus()
	r.settleFor(time.Second)
	wide.Set(true)
	r.settleFor(time.Second)
	if !field.Focused() {
		t.Error("lost the keyboard")
	}
}

func (r *tester) settleFor(d time.Duration) {
	for ; d > 0; d -= 16 * time.Millisecond {
		r.step()
	}
}

// TestBuilderPage closes a page and opens it again.
func TestBuilderPage(t *testing.T) {
	n := tw.NewValue(100)
	below := &tw.Text{Data: "below"}
	r := start(t, 320, 480, below)
	plain := &tw.SizedBox{}
	page := &tw.Column{Children: []tw.Widget{
		&tw.ValueListenableBuilder[int]{Value: n, Builder: func(_ *tw.Theme, w int, _ tw.Widget) tw.Widget {
			plain.Width, plain.Height = w, 10
			return plain
		}},
		&tw.AnimatedValueListenableBuilder[int]{Value: n, Builder: func(_ *tw.Theme, w int, _ tw.Widget) tw.Widget {
			return &tw.Text{Data: strconv.Itoa(w)}
		}},
	}}
	for i := range 3 {
		r.app.Push(page)
		r.settle()
		if plain.Size().W != n.Get() || n.Listeners() != 2 {
			t.Error(i, plain.Size(), n.Listeners())
		}
		r.app.Pop()
		r.settle()
		if n.Listeners() != 0 || r.app.Tickers() != 0 {
			t.Error(i, "left behind:", n.Listeners(), r.app.Tickers())
		}
		n.Set(n.Get() + 10)
	}
}

func TestAnimated(t *testing.T) {
	width := tw.NewValue(100)
	box := &tw.SizedBox{Height: 40, Child: &tw.Container{Color: paint.Hex(0x0000FF)}}
	var seen []int
	r := start(t, 320, 480, &tw.Center{Child: &tw.AnimatedValueListenableBuilder[int]{
		Value: width, Duration: 160 * time.Millisecond, Curve: tw.Linear,
		Builder: func(_ *tw.Theme, w int, _ tw.Widget) tw.Widget {
			seen = append(seen, w)
			box.Width = w
			return box
		},
	}})
	if r.step() || len(seen) != 1 || box.Size().W != 100 {
		t.Fatal("moves at the start", seen)
	}
	width.Set(200)
	r.settleFor(80 * time.Millisecond)
	if w := box.Size().W; w < 130 || w > 160 {
		t.Error("half way:", w, seen)
	}
	mid := box.Size().W
	width.Set(100) // back again
	r.step()
	if w := box.Size().W; w != mid {
		t.Error("jumped from", mid, "to", w)
	}
	r.settleFor(300 * time.Millisecond)
	if box.Size().W != 100 || r.step() {
		t.Error("didn't end:", seen)
	}
	r.samePicture()
	for i := 1; i < len(seen); i++ {
		if d := seen[i] - seen[i-1]; d > 11 || d < -11 {
			t.Error("a big step:", seen)
		}
	}

	// The board may stop for a while, but the animation doesn't skip that.
	width.Set(200)
	r.step()
	r.now = r.now.Add(time.Minute)
	r.step()
	if w := box.Size().W; w <= 100 || w > 150 {
		t.Error("after a pause:", w)
	}

	// The builder made nothing new, so a step needs no memory.
	seen = make([]int, 0, 100000)
	width.Set(100)
	n := 0
	allocs := testing.AllocsPerRun(200, func() {
		if n++; n%20 == 0 {
			width.Set(300 - width.Get())
		}
		r.step()
	})
	if allocs != 0 {
		t.Error(allocs, "allocations for each frame")
	}
}

// TestAnimatedColor checks that a step of a colour repaints just what has it.
func TestAnimatedColor(t *testing.T) {
	page, color, box := colorPage()
	r := start(t, 480, 1200, page)
	color.Set(paint.Hex(0x0000FF))
	r.settleFor(80 * time.Millisecond)
	before := r.app.Stats.Pixels
	r.step()
	// The framebuffer needs the last frame's change too, which is in the same place.
	if n := r.app.Stats.Pixels - before; n != box.Size().W*box.Size().H {
		t.Error("repainted", n, "pixels for", box.Size())
	}
	r.settleFor(time.Second)
	r.samePicture()
}

// colorPage has a box that changes its colour, among many other widgets.
func colorPage() (tw.Widget, *tw.Value[paint.Color], *tw.Container) {
	color := tw.NewValue(paint.Hex(0xFF0000))
	box := &tw.Container{Width: 100, Height: 40}
	page := &tw.Column{Children: []tw.Widget{&tw.AnimatedValueListenableBuilder[paint.Color]{Value: color,
		Builder: func(_ *tw.Theme, c paint.Color, _ tw.Widget) tw.Widget {
			box.Color = c
			return box
		}}}}
	for i := range 30 {
		page.Children = append(page.Children, &tw.Row{Children: []tw.Widget{&tw.Text{Data: strconv.Itoa(i)}, &tw.Text{Data: "text"}}})
	}
	return page, color, box
}

func BenchmarkAnimatedColor(b *testing.B) {
	page, color, _ := colorPage()
	s := widgettest.NewScreen(480, 1200)
	s.Start(page)
	for i := range b.N {
		if i%10 == 0 {
			color.Set([]paint.Color{paint.Hex(0xFF0000), paint.Hex(0x0000FF)}[i/10%2])
		}
		s.Wait(1)
	}
}

// BenchmarkRepaintColor is the same without a layout.
func BenchmarkRepaintColor(b *testing.B) {
	page, _, box := colorPage()
	s := widgettest.NewScreen(480, 1200)
	s.Start(page)
	for range b.N {
		box.MarkPaint()
		s.Wait(1)
	}
}

// TestAnimatedButton is tapped quickly, while it still grows.
func TestAnimatedButton(t *testing.T) {
	width := tw.NewValue(120)
	button := &tw.FilledButton{Label: "Hi", OnPressed: func() { width.Set(width.Get() + 10) }}
	r := start(t, 320, 480, &tw.Center{Child: &tw.AnimatedValueListenableBuilder[int]{
		Value: width, Child: button,
		Builder: func(_ *tw.Theme, w int, child tw.Widget) tw.Widget { return &tw.SizedBox{Width: w, Child: child} },
	}})
	for range 5 {
		r.finger(160, 240, true)
		r.step()
		r.finger(160, 240, false)
	}
	r.settleFor(time.Second)
	if width.Get() != 170 || button.Size().W != 170 {
		t.Error(width.Get(), button.Size())
	}
	r.samePicture()
}

func TestAnimatedTypes(t *testing.T) {
	between(t, float32(1), 2, nil)
	between(t, paint.Hex(0xFF0000), paint.Hex(0x0000FF), nil)
	between(t, paint.Hex(0xFF0000), paint.Hex(0xFF0000).WithOpacity(0), nil)
	between(t, tw.All(0), tw.Symmetric(20, 40), nil)
	between(t, tw.Size{}, tw.Size{W: 10}, func(a, b tw.Size, t float32) tw.Size { return tw.Size{W: int(float32(b.W-a.W) * t)} })
	defer func() {
		if recover() == nil {
			t.Error("no panic without a Lerp")
		}
	}()
	between(t, "a", "b", nil)
}

func between[T comparable](t *testing.T, a, b T, lerp func(a, b T, t float32) T) {
	t.Helper()
	v := tw.NewValue(a)
	var seen []T
	r := start(t, 100, 100, &tw.AnimatedValueListenableBuilder[T]{Value: v, Lerp: lerp,
		Builder: func(_ *tw.Theme, now T, _ tw.Widget) tw.Widget {
			seen = append(seen, now)
			return nil
		}})
	v.Set(b)
	r.settleFor(time.Second)
	if len(seen) < 5 || seen[0] != a || seen[len(seen)-1] != b {
		t.Errorf("%v to %v: %v", a, b, seen)
	}
}

// TestAnimatedRows scrolls a list whose rows are used again: they show the
// value of another item at once.
func TestAnimatedRows(t *testing.T) {
	widths := make([]*tw.Value[int], 50)
	for i := range widths {
		widths[i] = tw.NewValue(100 + i)
	}
	type row = tw.AnimatedValueListenableBuilder[int]
	rows := map[*row]*tw.Text{}
	list := &tw.ListView{ItemCount: len(widths), ItemBuilder: func(i int, old tw.Widget) tw.Widget {
		b, ok := old.(*row)
		if !ok {
			text := &tw.Text{}
			b = &row{Builder: func(_ *tw.Theme, w int, _ tw.Widget) tw.Widget {
				text.Data = strconv.Itoa(w)
				return text
			}}
			rows[b] = text
		}
		b.Value = widths[i]
		return b
	}}
	r := start(t, 320, 300, list)
	list.ScrollTo(1000)
	r.settle()
	r.samePicture()
	for b := range rows {
		if b.App() != nil && rows[b].Data != strconv.Itoa(b.Value.Get()) {
			t.Error("a row shows", rows[b].Data, "for", b.Value.Get())
		}
	}
	listeners := 0
	for _, w := range widths {
		listeners += w.Listeners()
	}
	if listeners != r.app.Tickers() || listeners > 30 {
		t.Error(listeners, "listeners,", r.app.Tickers(), "tickers")
	}
}

func ExampleValueListenableBuilder() {
	width := tw.NewValue(120)
	button := &tw.FilledButton{Label: "Wider", OnPressed: func() { width.Set(width.Get() + 10) }}
	screen := widgettest.NewScreen(480, 800)
	screen.Start(&tw.Center{Child: &tw.ValueListenableBuilder[int]{
		Value: width,
		Builder: func(t *tw.Theme, w int, child tw.Widget) tw.Widget {
			return &tw.SizedBox{Width: w, Child: child}
		},
		Child: button,
	}})
	screen.Tap(button)
	screen.Wait(100 * time.Millisecond)
	fmt.Println(button.Size().W)
	// Output: 130
}
