package tinywidget

import "github.com/tinywidget/tinywidget/scroll"

// PageView shows one of its children at a time, as big as itself. A swipe
// to the left or right goes to the next one. Buttons in the pages work, and it
// can be inside a vertical scroll view.
//
// For pages that are painted in layers which move at different speeds, make a
// widget of your own with a scroll.Pager instead.
type PageView struct {
	Node
	Children []Widget
	// InitialPage is the first to be seen.
	InitialPage   int
	OnPageChanged func(page int)

	view SingleChildScrollView
	row  pageRow
	page int
}

func (p *PageView) Mount() {
	p.row.of = p
	p.view.ScrollDirection, p.view.Child, p.view.HideScrollBar = Horizontal, &p.row, true
	p.view.OnScroll = p.scrolled
	p.page = min(max(p.InitialPage, 0), max(len(p.Children)-1, 0))
	p.view.view.pos = scroll.Scroller{}
	p.view.view.offset = 0
}

// Page is the page that can be seen.
func (p *PageView) Page() int { return p.page }

// ShowPage goes to a page smoothly.
func (p *PageView) ShowPage(page int) { p.view.ScrollTo(page * p.size.W) }

func (p *PageView) ChildCount() int    { return 1 }
func (p *PageView) ChildAt(int) Widget { return &p.view }

func (p *PageView) Layout(c Constraints) Size {
	s := viewSize(c)
	if s.W != p.row.page.W { // stay on the page
		p.view.view.pos.Jump(float32(p.page * s.W))
		p.view.view.offset = p.page * s.W
	}
	p.row.page = s
	p.row.needsLayout = true
	p.view.view.pos.Snap = float32(s.W)
	p.view.needsLayout = true
	return layoutOnly(&p.view, Tight(s.W, s.H))
}

func (p *PageView) scrolled(offset int) {
	if p.size.W == 0 {
		return
	}
	page := min(max((offset+p.size.W/2)/p.size.W, 0), len(p.Children)-1)
	if page != p.page {
		p.page = page
		if p.OnPageChanged != nil {
			p.OnPageChanged(page)
		}
	}
}

// pageRow puts a PageView's children next to each other.
type pageRow struct {
	Node
	of   *PageView
	page Size
}

func (r *pageRow) ChildCount() int      { return len(r.of.Children) }
func (r *pageRow) ChildAt(i int) Widget { return r.of.Children[i] }

func (r *pageRow) Layout(Constraints) Size {
	for i, w := range r.of.Children {
		LayoutChild(w, Tight(r.page.W, r.page.H))
		PlaceChild(w, i*r.page.W, 0)
	}
	return Size{r.page.W * len(r.of.Children), r.page.H}
}
