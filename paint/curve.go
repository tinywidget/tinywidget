package paint

import (
	"unsafe"

	"github.com/tinywidget/tinywidget/meter"
)

// PointF is a position between pixels. 0, 0 is the top left corner of the
// first pixel, and 0.5, 0.5 its middle.
type PointF struct{ X, Y float32 }

// nearest has, for each pixel of a row, the square of its distance to a line.
// It is kept, so that drawing needs no memory.
var nearest []float32

// Polyline draws a line through points, with smooth edges and round ends and
// joints. A single point makes a dot. Widths below 1 count as 1.
func (c *Canvas) Polyline(points []PointF, width float32, col Color) {
	if !col.Set() || len(points) == 0 || c.Clip.Empty() {
		return
	}
	if len(nearest) < c.W {
		nearest = make([]float32, c.W)
	}
	// Pixels nearer than inner are covered, those further than outer aren't.
	half := max(width, 1) / 2
	outer, inner := (half+0.5)*(half+0.5), (half-0.5)*(half-0.5)
	reach := half + 0.5
	k := col.ink()
	ox, oy := float32(c.Origin.X), float32(c.Origin.Y)

	top, bottom := points[0].Y, points[0].Y
	for _, p := range points {
		top, bottom = min(top, p.Y), max(bottom, p.Y)
	}
	y0 := max(c.Clip.Y0, floor(top-reach+oy))
	y1 := min(c.Clip.Y1, floor(bottom+reach+oy)+1)
	for y := y0; y < y1; y++ {
		py := float32(y-c.Origin.Y) + 0.5
		from, to := c.Clip.X1, c.Clip.X0 // the pixels that nearest is about
		for i := range max(len(points)-1, 1) {
			a, b := points[i], points[min(i+1, len(points)-1)]
			if py < min(a.Y, b.Y)-reach || py > max(a.Y, b.Y)+reach {
				continue
			}
			x0, x1 := min(a.X, b.X)-reach, max(a.X, b.X)+reach
			dx, dy := b.X-a.X, b.Y-a.Y
			long := dx*dx + dy*dy
			if dy > 1 || dy < -1 {
				// Only the part of the row that is near the endless line.
				mid := a.X + (py-a.Y)*dx/dy
				side := reach * (1 + max(dx/dy, -dx/dy)) // a little too wide
				x0, x1 = max(x0, mid-side), min(x1, mid+side)
			}
			p0, p1 := max(c.Clip.X0, floor(x0+ox)), min(c.Clip.X1, floor(x1+ox)+1)
			if p0 >= p1 {
				continue
			}
			// Make nearest cover these pixels as well.
			if from >= to {
				from, to = p0, p0
			}
			for from > p0 {
				from--
				nearest[from] = outer
			}
			for to < p1 {
				nearest[to] = outer
				to++
			}
			for x := p0; x < p1; x++ {
				qx, qy := float32(x-c.Origin.X)+0.5-a.X, py-a.Y
				if t := qx*dx + qy*dy; t > 0 {
					if t >= long {
						qx, qy = qx-dx, qy-dy
					} else {
						t /= long
						qx, qy = qx-t*dx, qy-t*dy
					}
				}
				nearest[x] = min(nearest[x], qx*qx+qy*qy)
			}
		}
		row := c.Pix[y*c.W:][:c.W]
		for x := from; x < to; x++ {
			d := nearest[x]
			switch {
			case d >= outer:
			case d <= inner:
				row[x] = k.on(row[x], 32)
			default:
				// Two steps of Newton's method: the root is close to half, and
				// math.Sqrt is slow on chips that calculate with 32 bits.
				root := (half + d/half) / 2
				root = (root + d/root) / 2
				row[x] = k.on(row[x], uint8(min((reach-root)*32+0.5, 32)))
			}
		}
	}
}

func floor(x float32) int {
	n := int(x)
	if float32(n) > x {
		n--
	}
	return n
}

// dither spreads the steps between colours over 4 x 4 pixels.
var dither = [4][4]uint8{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

// Gradient fills a rectangle with colours from top to bottom. It mixes pixels
// of neighbouring colours, because RGB565 alone would show bands. Both colours
// count as solid.
func (c *Canvas) Gradient(r Rect, top, bottom Color) {
	k := meter.Enter(meter.Gradient)
	c.doGradient(r, top, bottom)
	meter.Leave(k)
}

func (c *Canvas) doGradient(r Rect, top, bottom Color) {
	r = r.Add(c.Origin)
	see := r.Intersect(c.Clip)
	if see.Empty() || !top.Set() || !bottom.Set() {
		return
	}
	last := max(r.H()-1, 1)
	for y := see.Y0; y < see.Y1; y++ {
		at := y - r.Y0
		var mixed [4]uint16
		for i := range mixed {
			add := int(dither[at&3][i])
			for _, ch := range [3]struct{ shift, mask int }{{0, 31}, {5, 63}, {11, 31}} {
				a, b := int(top)>>ch.shift&ch.mask, int(bottom)>>ch.shift&ch.mask
				v := (a*(last-at) + b*at) * 16 / last
				mixed[i] |= uint16((v+add)/16) << ch.shift
			}
		}
		row := c.Pix[y*c.W+see.X0 : y*c.W+see.X1]
		x := see.X0 - r.X0
		if mixed[0] == mixed[2] && mixed[1] == mixed[3] {
			fillRow(row, mixed[x&1], mixed[x&1^1])
			continue
		}
		for len(row) > 0 && (x&3 != 0 || uintptr(unsafe.Pointer(&row[0]))&2 != 0) && x < see.X0-r.X0+4 {
			row[0] = mixed[x&3]
			row = row[1:]
			x++
		}
		// Four pixels at a time, in two words.
		var turned [4]uint16
		for i := range turned {
			turned[i] = mixed[(x+i)&3]
		}
		if n := len(row) / 4; n > 0 && uintptr(unsafe.Pointer(&row[0]))&2 == 0 {
			w0, w1 := uint32(turned[0])|uint32(turned[1])<<16, uint32(turned[2])|uint32(turned[3])<<16
			p := unsafe.Pointer(&row[0])
			for i := range n {
				w := (*[2]uint32)(unsafe.Add(p, 8*i))
				w[0], w[1] = w0, w1
			}
			row = row[4*n:]
		}
		for i := range row {
			row[i] = turned[i&3]
		}
	}
}
