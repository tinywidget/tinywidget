package paint_test

import (
	"math/rand"
	"testing"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/fonts"
)

func TestMix(t *testing.T) {
	for range 100000 {
		a, b := paint.Hex(rand.Uint32()), paint.Hex(rand.Uint32())
		if got := a.Mix(b, 0); got != a {
			t.Fatalf("%x mixed 0 with %x is %x", a, b, got)
		}
		if got := a.Mix(b, 32); got != b {
			t.Fatalf("%x mixed 32 with %x is %x", a, b, got)
		}
		n := rand.Intn(33)
		got := a.Mix(b, n)
		for _, ch := range []struct{ shift, mask int }{{0, 31}, {5, 63}, {11, 31}} {
			x, y, m := int(a)>>ch.shift&ch.mask, int(b)>>ch.shift&ch.mask, int(got)>>ch.shift&ch.mask
			if want := (x*(32-n) + y*n) / 32; m < want-1 || m > want+1 {
				t.Fatalf("%x to %x at %d: channel is %d, want %d", a, b, n, m, want)
			}
		}
	}
}

// Drawing in pieces must give the same picture as drawing at once.
func TestClip(t *testing.T) {
	const w, h = 200, 120
	draw := func(clips []paint.Rect) []uint16 {
		pix := make([]uint16, w*h)
		c := paint.NewCanvas(pix, w, h)
		for _, c.Clip = range clips {
			c.Origin = paint.Point{}
			c.Fill(paint.XYWH(0, 0, w, h), paint.RGB(240, 240, 250))
			c.Origin = paint.Point{X: -10, Y: 5}
			c.RRect(paint.XYWH(0, 0, 150, 90), 30, paint.RGB(100, 80, 160))
			c.RRect(paint.XYWH(140, 60, 90, 70), 99, paint.RGB(10, 180, 60))
			c.Text(fonts.Bold30, 5, 10, "Wägen “fit” ü", paint.RGB(255, 255, 255))
			c.Text(fonts.Regular64, 90, 40, "gj漢y", paint.RGB(200, 30, 30))
		}
		return pix
	}
	whole := draw([]paint.Rect{{X1: w, Y1: h}})
	for range 200 {
		x, y := rand.Intn(w+1), rand.Intn(h+1)
		got := draw([]paint.Rect{{X1: x, Y1: y}, {X0: x, X1: w, Y1: y}, {Y0: y, X1: x, Y1: h}, {X0: x, Y0: y, X1: w, Y1: h}})
		for i := range got {
			if got[i] != whole[i] {
				t.Fatalf("split at %d, %d: pixel %d, %d differs", x, y, i%w, i/w)
			}
		}
	}
}

func TestLine(t *testing.T) {
	f := fonts.Regular23
	for _, c := range []struct {
		s, fits    string
		line, rest string
	}{
		{"one two three", "one two", "one two", "three"},
		{"one two three", "one two t", "one two", "three"},
		{"one two", "one two", "one two", ""},
		{"one\ntwo", "one two", "one", "two"},
		{"abcdef", "abc", "abc", "def"},
		{"üöäß", "üö", "üö", "äß"},
		{"x", "", "x", ""}, // always makes progress
	} {
		line, rest := f.Line(c.s, f.Width(c.fits))
		if line != c.line || rest != c.rest {
			t.Errorf("Line(%q, width of %q) = %q, %q", c.s, c.fits, line, rest)
		}
	}
}

// The inside of a letter has the text's own colour, and its edges are in
// between.
func TestTextColor(t *testing.T) {
	back, front := paint.RGB(255, 255, 255), paint.RGB(0, 0, 0)
	pix := make([]uint16, 80*80)
	c := paint.NewCanvas(pix, 80, 80)
	c.Fill(c.Clip, back)
	c.Text(fonts.Regular64, 10, 0, "8", front)
	count := map[uint16]int{}
	for _, p := range pix {
		count[p]++
	}
	if solid := count[front.Pixel()]; solid < 300 {
		t.Errorf("only %d solid pixels", solid)
	}
	if edges := len(pix) - count[front.Pixel()] - count[back.Pixel()]; edges < 50 {
		t.Errorf("only %d smooth pixels", edges)
	}
}

func TestMinus(t *testing.T) {
	pick := func() paint.Rect { return paint.XYWH(rand.Intn(8), rand.Intn(8), rand.Intn(8), rand.Intn(8)) }
	for range 5000 {
		r, s := pick(), pick()
		parts := r.Minus(s)
		for y := range 16 {
			for x := range 16 {
				p, n := paint.Point{X: x, Y: y}, 0
				for _, q := range parts {
					if q.Contains(p) {
						n++
					}
				}
				if want := r.Contains(p) && !s.Contains(p); (n == 1) != want || n > 1 {
					t.Fatalf("%v minus %v is %v: %v is in %d parts", r, s, parts, p, n)
				}
			}
		}
	}
}

func TestShade(t *testing.T) {
	const w, h = 9, 3
	for x0 := range w {
		for x1 := x0; x1 <= w; x1++ {
			pix := make([]uint16, w*h)
			for i := range pix {
				pix[i] = 0xFFFF
			}
			c := paint.NewCanvas(pix, w, h)
			c.Shade(paint.Rect{X0: x0, Y0: 1, X1: x1, Y1: 2})
			for i, p := range pix {
				want := uint16(0xFFFF)
				if x := i % w; i/w == 1 && x >= x0 && x < x1 {
					want = 0x7BEF
				}
				if p != want {
					t.Fatalf("%d to %d: pixel %d is %04x, want %04x", x0, x1, i, p, want)
				}
			}
		}
	}
}
