package paint_test

import (
	"math/rand"
	"testing"

	"github.com/tinywidget/tinywidget/paint"
)

// blobs are colours as an illustration has them: areas, holes, soft edges.
func blobs(w, h int) []paint.Color {
	cols := []paint.Color{0, paint.Hex(0xE07030), paint.Hex(0x204060), paint.Hex(0xF0E0C0).WithOpacity(50), paint.Hex(0x000000)}
	pix := make([]paint.Color, w*h)
	for y := range h {
		for x := 0; x < w; {
			col := cols[rand.Intn(len(cols))]
			for n := 1 + rand.Intn(w); n > 0 && x < w; n-- {
				pix[y*w+x] = col
				x++
			}
		}
	}
	return pix
}

func TestCutoutPixels(t *testing.T) {
	const w, h = 300, 9 // runs can be longer than 255
	for range 50 {
		src := blobs(w, h)
		p := paint.NewCutout(w, h, src)
		got, want := make([]uint16, 320*20), make([]uint16, 320*20)
		for i := range got {
			got[i] = 0x1234
			want[i] = 0x1234
		}
		a, b := paint.NewCanvas(got, 320, 20), paint.NewCanvas(want, 320, 20)
		x, y := rand.Intn(60)-30, rand.Intn(20)-5
		clip := paint.Rect{X0: rand.Intn(50), Y0: rand.Intn(8), X1: 320 - rand.Intn(50), Y1: 20 - rand.Intn(8)}
		a.Clip, b.Clip = clip, clip
		a.Cutout(p, x, y)
		for i, col := range src {
			b.Fill(paint.XYWH(x+i%w, y+i/w, 1, 1), col)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("pixel %d, %d is %x, want %x", i%320, i/320, got[i], want[i])
			}
		}
	}
}

func TestCutoutScaled(t *testing.T) {
	red, blue := paint.Hex(0xFF0000), paint.Hex(0x0000FF)
	p := paint.NewCutout(4, 2, []paint.Color{red, red, blue, 0, blue, 0, 0, red})
	pix := make([]uint16, 16*8)
	c := paint.NewCanvas(pix, 16, 8)
	c.CutoutScaled(p, 2, 1, 2, 100)
	want := []string{
		"................",
		"..rrrrbb........",
		"..rrrrbb........",
		"..bb....rr......",
		"..bb....rr......",
		"................",
	}
	for y, line := range want {
		for x, ch := range line {
			col := map[rune]uint16{'.': 0, 'r': red.Pixel(), 'b': blue.Pixel()}[ch]
			if got := pix[y*16+x]; got != col {
				t.Errorf("pixel %d, %d is %x, want %x", x, y, got, col)
			}
		}
	}
	clear(pix)
	c.CutoutScaled(p, 0, 0, 1, 0)
	c.CutoutScaled(p, 0, 0, 0, 100)
	for i, got := range pix {
		if got != 0 {
			t.Fatal("something was drawn at", i)
		}
	}
	if paint.NewCutout(20, 20, manyColors(400)) != nil {
		t.Error("a Cutout with 400 colours")
	}
	n := testing.AllocsPerRun(10, func() { c.CutoutScaled(p, 0, 0, 1.7, 60) })
	if n != 0 {
		t.Error(n, "allocations")
	}
}

func manyColors(n int) []paint.Color {
	pix := make([]paint.Color, n)
	for i := range pix {
		pix[i] = paint.Color(1<<31 | uint32(i))
	}
	return pix
}

func TestPalettePicture(t *testing.T) {
	const w, h = 9, 6
	full := randomPicture(w, h, true)
	palette, pix := "", ""
	for i := range w * h {
		palette += full.Pix[2*i : 2*i+2]
		pix += string([]byte{byte(i)})
	}
	small := &paint.Picture{W: w, H: h, Pix: pix, Palette: palette, Alpha: full.Alpha}
	for _, alpha := range []string{full.Alpha, ""} {
		full.Alpha, small.Alpha = alpha, alpha
		for _, radius := range []int{0, 3} {
			a, b := make([]uint16, 12*8), make([]uint16, 12*8)
			ca, cb := paint.NewCanvas(a, 12, 8), paint.NewCanvas(b, 12, 8)
			ca.PictureIn(paint.XYWH(1, 1, w, h), full, radius)
			cb.PictureIn(paint.XYWH(1, 1, w, h), small, radius)
			for i := range a {
				if a[i] != b[i] {
					t.Fatalf("radius %d: pixel %d is %x with a palette, and %x without", radius, i, b[i], a[i])
				}
			}
		}
	}
}

func TestPictureScaled(t *testing.T) {
	for _, alpha := range []bool{false, true} {
		p := randomPicture(8, 6, alpha)
		a, b := make([]uint16, 80), make([]uint16, 80)
		ca, cb := paint.NewCanvas(a, 10, 8), paint.NewCanvas(b, 10, 8)
		ca.Picture(p, 1, 1)
		cb.PictureScaled(paint.XYWH(1, 1, 8, 6), p)
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("at its own size, pixel %d is %x and should be %x", i, b[i], a[i])
			}
		}
	}
	// Twice as big, a step between two colours gets soft.
	p := &paint.Picture{W: 2, H: 1, Pix: "\x00\x00\x1f\x00"}
	pix := make([]uint16, 8)
	c := paint.NewCanvas(pix, 4, 2)
	c.PictureScaled(paint.XYWH(0, 0, 4, 2), p)
	if pix[0] != 0 || pix[3] != 31 || pix[1] == 0 || pix[1] >= pix[2] || pix[2] >= 31 {
		t.Errorf("the row is %v", pix[:4])
	}
}

func TestFade(t *testing.T) {
	pix := make([]uint16, 8*64)
	c := paint.NewCanvas(pix, 8, 64)
	c.Fade(paint.XYWH(0, 0, 8, 64), paint.Hex(0xFFFFFF), 0, 100)
	if pix[0] != 0 || pix[len(pix)-1] != 0xFFFF {
		t.Errorf("it goes from %x to %x", pix[0], pix[len(pix)-1])
	}
	sum := func(y int) (n int) {
		for _, p := range pix[y*8:][:8] {
			n += int(p & 31)
		}
		return n
	}
	for y := 4; y < 64; y += 4 {
		if sum(y) < sum(y-4) {
			t.Errorf("row %d is darker than row %d", y, y-4)
		}
	}
}
