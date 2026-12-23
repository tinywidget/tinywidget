package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// region is a small set of rectangles to repaint.
type region struct {
	r [8]paint.Rect
	n int
}

// add includes s. It merges rectangles when painting them as one costs less
// than painting them apart, and when there is no room for another. Ones that
// only touch stay apart: a scrolling list next to a changed title is best
// copied by itself.
func (g *region) add(s paint.Rect) {
	if s.Empty() {
		return
	}
	for i := 0; i < g.n; i++ {
		u := g.r[i].Union(s)
		if g.r[i].Covers(s) {
			return
		}
		if u.Area() < g.r[i].Area()+s.Area() {
			// The bigger one may now touch others, so add it afresh.
			g.n--
			g.r[i] = g.r[g.n]
			g.add(u)
			return
		}
	}
	if g.n < len(g.r) {
		g.r[g.n] = s
		g.n++
		return
	}
	// Full: merge with the one that wastes the least.
	best, waste := 0, 0
	for i, r := range g.r {
		if w := r.Union(s).Area() - r.Area(); i == 0 || w < waste {
			best, waste = i, w
		}
	}
	u := g.r[best].Union(s)
	g.n--
	g.r[best] = g.r[g.n]
	g.add(u)
}

func (g *region) addAll(o *region) {
	for i := range o.n {
		g.add(o.r[i])
	}
}

func (g *region) rects() []paint.Rect { return g.r[:g.n] }
