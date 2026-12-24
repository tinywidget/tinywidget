package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// Icon shows a picture from package github.com/tinywidget/tinywidget/paint/icons.
type Icon struct {
	Node
	Icon  *paint.Icon
	Color paint.Color // the theme's OnSurfaceVariant if not set
}

func (i *Icon) Layout(Constraints) Size {
	n := i.Theme().Icon(i.Icon).Size
	return Size{n, n}
}

func (i *Icon) Paint(c *paint.Canvas) {
	icon := i.Theme().Icon(i.Icon)
	c.Icon(icon, (i.size.W-icon.Size)/2, (i.size.H-icon.Size)/2, i.Color.Or(i.Theme().Colors.OnSurfaceVariant))
}

// IconButton is an icon to tap.
type IconButton struct {
	Node
	Icon      *paint.Icon
	Color     paint.Color // the theme's OnSurfaceVariant if not set
	OnPressed func()
	press
}

func (b *IconButton) Layout(Constraints) Size {
	h := b.Theme().ButtonHeight
	return Size{h, h}
}

func (b *IconButton) Pointer(e PointerEvent) { b.handle(&b.Node, e, b.OnPressed) }

func (b *IconButton) CanFocus() bool                { return b.OnPressed != nil }
func (b *IconButton) Key(k Key) bool                { return tapKey(k, b.OnPressed) }
func (b *IconButton) FocusShape() (paint.Rect, int) { return b.whole(), b.size.H / 2 }

func (b *IconButton) Paint(c *paint.Canvas) {
	col := &b.Theme().Colors
	front := b.Color.Or(col.OnSurfaceVariant)
	if b.OnPressed == nil {
		front = col.OnDisabled
	} else if b.pressed {
		c.RRect(paint.XYWH(0, 0, b.size.W, b.size.H), b.size.H/2, col.SurfacePressed)
	}
	icon := b.Theme().Icon(b.Icon)
	c.Icon(icon, (b.size.W-icon.Size)/2, (b.size.H-icon.Size)/2, front)
}
