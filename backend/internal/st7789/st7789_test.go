package st7789

import (
	"testing"
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

type pin struct{ high bool }

func (p *pin) Set(high bool) { p.high = high }

// chip is an ST7789 as seen from the bus.
type chip struct {
	t              *testing.T
	dc, cs, rst    pin
	cmd            byte
	args           []byte
	seen           []byte
	mem            [320][320]uint16
	x0, x1, y0, y1 int
	x, y           int
}

func (c *chip) WritePixels(pix []uint16) error {
	for _, p := range pix {
		c.Write([]byte{byte(p >> 8), byte(p)})
	}
	return nil
}

func (c *chip) Write(w []byte) error {
	if c.cs.high || !c.rst.high {
		c.t.Error("sent while not selected or in reset")
	}
	for _, b := range w {
		if !c.dc.high {
			c.cmd, c.args = b, nil
			c.seen = append(c.seen, b)
			c.x, c.y = c.x0, c.y0
			continue
		}
		c.args = append(c.args, b)
		n := len(c.args)
		switch {
		case c.cmd == cmdCASET && n == 4:
			c.x0, c.x1 = int(c.args[0])<<8|int(c.args[1]), int(c.args[2])<<8|int(c.args[3])
		case c.cmd == cmdRASET && n == 4:
			c.y0, c.y1 = int(c.args[0])<<8|int(c.args[1]), int(c.args[2])<<8|int(c.args[3])
		case c.cmd == cmdRAMWR && n%2 == 0:
			if c.y > c.y1 {
				c.t.Fatal("more pixels than fit")
			}
			c.mem[c.y][c.x] = uint16(c.args[n-2])<<8 | uint16(b)
			if c.x++; c.x > c.x1 {
				c.x, c.y = c.x0, c.y+1
			}
		}
	}
	return nil
}

func TestDraw(t *testing.T) {
	sleep = func(time.Duration) {}
	const w, h, x0, y0 = 284, 76, 18, 82
	c := &chip{t: t}
	d, err := New(Config{Bus: c, DC: &c.dc, CS: &c.cs, Reset: &c.rst, W: w, H: h, X: x0, Y: y0, MADCTL: Landscape, Inverted: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x01\x11\x3A\x36\x21\x13"; string(c.seen) != want {
		t.Errorf("setup: % x, want % x", c.seen, want)
	}
	pix := make([]uint16, w*h)
	for i := range pix {
		pix[i] = uint16(i + 1)
	}
	for _, r := range []paint.Rect{{X0: 3, Y0: 5, X1: 40, Y1: 9}, {X1: w, Y1: h}, {X0: 280, Y0: 70, X1: 300, Y1: 90}, {}} {
		c.mem = [320][320]uint16{}
		if err := d.Draw(pix, r); err != nil {
			t.Fatal(err)
		}
		in := r.Intersect(paint.Rect{X1: w, Y1: h})
		for y := range 320 {
			for x := range 320 {
				want := uint16(0)
				if px, py := x-x0, y-y0; px >= in.X0 && px < in.X1 && py >= in.Y0 && py < in.Y1 {
					want = pix[py*w+px]
				}
				if c.mem[y][x] != want {
					t.Fatalf("%v: pixel %d,%d is %d, want %d", r, x, y, c.mem[y][x], want)
				}
			}
		}
	}
	if !c.cs.high {
		t.Error("still selected")
	}
}
