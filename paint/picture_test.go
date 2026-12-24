package paint_test

import (
	"math"
	"math/rand"
	"testing"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/fonts"
	"github.com/tinywidget/tinywidget/paint/icons"
)

func randomPicture(w, h int, alpha bool) *paint.Picture {
	bytes := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(rand.Uint32())
		}
		return string(b)
	}
	p := &paint.Picture{W: w, H: h, Pix: bytes(2 * w * h)}
	if alpha {
		p.Alpha = bytes((w + 1) / 2 * h)
	}
	return p
}

func TestPicturePixels(t *testing.T) {
	// Odd sizes, and rows that start at odd addresses.
	p := randomPicture(7, 5, true)
	const back = 0x1234
	pix := make([]uint16, 11*9)
	for i := range pix {
		pix[i] = back
	}
	c := paint.NewCanvas(pix, 11, 9)
	c.Picture(p, 3, 2)
	for y := range 9 {
		for x := range 11 {
			got, want := paint.Color(1<<31|uint32(pix[y*11+x])), paint.Color(1<<31|back)
			if px, py := x-3, y-2; px >= 0 && px < 7 && py >= 0 && py < 5 {
				i := py*7 + px
				col := paint.Color(1<<31 | uint32(p.Pix[2*i]) | uint32(p.Pix[2*i+1])<<8)
				a := int(p.Alpha[py*4+px/2])
				if px%2 == 0 {
					a >>= 4
				}
				want = want.Mix(col, ((a&15)*32+7)/15)
			}
			if got != want {
				t.Errorf("pixel %d, %d is %x, want %x", x, y, got, want)
			}
		}
	}
	p.Alpha = ""
	c.PictureIn(paint.XYWH(0, 0, 5, 3), p, 0) // cut on all sides
	if got, want := pix[0], uint16(p.Pix[2*8])|uint16(p.Pix[2*8+1])<<8; got != want {
		t.Errorf("the corner is %x, want pixel 1, 1: %x", got, want)
	}
	if pix[5] != back {
		t.Error("drew outside")
	}
}

// Drawing in pieces must give the same picture as drawing at once.
func TestClipPictures(t *testing.T) {
	const w, h = 200, 120
	solid, soft := randomPicture(91, 70, false), randomPicture(63, 41, true)
	line := []paint.PointF{{-9, 40}, {30.5, 100.2}, {31, 7}, {90, 60}, {90, 60}, {260, 61}, {150, 115}}
	white := paint.RGB(255, 255, 255)
	draw := func(clips []paint.Rect) []uint16 {
		pix := make([]uint16, w*h)
		c := paint.NewCanvas(pix, w, h)
		for _, c.Clip = range clips {
			c.Origin = paint.Point{X: 3, Y: -6}
			c.Gradient(paint.XYWH(-3, 6, w, h), paint.Hex(0x102060), paint.Hex(0xF0C080))
			c.Picture(solid, 5, 9)
			c.PictureIn(paint.XYWH(90, 20, 80, 50), solid, 14)
			c.Picture(soft, 100, 70)
			c.PictureIn(paint.XYWH(20, 60, 50, 60), soft, 9)
			c.RRect(paint.XYWH(10, 30, 150, 70), 20, white.WithOpacity(40))
			c.Polyline(line, 6.5, paint.RGB(250, 30, 30))
			c.Polyline(line, 1, white.WithOpacity(60))
			c.Text(fonts.Bold30, 5, 10, "Wägen", white.WithOpacity(70))
			c.Icon(icons.Lock, 120, 40, white.WithOpacity(20))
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

func TestOpacity(t *testing.T) {
	black, white := paint.RGB(0, 0, 0), paint.RGB(255, 255, 255)
	if !white.Solid() || white.WithOpacity(95).Solid() || !white.WithOpacity(5).WithOpacity(100).Solid() {
		t.Error("Solid is wrong")
	}
	if paint.Color(0).WithOpacity(50).Set() {
		t.Error("a colour that isn't set got one")
	}
	for _, percent := range []int{0, 25, 50, 100} {
		pix := make([]uint16, 40*40)
		c := paint.NewCanvas(pix, 40, 40)
		c.Fill(c.Clip, black)
		c.RRect(c.Clip, 12, white.WithOpacity(percent))
		// Every pixel but the corners is painted once.
		want := black.Mix(white, percent*32/100).Pixel()
		for _, i := range []int{20, 20*40 + 1, 20*40 + 20, 39*40 + 20, 12*40 + 12, 11*40 + 11} {
			if pix[i] != want {
				t.Errorf("%d percent: pixel %d is %x, want %x", percent, i, pix[i], want)
			}
		}
	}
}

// A line must cover what is within half its width, found out here by
// looking at many points in each pixel.
func TestPolylineCoverage(t *testing.T) {
	const w, h = 80, 60
	rnd := rand.New(rand.NewSource(1))
	for round := range 60 {
		pts := make([]paint.PointF, 1+rnd.Intn(5))
		for i := range pts {
			pts[i] = paint.PointF{X: rnd.Float32()*100 - 10, Y: rnd.Float32()*80 - 10}
		}
		width := 1.5 + rnd.Float32()*10
		pix := make([]uint16, w*h)
		c := paint.NewCanvas(pix, w, h)
		c.Polyline(pts, width, paint.RGB(255, 255, 255))
		in := func(x, y float64) bool {
			for i := range max(len(pts)-1, 1) {
				a, b := pts[i], pts[min(i+1, len(pts)-1)]
				dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
				u := 0.0
				if l := dx*dx + dy*dy; l > 0 {
					u = min(max(((x-float64(a.X))*dx+(y-float64(a.Y))*dy)/l, 0), 1)
				}
				if math.Hypot(x-float64(a.X)-u*dx, y-float64(a.Y)-u*dy) <= float64(width)/2 {
					return true
				}
			}
			return false
		}
		sum, sumWant, off := 0.0, 0.0, 0
		for y := range h {
			for x := range w {
				n := 0
				for s := range 64 {
					if in(float64(x)+(float64(s%8)+0.5)/8, float64(y)+(float64(s/8)+0.5)/8) {
						n++
					}
				}
				got, want := float64(pix[y*w+x]>>5&63)/63, float64(n)/64
				if math.Abs(got-want) > 0.25 {
					off++ // happens where two lines meet in one pixel
				}
				sum, sumWant = sum+got, sumWant+want
			}
		}
		if math.Abs(sum-sumWant) > 0.03*sumWant+2 || off > 12 {
			t.Errorf("round %d, width %.1f: covers %.0f pixels, want %.0f, %d are off", round, width, sum, sumWant, off)
		}
	}
}

func TestGradient(t *testing.T) {
	const w, h = 16, 400
	pix := make([]uint16, w*h)
	c := paint.NewCanvas(pix, w, h)
	c.Gradient(c.Clip, paint.Hex(0x000000), paint.Hex(0xFFFFFF))
	if pix[0] != 0 || pix[len(pix)-1] != 0xFFFF {
		t.Errorf("from %x to %x", pix[0], pix[len(pix)-1])
	}
	for y := 0; y+4 <= h; y += 4 { // 4 x 4 pixels have the colour together
		sum := 0
		for i := y * w; i < (y+4)*w; i++ {
			sum += int(pix[i] & 31)
		}
		got, want := float64(sum)/(4*w), 31*(float64(y)+1.5)/(h-1)
		if math.Abs(got-want) > 0.15 {
			t.Errorf("around row %d the blue is %.2f, want %.2f", y, got, want)
		}
	}
}

func TestDrawingNeedsNoMemory(t *testing.T) {
	c := paint.NewCanvas(make([]uint16, 200*200), 200, 200)
	solid, soft := randomPicture(91, 70, false), randomPicture(63, 41, true)
	line := []paint.PointF{{0, 40}, {30, 100}, {90, 60}}
	draw := func() {
		c.PictureIn(paint.XYWH(0, 0, 90, 60), solid, 9)
		c.Picture(soft, 9, 9)
		c.Polyline(line, 5, paint.RGB(1, 2, 3))
		c.Gradient(c.Clip, paint.RGB(1, 2, 3), paint.RGB(100, 2, 3))
	}
	draw()
	if n := testing.AllocsPerRun(50, draw); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
