package paint_test

import (
	"math/rand"
	"testing"

	"github.com/tinywidget/tinywidget/paint"
)

// An outline is a rounded rectangle without the smaller one inside it.
func TestRRectOutline(t *testing.T) {
	const w, h = 90, 70
	line, hole := paint.RGB(255, 255, 255), paint.RGB(0, 0, 0)
	for range 500 {
		r := paint.XYWH(rand.Intn(20)-5, rand.Intn(20)-5, 1+rand.Intn(80), 1+rand.Intn(60))
		radius, width := rand.Intn(45)-1, 1+rand.Intn(5)
		got, want := make([]uint16, w*h), make([]uint16, w*h)
		c := paint.NewCanvas(got, w, h)
		c.RRectOutline(r, radius, width, line)
		o := paint.NewCanvas(want, w, h)
		o.RRect(r, radius, line)
		if in := (paint.Rect{X0: r.X0 + width, Y0: r.Y0 + width, X1: r.X1 - width, Y1: r.Y1 - width}); !in.Empty() {
			o.RRect(in, max(min(radius, r.W()/2, r.H()/2), 0)-width, hole)
		}
		for i := range got {
			// Where both edges meet in one pixel, the two ways differ a little.
			if d := int(got[i]>>11) - int(want[i]>>11); d < -8 || d > 8 {
				t.Fatalf("%v radius %d width %d: pixel %d, %d is %04x, want %04x", r, radius, width, i%w, i/w, got[i], want[i])
			}
		}
	}
}
