package tinywidget

import (
	"sync"
	"time"

	"tinywidget/paint"
)

// Display is a screen with a hidden framebuffer to draw in.
type Display interface {
	Size() (w, h int)
	// Back returns the hidden framebuffer, RGB565, row after row.
	Back() []uint16
	// Show puts the hidden framebuffer on the screen and makes the other one
	// the hidden one. Only the pixels in changed were written since it was
	// hidden. If Show has to wait, it lets other goroutines run.
	Show(changed []paint.Rect) error
}

// Pointer is a touchscreen or a mouse. Read returns where the finger is, and
// may repeat the last answer if it knows nothing new.
type Pointer interface {
	Read() (x, y int, down bool, err error)
}

// App shows a tree of widgets on a display.
type App struct {
	display Display
	pointer Pointer
	root    Widget
	theme   *Theme
	w, h    int

	needsLayout bool
	damage      region // changed since the last frame
	stale       region // changed in the last frame, so old in the hidden one
	canvas      paint.Canvas

	down   bool
	target Widget // gets the pointer's events until it lifts

	mu     sync.Mutex
	posted []func()
	spare  []func()

	// Stats count since the start.
	Stats struct {
		Frames        int // frames drawn
		Pixels        int // pixels repainted
		PointerErrors int
	}
}

// NewApp makes an app that shows root on the whole display, in the Light
// theme. The pointer may be nil.
func NewApp(d Display, p Pointer, root Widget) *App {
	a := &App{display: d, pointer: p, root: root, theme: &Light, needsLayout: true}
	a.w, a.h = d.Size()
	a.damage.add(paint.Rect{X1: a.w, Y1: a.h})
	mount(a, nil, root)
	return a
}

// Theme returns the app's theme.
func (a *App) Theme() *Theme { return a.theme }

// SetTheme changes the look of the whole app.
func (a *App) SetTheme(t *Theme) {
	a.theme = t
	a.needsLayout = true
	relayout(a.root)
	a.damage.add(paint.Rect{X1: a.w, Y1: a.h})
}

// mark asks for the part of r that is on the screen to be repainted.
func (a *App) mark(r paint.Rect) { a.damage.add(r.Intersect(paint.Rect{X1: a.w, Y1: a.h})) }

func relayout(w Widget) {
	w.Base().needsLayout = true
	for i := range w.ChildCount() {
		relayout(w.ChildAt(i))
	}
}

// Post runs f before the next frame, on the goroutine that runs the app. It
// is the one method other goroutines may call.
func (a *App) Post(f func()) {
	a.mu.Lock()
	a.posted = append(a.posted, f)
	a.mu.Unlock()
}

// Run shows the app until the display fails.
func (a *App) Run() error {
	for {
		drawn, err := a.Step()
		if err != nil {
			return err
		}
		if !drawn {
			time.Sleep(5 * time.Millisecond) // nothing to do: just watch for touch
		}
	}
}

// Step does one round: posted functions, touch, layout, painting. It returns
// false if nothing on the screen had to change. Run calls it; use it directly
// where something else owns the main loop.
func (a *App) Step() (drawn bool, err error) {
	a.runPosted()
	a.readPointer()

	if a.needsLayout {
		a.needsLayout = false
		LayoutChild(a.root, Tight(a.w, a.h))
		locate(a.root, paint.Point{})
	}
	if a.damage.n == 0 {
		return false, nil
	}

	// The hidden framebuffer missed the last frame's changes, so it needs
	// those as well as the new ones.
	a.stale.addAll(&a.damage)
	a.canvas = paint.NewCanvas(a.display.Back(), a.w, a.h)
	for _, r := range a.stale.rects() {
		a.paint(a.root, r)
		a.Stats.Pixels += r.Area()
	}
	a.Stats.Frames++
	err = a.display.Show(a.stale.rects())
	a.stale, a.damage = a.damage, region{}
	return true, err
}

func (a *App) paint(w Widget, clip paint.Rect) {
	n := w.Base()
	clip = clip.Intersect(n.abs)
	if clip.Empty() {
		return
	}
	if n.painter != nil {
		a.canvas.Clip = clip
		a.canvas.Origin = paint.Point{X: n.abs.X0, Y: n.abs.Y0}
		n.painter.Paint(&a.canvas)
	}
	for i := range w.ChildCount() {
		a.paint(w.ChildAt(i), clip)
	}
}

func (a *App) runPosted() {
	a.mu.Lock()
	run := a.posted
	a.posted, a.spare = a.spare[:0], nil
	a.mu.Unlock()
	for i, f := range run {
		run[i] = nil
		f()
	}
	a.spare = run
}

func (a *App) readPointer() {
	if a.pointer == nil {
		return
	}
	x, y, down, err := a.pointer.Read()
	if err != nil {
		a.Stats.PointerErrors++
		return
	}
	kind := PointerMove
	switch {
	case down && !a.down:
		kind = PointerDown
		a.target = hit(a.root, paint.Point{X: x, Y: y})
	case !down && a.down:
		kind = PointerUp
	case !down:
		return
	}
	a.down = down
	if a.target == nil {
		return
	}
	abs := a.target.Base().abs
	a.target.(PointerHandler).Pointer(PointerEvent{kind, x - abs.X0, y - abs.Y0})
	if kind == PointerUp {
		a.target = nil
	}
}
