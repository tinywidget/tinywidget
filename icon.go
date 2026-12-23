package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// Icon shows a picture from package github.com/tinywidget/tinywidget/paint/icons.
type Icon struct {
	Node
	Icon  *paint.Icon
	Color paint.Color // the theme's OnSurfaceVariant if not set
}

func (i *Icon) Layout(Constraints) Size { return Size{i.Icon.Size, i.Icon.Size} }

func (i *Icon) Paint(c *paint.Canvas) {
	c.Icon(i.Icon, (i.size.W-i.Icon.Size)/2, (i.size.H-i.Icon.Size)/2, i.Color.Or(i.Theme().Colors.OnSurfaceVariant))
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

func (b *IconButton) Paint(c *paint.Canvas) {
	col := &b.Theme().Colors
	front := b.Color.Or(col.OnSurfaceVariant)
	if b.OnPressed == nil {
		front = col.OnDisabled
	} else if b.pressed {
		c.RRect(paint.XYWH(0, 0, b.size.W, b.size.H), b.size.H/2, col.SurfacePressed)
	}
	c.Icon(b.Icon, (b.size.W-b.Icon.Size)/2, (b.size.H-b.Icon.Size)/2, front)
}
