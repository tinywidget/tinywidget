package tinywidget_test

import (
	"fmt"
	"strconv"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

func ExampleMap() {
	count := tw.NewValue(1)
	text := tw.Map(count, strconv.Itoa)
	count.Set(41)
	count.Set(count.Get() + 1)
	fmt.Println(text.Get())
	// Output: 42
}

// Gauge is a widget of our own: a bar that is as long as its value says.
type Gauge struct {
	tw.Node // has everything a widget needs, except Layout
	Percent *tw.Value[int]
	stop    func()
}

// Mount is called when the gauge becomes part of an app.
func (g *Gauge) Mount()   { g.stop = g.Percent.Listen(g.MarkPaint) }
func (g *Gauge) Unmount() { g.stop() }

// Layout takes all the width there is.
func (g *Gauge) Layout(c tw.Constraints) tw.Size {
	return c.Constrain(tw.Size{W: c.MaxW, H: 40})
}

func (g *Gauge) Paint(c *paint.Canvas) {
	s, col := g.Size(), g.Theme().Colors
	c.Fill(paint.XYWH(0, 0, s.W, s.H), col.SurfaceContainer)
	c.Fill(paint.XYWH(0, 0, s.W*g.Percent.Get()/100, s.H), col.Primary)
}

// Pointer sets the value to where the finger is.
func (g *Gauge) Pointer(e tw.PointerEvent) {
	if e.Kind == tw.PointerDown || e.Kind == tw.PointerMove {
		g.Percent.Set(min(max(e.X*100/g.Size().W, 0), 100))
	}
}

// A widget of your own embeds Node and has a Layout method. The rest is
// optional. Package widgettest runs it without a screen.
func ExampleWidget() {
	percent := tw.NewValue(20)
	screen := widgettest.NewScreen(200, 100)
	app := tw.NewApp(screen, screen, &Gauge{Percent: percent})
	app.Step()

	screen.X, screen.Y, screen.Down = 150, 20, true // a finger
	app.Step()
	fmt.Println(percent.Get())
	// Output: 75
}
