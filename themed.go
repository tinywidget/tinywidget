package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// Themed gives everything inside it another look, like Flutter's Theme:
//
//	&tw.Themed{
//		Data:  tw.Theme{Colors: tw.ColorScheme{Primary: paint.Hex(0x1F8A5B)}},
//		Child: page,
//	}
//
// Colours, sizes and fonts that Data doesn't set are those around it, also
// after App.SetTheme.
//
// Dialogs, other pages, snack bars and the keyboard aren't inside it. For the
// whole app, use App.SetTheme. Themed paints nothing itself, so what is behind
// its child stays as it is.
type Themed struct {
	Node
	Data  Theme // call MarkLayout after a change
	Child Widget

	outer *Theme
	inner Theme // Data, with the rest from outer
}

func (t *Themed) Mount() {
	t.outer = t.theme
	t.update()
	t.theme = &t.inner
}

// update returns whether the theme has changed.
func (t *Themed) update() bool {
	th := t.Data
	th.fill(&t.outer.Colors, &t.outer.Sizes)
	if th == t.inner {
		return false
	}
	t.inner = th
	return true
}

func (t *Themed) ChildCount() int    { return one(t.Child) }
func (t *Themed) ChildAt(int) Widget { return t.Child }

func (t *Themed) Layout(c Constraints) Size {
	if t.update() && t.Child != nil {
		retheme(t.Child, &t.inner)
	}
	return layoutOnly(t.Child, c)
}

// retheme gives w and everything in it the theme th, which may be the same one
// with other contents. All of it is laid out and painted again.
func retheme(w Widget, th *Theme) {
	n := w.Base()
	n.theme = th
	n.needsLayout, n.needsPaint = true, true
	switch w := w.(type) {
	case *Themed:
		w.outer = th
		w.update()
		n.theme = &w.inner
		th = n.theme
	case *ListView:
		w.view.retheme(th)
		for _, row := range w.rows {
			if row != nil {
				retheme(row, th)
			}
		}
	case *SingleChildScrollView:
		if !w.sideways() {
			w.view.retheme(th)
			if w.Child != nil {
				retheme(w.Child, th)
			}
		}
	}
	for i := range w.ChildCount() {
		retheme(w.ChildAt(i), th)
	}
}

func (v *viewport) retheme(th *Theme) {
	v.theme = th
	v.needsLayout = true
	v.fillBlank()
	v.repaint() // lists build and lay out their rows again for this
}

// themeAround is the theme that w got from its parent.
func themeAround(w Widget) *Theme {
	if t, ok := w.(*Themed); ok {
		return t.outer
	}
	return w.Base().theme
}

// fill takes what t doesn't set from others.
func (t *Theme) fill(colors *ColorScheme, sizes *Sizes) {
	c := &t.Colors
	if c.Primary.Set() && !c.PrimaryPressed.Set() {
		c.PrimaryPressed = c.Primary.Mix(paint.RGB(0, 0, 0), 7)
	}
	theirs := colors.all()
	for i, k := range c.all() {
		*k = k.Or(*theirs[i])
	}
	t.Sizes.fill(sizes)
}

func (c *ColorScheme) all() [20]*paint.Color {
	return [...]*paint.Color{
		&c.Primary, &c.OnPrimary, &c.Surface, &c.OnSurface, &c.SurfaceContainer, &c.OnSurfaceVariant,
		&c.PrimaryPressed, &c.SurfacePressed, &c.DisabledSurface, &c.OnDisabled, &c.OutlineVariant,
		&c.ScrollBar, &c.SurfaceContainerHighest, &c.Error, &c.Key, &c.KeySpecial, &c.Dialog,
		&c.InverseSurface, &c.OnInverseSurface, &c.Outline,
	}
}
