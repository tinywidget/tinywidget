package paint

import (
	"math/rand"
	"testing"
)

// The loops are written for speed. These are the plain versions.

func plainScaled(c *Canvas, r Rect, p *Picture) {
	r = r.Add(c.Origin)
	see := r.Intersect(c.Clip)
	dx, dy := p.W<<16/r.W(), p.H<<16/r.H()
	for y := see.Y0; y < see.Y1; y++ {
		sy := min(max((y-r.Y0)*dy+dy/2-1<<15, 0), (p.H-1)<<16)
		y0, fy := sy>>16, uint32(sy>>11&31)
		y1 := min(y0+1, p.H-1)
		for x := see.X0; x < see.X1; x++ {
			sx := min(max((x-r.X0)*dx+dx/2-1<<15, 0), (p.W-1)<<16)
			x0, fx := sx>>16, uint32(sx>>11&31)
			x1 := min(x0+1, p.W-1)
			above := blend(p.pixel(x0, y0), spread(p.pixel(x1, y0)), fx)
			below := blend(p.pixel(x0, y1), spread(p.pixel(x1, y1)), fx)
			c.Pix[y*c.W+x] = blend(above, spread(below), fy)
		}
	}
}

func noise(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return string(b)
}

func TestFastPictures(t *testing.T) {
	const w, h = 90, 70
	for range 3000 {
		pw, ph := 1+rand.Intn(60), 1+rand.Intn(60)
		p := &Picture{W: pw, H: ph, Pix: noise(pw * ph), Palette: noise(512)}
		if rand.Intn(2) == 0 {
			p = &Picture{W: pw, H: ph, Pix: noise(2 * pw * ph)}
		}
		x0, y0 := rand.Intn(w), rand.Intn(h)
		clip := Rect{x0, y0, x0 + 1 + rand.Intn(w-x0), y0 + 1 + rand.Intn(h-y0)}
		r := XYWH(rand.Intn(w)-20, rand.Intn(h)-20, 1+rand.Intn(100), 1+rand.Intn(100))
		a, b := NewCanvas(make([]uint16, w*h), w, h), NewCanvas(make([]uint16, w*h), w, h)
		a.Clip, b.Clip = clip, clip
		a.PictureScaled(r, p)
		plainScaled(&b, r, p)
		same(t, "PictureScaled", &a, &b)
		a.Picture(p, r.X0, r.Y0)
		see := XYWH(r.X0, r.Y0, pw, ph).Intersect(clip)
		for y := see.Y0; y < see.Y1; y++ {
			for x := see.X0; x < see.X1; x++ {
				b.Pix[y*w+x] = p.pixel(x-r.X0, y-r.Y0)
			}
		}
		same(t, "Picture", &a, &b)
	}
}

func same(t *testing.T, what string, a, b *Canvas) {
	t.Helper()
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			t.Fatalf("%s: pixel %d, %d is %04x, not %04x", what, i%a.W, i/a.W, a.Pix[i], b.Pix[i])
		}
	}
}

func TestFastRows(t *testing.T) {
	const w, h = 61, 37
	for range 20000 {
		x0, y0 := rand.Intn(w), rand.Intn(h)
		clip := Rect{x0, y0, x0 + 1 + rand.Intn(w-x0), y0 + 1 + rand.Intn(h-y0)}
		r := XYWH(rand.Intn(w)-9, rand.Intn(h)-9, 1+rand.Intn(w), 1+rand.Intn(h))
		a, b := NewCanvas(make([]uint16, w*h), w, h), NewCanvas(make([]uint16, w*h), w, h)
		for i := range a.Pix {
			a.Pix[i] = uint16(rand.Uint32())
		}
		copy(b.Pix, a.Pix)
		a.Clip = clip
		top, bottom := Hex(rand.Uint32()&0xFFFFFF), Hex(rand.Uint32()&0xFFFFFF)
		see := r.Intersect(clip)
		what := ""
		var at func(under uint16, x, y int) uint16
		last := max(r.H()-1, 1)
		switch rand.Intn(3) {
		case 0:
			what = "Fill"
			col := top.WithOpacity(rand.Intn(150))
			a.Fill(r, col)
			k := col.ink()
			at = func(under uint16, x, y int) uint16 { return k.on(under, 32) }
		case 1:
			what = "Gradient"
			a.Gradient(r, top, bottom)
			at = func(_ uint16, x, y int) (p uint16) {
				for _, ch := range [3]struct{ shift, mask int }{{0, 31}, {5, 63}, {11, 31}} {
					from, to := int(top)>>ch.shift&ch.mask, int(bottom)>>ch.shift&ch.mask
					p |= uint16(((from*(last-y)+to*y)*16/last+int(dither[y&3][x&3]))/16) << ch.shift
				}
				return p
			}
		case 2:
			what = "Fade"
			from, to := rand.Intn(101), rand.Intn(101)
			a.Fade(r, top, from, to)
			at = func(under uint16, x, y int) uint16 {
				n := (from*(last-y) + to*y) * 32 * 16 / (100 * last)
				return blend(under, spread(top.Pixel()), uint32(min(max((n+int(dither[y&3][x&3]))>>4, 0), 32)))
			}
		}
		for y := see.Y0; y < see.Y1; y++ {
			for x := see.X0; x < see.X1; x++ {
				b.Pix[y*w+x] = at(b.Pix[y*w+x], x-r.X0, y-r.Y0)
			}
		}
		same(t, what, &a, &b)
	}
}
