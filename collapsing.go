package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// Collapser is a header that wants to know how far it has collapsed.
type Collapser interface {
	Widget
	// Collapse is called before a layout when the scroll position changed. t
	// goes from 0, all of the header can be seen, to 1, it is as low as it
	// gets. offset is how far the contents are scrolled, in pixels: below 0
	// while they are pulled down past their start.
	Collapse(t float32, offset int)
}

// CollapsingScrollView scrolls a child under a header, which gets lower at
// first and then stays at the top, like Flutter's SliverAppBar with pinned set
// in a CustomScrollView. Pulling the contents down makes the header higher.
//
// The header is laid out at each height. So it should paint itself from its
// size, or have its contents at the top or the bottom. Where it lets a finger
// through, that scrolls the contents.
type CollapsingScrollView struct {
	Node
	Header               Widget // may be a Collapser
	MaxHeight, MinHeight int
	Child                Widget
	HideScrollBar        bool
	OnScroll             func(offset int)
	OnPull               func(by int) // see SingleChildScrollView

	view SingleChildScrollView
	col  Column
	gap  SizedBox
}

func (s *CollapsingScrollView) Mount() {
	s.gap = SizedBox{Height: s.MaxHeight}
	s.col = Column{
		MainAxisSize: MainAxisMin, CrossAxisAlignment: CrossAxisStretch,
		Children: []Widget{&s.gap, s.Child},
	}
	s.view.Child, s.view.HideScrollBar, s.view.OnScroll = &s.col, s.HideScrollBar, s.scrolled
	s.view.OnPull = s.OnPull
	s.tell()
}

// Offset is how far the contents are scrolled, in pixels.
func (s *CollapsingScrollView) Offset() int { return s.view.Offset() }

// ScrollTo moves smoothly to an offset.
func (s *CollapsingScrollView) ScrollTo(at int) { s.view.ScrollTo(at) }

// JumpTo goes to an offset at once.
func (s *CollapsingScrollView) JumpTo(at int) { s.view.JumpTo(at) }

func (s *CollapsingScrollView) scrolled(offset int) {
	s.tell()
	if s.OnScroll != nil {
		s.OnScroll(offset)
	}
}

func (s *CollapsingScrollView) tell() {
	if h, ok := s.Header.(Collapser); ok {
		at := s.view.Offset()
		h.Collapse(min(max(float32(at)/float32(max(s.MaxHeight-s.MinHeight, 1)), 0), 1), at)
	}
	s.markChildren()
}

func (s *CollapsingScrollView) ChildCount() int { return 2 }
func (s *CollapsingScrollView) ChildAt(i int) Widget {
	if i == 0 {
		return &s.view
	}
	return s.Header
}

func (s *CollapsingScrollView) Layout(c Constraints) Size {
	size := viewSize(c)
	LayoutChild(&s.view, Tight(size.W, size.H))
	PlaceChild(&s.view, 0, 0)
	h := min(max(s.MaxHeight-s.view.Offset(), s.MinHeight), size.H)
	LayoutChild(s.Header, Tight(size.W, h))
	PlaceChild(s.Header, 0, 0)
	return size
}

// headerCut is the part of clip that a header with something solid leaves.
func (s *CollapsingScrollView) headerCut(clip, bound paint.Rect) paint.Rect {
	return cutOff(s.Header, clip, bound)
}
