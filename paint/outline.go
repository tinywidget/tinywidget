package paint

import "github.com/tinywidget/tinywidget/meter"

// RRectOutline paints a line of the given width along the inside of a
// rectangle with smooth rounded corners. See RRect for the radius.
func (c *Canvas) RRectOutline(r Rect, radius, width int, col Color) {
	k := meter.Enter(meter.Fill)
	c.doRRectOutline(r, radius, width, col)
	meter.Leave(k)
}

func (c *Canvas) doRRectOutline(r Rect, radius, width int, col Color) {
	width = min(width, (r.W()+1)/2, (r.H()+1)/2)
	if width <= 0 || !col.Set() {
		return
	}
	// The corners are painted pixel by pixel, the rest is four bars.
	radius = max(min(radius, r.W()/2, r.H()/2), 0)
	n := max(radius, width)
	if 2*n > r.W() || 2*n > r.H() { // hardly bigger than its line
		c.RRect(r, radius, col)
		return
	}
	c.Fill(Rect{r.X0 + n, r.Y0, r.X1 - n, r.Y0 + width}, col)
	c.Fill(Rect{r.X0 + n, r.Y1 - width, r.X1 - n, r.Y1}, col)
	c.Fill(Rect{r.X0, r.Y0 + n, r.X0 + width, r.Y1 - n}, col)
	c.Fill(Rect{r.X1 - width, r.Y0 + n, r.X1, r.Y1 - n}, col)

	var outer, inner []uint8
	if radius > 0 {
		outer = corner(radius)
	}
	hole := max(radius-width, 0) // the radius of the inner edge
	if hole > 0 {
		inner = corner(hole)
	}
	// covered is how much of a pixel a corner with this radius covers.
	covered := func(mask []uint8, radius, x, y int) uint8 {
		switch {
		case x < 0 || y < 0:
			return 0
		case x >= radius || y >= radius:
			return 32
		}
		return mask[y*radius+x]
	}
	k := col.ink()
	at := r.Add(c.Origin)
	for my := range n {
		for _, y := range [2]int{at.Y0 + my, at.Y1 - 1 - my} {
			if y < c.Clip.Y0 || y >= c.Clip.Y1 {
				continue
			}
			row := c.Pix[y*c.W:][:c.W]
			for mx := range n {
				a := covered(outer, radius, mx, my) - covered(inner, hole, mx-width, my-width)
				if a == 0 {
					continue
				}
				if x := at.X0 + mx; x >= c.Clip.X0 && x < c.Clip.X1 {
					row[x] = k.on(row[x], a)
				}
				if x := at.X1 - 1 - mx; x >= c.Clip.X0 && x < c.Clip.X1 {
					row[x] = k.on(row[x], a)
				}
			}
		}
	}
}
