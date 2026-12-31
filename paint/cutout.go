package paint

import (
	"unsafe"

	"github.com/tinywidget/tinywidget/meter"
)

// Cutout is a picture made of areas in single colours, such as one layer of an
// illustration. It takes little flash and is quick to draw, also at another
// size, because it is kept as runs of equal pixels and not pixel by pixel.
// Everything in it is a string, so that it can stay in flash. NewCutout makes
// one from pixels.
type Cutout struct {
	W, H int
	// Colors has 3 bytes for each colour: RGB565 with the low byte first, and
	// how much it covers, from 0 to 32. Color 0 is the one that can't be seen.
	Colors string
	// Rows has 3 bytes for each row, low first: where its runs start in Runs.
	Rows string
	// Runs has 2 bytes for each run: its colour, and how many pixels long it
	// is. What comes after a row's last run can't be seen.
	Runs string
}

// Cutout draws p with its top left at x, y.
func (c *Canvas) Cutout(p *Cutout, x, y int) { c.CutoutScaled(p, x, y, 1, 100) }

// CutoutScaled draws p with its top left at x, y and scale times as big. An
// opacity of 100 percent draws it as it is, and 0 not at all.
func (c *Canvas) CutoutScaled(p *Cutout, x, y int, scale float32, opacity int) {
	k := meter.Enter(meter.Cutout)
	c.doCutoutScaled(p, x, y, scale, opacity)
	meter.Leave(k)
}

func (c *Canvas) doCutoutScaled(p *Cutout, x, y int, scale float32, opacity int) {
	strength := uint32(min(max(opacity, 0), 100)*32+50) / 100
	step := int(scale*65536 + 0.5) // pixels of the canvas for one of p, times 65536
	if strength == 0 || step <= 0 {
		return
	}
	x, y = x+c.Origin.X, y+c.Origin.Y
	y0, y1 := max(c.Clip.Y0, y), min(c.Clip.Y1, y+p.H*step>>16)
	for yy := y0; yy < y1; yy++ {
		sy := yy - y
		if step != 65536 {
			sy = min((sy<<16+1<<15)/step, p.H-1)
		}
		r := p.Rows[3*sy:][:3]
		at := int(r[0]) | int(r[1])<<8 | int(r[2])<<16
		end := len(p.Runs)
		if sy+1 < p.H {
			r = p.Rows[3*sy+3:][:3]
			end = int(r[0]) | int(r[1])<<8 | int(r[2])<<16
		}
		row := c.Pix[yy*c.W:][:c.W]
		from, sx := x, 0
		if at >= end || end > len(p.Runs) {
			continue
		}
		runs := unsafe.Pointer(unsafe.StringData(p.Runs))
		for ; at < end && from < c.Clip.X1; at += 2 {
			run := (*[2]uint8)(unsafe.Add(runs, at))
			sx += int(run[1])
			to := x + sx
			if step != 65536 {
				to = x + sx*step>>16
			}
			a, b := max(from, c.Clip.X0), min(to, c.Clip.X1)
			from = to
			if a >= b || run[0] == 0 {
				continue
			}
			k := p.Colors[3*int(run[0]):][:3]
			n := uint32(k[2]) * strength >> 5
			if n == 0 {
				continue
			}
			col := uint16(k[0]) | uint16(k[1])<<8
			if b-a == 1 { // the smooth edges
				if n == 32 {
					row[a] = col
				} else {
					row[a] = blend(row[a], spread(col), n)
				}
				continue
			}
			part := row[a:b]
			if n == 32 {
				if len(part) >= 8 {
					fillRow(part, col, col)
					continue
				}
				for i := range part {
					part[i] = col
				}
				continue
			}
			blendRow(part, spread(col), n)
		}
	}
}

// NewCutout makes a Cutout from w x h colours, row after row. A colour that
// isn't set can't be seen. It returns nil if there are more than 255 different
// ones. It is for tools: it needs much memory.
func NewCutout(w, h int, pix []Color) *Cutout {
	index := map[Color]int{}
	colors := []byte{0, 0, 0}
	var rows, runs []byte
	for y := range h {
		rows = append(rows, byte(len(runs)), byte(len(runs)>>8), byte(len(runs)>>16))
		row := pix[y*w:][:w]
		for len(row) > 0 && !seen(row[len(row)-1]) {
			row = row[:len(row)-1]
		}
		for i := 0; i < len(row); {
			n := 1
			for i+n < len(row) && n < 255 && (row[i+n] == row[i] || !seen(row[i+n]) && !seen(row[i])) {
				n++
			}
			k := 0
			if col := row[i]; seen(col) {
				var ok bool
				if k, ok = index[col]; !ok {
					if k = len(colors) / 3; k > 255 {
						return nil
					}
					index[col] = k
					ink := col.ink()
					colors = append(colors, byte(ink.p), byte(ink.p>>8), byte(ink.opacity))
				}
			}
			runs = append(runs, byte(k), byte(n))
			i += n
		}
	}
	return &Cutout{W: w, H: h, Colors: string(colors), Rows: string(rows), Runs: string(runs)}
}

func seen(c Color) bool { return c.Set() && c&clearMask>>clearShift < 32 }

// Fade paints col over a rectangle, with an opacity in percent that goes from
// top to bottom. It makes text on a picture easier to read.
func (c *Canvas) Fade(r Rect, col Color, top, bottom int) {
	k := meter.Enter(meter.Gradient)
	c.doFade(r, col, top, bottom)
	meter.Leave(k)
}

func (c *Canvas) doFade(r Rect, col Color, top, bottom int) {
	r = r.Add(c.Origin)
	see := r.Intersect(c.Clip)
	if see.Empty() || !col.Set() {
		return
	}
	k := col.ink()
	last := max(r.H()-1, 1)
	for y := see.Y0; y < see.Y1; y++ {
		at := y - r.Y0
		// In 16ths of a step, which the pixels around share between them.
		n := (top*(last-at) + bottom*at) * 32 * 16 / (100 * last)
		var a [4]uint32
		for i := range a {
			a[i] = uint32(min(max((n+int(dither[at&3][i]))>>4, 0), 32))
		}
		if a[0]|a[1]|a[2]|a[3] == 0 {
			continue
		}
		row := c.Pix[y*c.W+see.X0 : y*c.W+see.X1]
		if a[0] == a[1] && a[1] == a[2] && a[2] == a[3] {
			blendRow(row, k.over, a[0])
			continue
		}
		x := see.X0 - r.X0
		var keep, add [4]uint32
		for i := range a {
			n := a[(x+i)&3]
			keep[i], add[i] = 32-n, k.over*n
		}
		if len(row) >= 16 && uintptr(unsafe.Pointer(&row[0]))&2 == 0 {
			// Pixels that are 4 apart are blended together.
			var q [4]pair
			for i := range q {
				q[i] = newPair(k.over, a[(x+i)&3])
			}
			k0, k1, k2, k3 := q[0], q[1], q[2], q[3]
			p := unsafe.Pointer(&row[0])
			n := len(row) / 8
			for i := range n {
				w := (*[4]uint32)(unsafe.Add(p, 16*i))
				w0, w1, w2, w3 := w[0], w[1], w[2], w[3]
				a, b := k0.on(w0&0xFFFF|w2<<16), k1.on(w0>>16|w2&0xFFFF0000)
				w[0], w[2] = a&0xFFFF|b<<16, a>>16|b&0xFFFF0000
				a, b = k2.on(w1&0xFFFF|w3<<16), k3.on(w1>>16|w3&0xFFFF0000)
				w[1], w[3] = a&0xFFFF|b<<16, a>>16|b&0xFFFF0000
			}
			row = row[8*n:]
		}
		for i, under := range row {
			m := (spread(under)*keep[i&3] + add[i&3]) >> 5 & 0x07E0F81F
			row[i] = uint16(m | m>>16)
		}
	}
}
