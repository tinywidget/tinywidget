package tinywidget_test

import (
	"math/rand"
	"slices"
	"strconv"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

func newPicture(w, h int, alpha bool) *paint.Picture {
	b := make([]byte, 2*w*h)
	for i := range b {
		b[i] = byte(i * 7 / 5)
	}
	p := &paint.Picture{W: w, H: h, Pix: string(b)}
	if alpha {
		p.Alpha = string(b[:(w+1)/2*h])
	}
	return p
}

// strip is a row of cells to scroll sideways.
func strip(n int, tap func(i int), text *tw.Value[string]) (*tw.SingleChildScrollView, *tw.Row) {
	row := &tw.Row{MainAxisSize: tw.MainAxisMin, Spacing: 6}
	for i := range n {
		row.Children = append(row.Children, &tw.Column{MainAxisSize: tw.MainAxisMin, Children: []tw.Widget{
			&tw.Text{Value: text}, &tw.Image{Picture: newPicture(21, 20, true)},
			&tw.TextButton{Label: strconv.Itoa(i), OnPressed: func() { tap(i) }},
		}})
	}
	return &tw.SingleChildScrollView{ScrollDirection: tw.Horizontal, Child: row}, row
}

// blitScreen is a screen with memory for layers, as a board has.
type blitScreen struct {
	*widgettest.Screen
	left int // how many layers it can still give
}

func (b *blitScreen) NewLayer(w, h int) []uint16 {
	if b.left == 0 {
		return nil
	}
	b.left--
	pix := make([]uint16, w*h)
	for i := range pix {
		pix[i] = 0xBAD
	}
	return pix
}

func (*blitScreen) Flush(paint.Image, paint.Rect) {}

func (*blitScreen) Copy(dst paint.Image, x, y int, src paint.Image, from paint.Rect) error {
	for i := range from.H() {
		copy(dst.Pix[(y+i)*dst.W+x:][:from.W()], src.Pix[(from.Y0+i)*src.W+from.X0:])
	}
	return nil
}

func TestImageAndStripPartialPaintMatchesFull(t *testing.T) {
	const w, h = 220, 360
	pictures := []*paint.Picture{nil, newPicture(150, 90, false), newPicture(300, 120, false), newPicture(80, 61, true), newPicture(300, 120, false)}
	other := []byte(pictures[2].Pix)
	slices.Reverse(other)
	pictures[4].Pix = string(other)
	words := []string{"", "a", "14°", "x\ny"}
	for seed := range int64(8) {
		rnd := rand.New(rand.NewSource(seed))
		value, text := tw.NewValue(pictures[1]), tw.NewValue("12°")
		s, row := strip(9, func(int) {}, text)
		glass := paint.Hex(0xFFFFFF).WithOpacity(40)
		column := &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Spacing: 5, Children: []tw.Widget{
			&tw.Text{Value: text},
			&tw.Stack{Children: []tw.Widget{
				&tw.Image{Value: value, BorderRadius: int(seed%2) * 15},
				&tw.Padding{Padding: tw.All(9), Child: &tw.Container{Color: glass, BorderRadius: 12, Padding: tw.All(7), Child: s}},
			}},
			&tw.Card{Padding: tw.All(8), Child: &tw.Text{Value: text}},
			&tw.Image{Value: value},
			&tw.SizedBox{Height: 200},
		}}
		var body tw.Widget = column
		if seed%4 < 2 {
			body = &tw.SingleChildScrollView{Child: column}
		}
		r := start(t, w, h, &tw.Scaffold{Body: body})
		if seed >= 4 { // with memory for layers, sometimes too little
			r = &tester{T: t, s: widgettest.NewScreen(w, h), now: time.Unix(0, 0)}
			body = &tw.SingleChildScrollView{Child: &tw.SizedBox{Height: 9}}
			s, row = strip(9, func(int) {}, text)
			column = &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Children: []tw.Widget{
				&tw.Stack{Children: []tw.Widget{&tw.Image{Value: value}, s, &tw.Align{Alignment: tw.TopRight, Child: &tw.Text{Value: text}}}},
				&tw.Image{Value: value}, &tw.SizedBox{Height: 60, Child: body},
			}}
			r.app = tw.NewApp(&blitScreen{r.s, 2 + int(seed-4)}, r.s, &tw.Scaffold{Body: column})
			r.app.Clock = func() time.Time { return r.now }
			r.step()
		}
		x, y, moves, offsets := 0, 0, 0, map[int]bool{}
		for round := range 1200 {
			switch rnd.Intn(12) {
			case 0:
				text.Set(words[rnd.Intn(len(words))])
			case 1:
				if rnd.Intn(3) == 0 {
					value.Set(pictures[rnd.Intn(len(pictures))])
				}
			case 2:
				r.s.Down, x, y = !r.s.Down, 20+rnd.Intn(180), 20+rnd.Intn(180)
			case 3:
				if rnd.Intn(8) == 0 {
					r.app.SetTheme(looks[rnd.Intn(len(looks))])
					r.step() // other sizes can move a button away from the finger
				}
			case 4:
				if rnd.Intn(5) == 0 { // fewer cells
					row.Children[0].Base().MarkLayout()
					s.ScrollTo(rnd.Intn(500))
				}
			}
			x, y = x+rnd.Intn(41)-20, y+rnd.Intn(21)-10
			r.s.X, r.s.Y = x, y
			if r.step() {
				moves++
			}
			offsets[s.Offset()] = true
			got := slices.Clone(r.s.Pixels())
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
		if moves < 300 || len(offsets) < 60 {
			t.Errorf("weak test: %d frames changed, %d offsets", moves, len(offsets))
		}
	}
}

func TestDirectionPicksTheScrollView(t *testing.T) {
	tapped := -1
	s, row := strip(20, func(i int) { tapped = i }, tw.NewValue("1"))
	outer := &tw.SingleChildScrollView{Child: &tw.Column{Children: []tw.Widget{s, &tw.SizedBox{Height: 900}}}}
	r := start(t, 300, 400, outer)
	drag := func(dx, dy int) {
		x, y := 150, 60
		for i := range 12 {
			r.finger(x+dx*i, y+dy*i, true)
		}
		r.finger(x+dx*11, y+dy*11, false)
		for range 300 { // until it has stopped gliding
			r.step()
		}
	}
	drag(-12, 5)
	if s.Offset() < 60 || outer.Offset() != 0 {
		t.Fatalf("sideways: offsets %d and %d", s.Offset(), outer.Offset())
	}
	at := s.Offset()
	drag(-2, -4)
	if s.Offset() != at || outer.Offset() < 10 {
		t.Fatalf("up: offsets %d and %d", s.Offset(), outer.Offset())
	}
	// A swipe up on a strip that still glides stops it and scrolls the page.
	s.ScrollTo(0)
	outer.ScrollTo(0)
	for range 100 {
		r.step()
	}
	before := outer.Offset()
	for i := range 5 {
		r.finger(200-30*i, 60, true)
	}
	r.finger(80, 60, false)
	r.step()
	at = s.Offset()
	if r.step(); s.Offset() < at+3 {
		t.Fatal("weak test: the strip doesn't glide")
	}
	for i := range 12 {
		r.finger(150-i, 60-4*i, true)
	}
	r.finger(139, 16, false)
	for range 300 {
		r.step()
	}
	if d := s.Offset() - at; d > 100 || outer.Offset() < before+10 {
		t.Errorf("the strip went on by %d, the page by %d", d, outer.Offset()-before)
	}
	outer.ScrollTo(0)
	r.settle()
	if tapped != -1 {
		t.Error("a drag tapped", tapped)
	}
	// Tap a button that was off the screen at first.
	s.ScrollTo(10000)
	for range 100 {
		r.step()
	}
	if want := row.Size().W - 300; s.Offset() != want {
		t.Errorf("the end is at %d, want %d", s.Offset(), want)
	}
	b := r.app.OnScreen(row.Children[18].ChildAt(2))
	r.finger((b.X0+b.X1)/2, (b.Y0+b.Y1)/2, true)
	r.finger((b.X0+b.X1)/2, (b.Y0+b.Y1)/2, false)
	if tapped != 18 {
		t.Errorf("tapped %d, want 18", tapped)
	}
	// Beside the strip, a sideways drag does nothing.
	at = s.Offset()
	for i := range 12 {
		r.finger(250-12*i, 300, true)
	}
	r.finger(120, 300, false)
	r.settle()
	if s.Offset() != at || outer.Offset() != 0 {
		t.Error("scrolled from outside the strip")
	}
}

func TestStripAlone(t *testing.T) {
	tapped := -1
	s, _ := strip(20, func(i int) { tapped = i }, tw.NewValue("1"))
	r := start(t, 300, 400, &tw.Column{Children: []tw.Widget{s}})
	for i := range 12 {
		r.finger(280-12*i, 70, true)
	}
	r.finger(150, 70, false)
	r.settle()
	if s.Offset() < 60 || tapped != -1 {
		t.Errorf("offset %d, tapped %d", s.Offset(), tapped)
	}
	if n := testing.AllocsPerRun(100, func() {
		s.ScrollTo(300 - s.Offset())
		r.step()
	}); n != 0 {
		t.Errorf("%v allocations a frame", n)
	}
	panics(t, "Expanded", func() {
		again, _ := strip(3, nil, tw.NewValue("1"))
		widgettest.NewScreen(300, 400).Start(&tw.Row{Children: []tw.Widget{again}})
	})
}

func TestImageSizes(t *testing.T) {
	small, big := newPicture(40, 30, false), newPicture(500, 60, false)
	v := tw.NewValue(small)
	m := &tw.Image{Value: v}
	s := widgettest.NewScreen(200, 100)
	s.Start(&tw.Center{Child: m})
	if m.Size() != (tw.Size{W: 40, H: 30}) || !m.Opaque() {
		t.Error("small:", m.Size(), m.Opaque())
	}
	v.Set(big)
	s.Wait(50 * time.Millisecond)
	if m.Size() != (tw.Size{W: 200, H: 60}) || !m.Opaque() {
		t.Error("big:", m.Size(), m.Opaque())
	}
	if i := 2 * (150 + 0*500); s.Pixels()[20*200] != uint16(big.Pix[i])|uint16(big.Pix[i+1])<<8 {
		t.Error("isn't cut in the middle")
	}
	v.Set(nil)
	s.Wait(50 * time.Millisecond)
	if m.Size() != (tw.Size{}) || m.Opaque() {
		t.Error("nil:", m.Size(), m.Opaque())
	}
}

// Swapping pictures of the same size must show the new one, also when they
// are big enough to be copied.
func TestImageCopiesFollowTheValue(t *testing.T) {
	const w, h = 200, 100 // 40000 bytes
	a := newPicture(w, h, false)
	b := []byte(a.Pix)
	slices.Reverse(b)
	pictures := []*paint.Picture{a, {W: w, H: h, Pix: string(b)}}
	v := tw.NewValue(pictures[0])
	s := widgettest.NewScreen(w, h)
	d := &blitScreen{s, 1}
	app := tw.NewApp(d, nil, &tw.Image{Value: v})
	for round := range 5 {
		p := pictures[round%2]
		v.Set(p)
		app.Step()
		for i, got := range s.Pixels() {
			if want := uint16(p.Pix[2*i]) | uint16(p.Pix[2*i+1])<<8; got != want {
				t.Fatalf("round %d: pixel %d is %04x, want %04x", round, i, got, want)
			}
		}
	}
	if d.left != 0 {
		t.Error("weak test: no copy was made")
	}
}

// What an image doesn't cover must show what is behind it.
func TestImageLeavesTheRest(t *testing.T) {
	red := paint.Hex(0xFF0000)
	for _, m := range []*tw.Image{
		{Picture: newPicture(40, 30, false)},                    // smaller than its place
		{Picture: newPicture(100, 30, false)},                   // less high
		{Picture: newPicture(40, 60, false)},                    // less wide
		{Picture: newPicture(100, 60, false), BorderRadius: 20}, // round
	} {
		s := widgettest.NewScreen(100, 60)
		s.Start(&tw.Stack{Children: []tw.Widget{
			&tw.Container{Color: red, Width: 100, Height: 60},
			&tw.Container{Color: red, Width: 100, Height: 60, Child: m},
		}})
		if m.Size() != (tw.Size{W: 100, H: 60}) {
			t.Fatal("the image is", m.Size())
		}
		if got := s.Pixels()[0]; got != red.Pixel() {
			t.Errorf("%d x %d, radius %d: the corner is %04x", m.Picture.W, m.Picture.H, m.BorderRadius, got)
		}
	}
}
