//go:build js

package web

import (
	"strings"
	"syscall/js"
	"unicode"
	"unsafe"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/paint"
)

// Run shows root on the page. It returns only if the app fails.
//
// The page can have an object "tinywidget" with settings, all of them optional:
//
//	canvas   the canvas to draw on; without one, Run adds it to the page
//	width    in pixels, 480 if missing
//	height   800 if missing
//	compact  true for tw.Compact, the sizes for a screen with fewer pixels per inch
//	dark     true for the dark theme
//
// Run adds a function setDark(on) to it.
func Run(root tw.Widget) error {
	global := js.Global()
	config := global.Get("tinywidget")
	if !config.Truthy() {
		config = global.Get("Object").New()
		global.Set("tinywidget", config)
	}
	s := open(config)
	app := tw.NewApp(s, s, root)
	if config.Get("dark").Truthy() {
		app.SetTheme(&tw.Dark)
	}
	config.Set("setDark", js.FuncOf(func(_ js.Value, args []js.Value) any {
		theme := &tw.Light
		if args[0].Truthy() {
			theme = &tw.Dark
		}
		app.Post(func() { app.SetTheme(theme) })
		return nil
	}))
	s.listen(app)
	pads := &pads{in: input.New(), there: map[int]*input.Device{}}
	app.AddInput(pads.in)
	on(global, "gamepadconnected", pads.add)
	on(global, "gamepaddisconnected", pads.remove)

	// The browser calls next before it draws. The app runs here instead of in
	// that call, because a call from JavaScript must not wait for anything.
	frame := make(chan struct{}, 1)
	var next js.Func
	next = js.FuncOf(func(js.Value, []js.Value) any {
		select {
		case frame <- struct{}{}:
		default: // still busy with the last one
		}
		global.Call("requestAnimationFrame", next)
		return nil
	})
	global.Call("requestAnimationFrame", next)
	for range frame {
		pads.read()
		if _, err := app.Step(); err != nil {
			return err
		}
	}
	return nil
}

// screen is the canvas.
type screen struct {
	w, h   int
	sizes  *tw.Sizes
	pix    []uint16
	rgba   []uint32 // the same, as the canvas wants it
	bytes  []byte   // rgba's memory
	canvas js.Value
	to     js.Value // its 2D context
	image  js.Value // an ImageData
	data   js.Value // its bytes
	touch  taps
}

func open(config js.Value) *screen {
	s := &screen{w: 480, h: 800, sizes: &tw.Regular}
	if v := config.Get("width"); v.Truthy() {
		s.w = v.Int()
	}
	if v := config.Get("height"); v.Truthy() {
		s.h = v.Int()
	}
	if config.Get("compact").Truthy() {
		s.sizes = &tw.Compact
	}
	s.pix, s.rgba = make([]uint16, s.w*s.h), make([]uint32, s.w*s.h)
	s.bytes = unsafe.Slice((*byte)(unsafe.Pointer(&s.rgba[0])), 4*len(s.rgba))

	s.canvas = config.Get("canvas")
	if !s.canvas.Truthy() {
		doc := js.Global().Get("document")
		s.canvas = doc.Call("createElement", "canvas")
		doc.Get("body").Call("append", s.canvas)
	}
	s.canvas.Set("width", s.w)
	s.canvas.Set("height", s.h)
	s.canvas.Get("style").Set("touchAction", "none") // or the browser scrolls the page
	s.to = s.canvas.Call("getContext", "2d")
	s.image = s.to.Call("createImageData", s.w, s.h)
	clamped := s.image.Get("data") // CopyBytesToJS wants a Uint8Array of the same memory
	s.data = js.Global().Get("Uint8Array").New(clamped.Get("buffer"))
	return s
}

func (s *screen) Size() (w, h int) { return s.w, s.h }
func (s *screen) Sizes() *tw.Sizes { return s.sizes }
func (s *screen) Back() []uint16   { return s.pix }

func (s *screen) Show(changed []paint.Rect) error {
	for _, r := range changed {
		for y := r.Y0; y < r.Y1; y++ {
			from, to := s.pix[y*s.w+r.X0:y*s.w+r.X1], s.rgba[y*s.w+r.X0:y*s.w+r.X1]
			for i, p := range from {
				r, g, b := uint32(p>>11), uint32(p>>5&63), uint32(p&31)
				to[i] = 0xFF000000 | (b<<3|b>>2)<<16 | (g<<2|g>>4)<<8 | r<<3 | r>>2
			}
		}
		start, end := 4*r.Y0*s.w, 4*r.Y1*s.w
		js.CopyBytesToJS(s.data.Call("subarray", start, end), s.bytes[start:end])
		s.to.Call("putImageData", s.image, 0, 0, r.X0, r.Y0, r.W(), r.H())
	}
	return nil
}

func (s *screen) Read() (x, y int, down bool, err error) {
	t := s.touch.next()
	return t.x, t.y, t.down, nil
}

var keys = map[string]tw.Key{
	"Backspace": tw.KeyBackspace, "Enter": tw.KeyEnter, "Escape": tw.KeyEscape,
	"ArrowLeft": tw.KeyLeft, "ArrowRight": tw.KeyRight,
	"ArrowUp": tw.KeyUp, "ArrowDown": tw.KeyDown, "Tab": tw.KeyTab,
}

// on calls f for an event of the page.
func on(at js.Value, event string, f func(e js.Value)) {
	at.Call("addEventListener", event, js.FuncOf(func(_ js.Value, args []js.Value) any {
		f(args[0])
		return nil
	}))
}

// listen takes the events of the mouse, the finger and the PC's keyboard.
func (s *screen) listen(app *tw.App) {
	where := func(e js.Value) (x, y int) {
		at := s.canvas.Call("getBoundingClientRect") // it may be larger or smaller than its pixels
		place := func(v, from, size string, pixels int) int {
			return int((e.Get(v).Float() - at.Get(from).Float()) * float64(pixels) / at.Get(size).Float())
		}
		return place("clientX", "left", "width", s.w), place("clientY", "top", "height", s.h)
	}
	pointer := func(down func(e js.Value) bool) func(e js.Value) {
		return func(e js.Value) {
			if !e.Get("isPrimary").Bool() {
				return // a second finger
			}
			x, y := where(e)
			s.touch.add(touch{x, y, down(e)})
		}
	}
	on(s.canvas, "wheel", func(e js.Value) {
		if e.Get("ctrlKey").Bool() {
			return // the browser's zoom
		}
		dy := e.Get("deltaY").Float()
		switch e.Get("deltaMode").Int() {
		case 1: // lines
			dy *= 20
		case 2: // pages
			dy *= float64(s.h)
		}
		x, y := where(e)
		app.Post(func() { app.ScrollAt(x, y, int(dy)) })
		e.Call("preventDefault") // the page stays where it is
	})
	held := func(e js.Value) bool { return e.Get("buttons").Int()&1 != 0 }
	press := pointer(held)
	on(s.canvas, "pointerdown", func(e js.Value) {
		s.canvas.Call("setPointerCapture", e.Get("pointerId")) // also what happens next to the canvas
		press(e)
	})
	on(s.canvas, "pointermove", press)
	on(s.canvas, "pointerup", press)
	on(s.canvas, "pointercancel", pointer(func(js.Value) bool { return false }))

	window := js.Global()
	mac := strings.HasPrefix(window.Get("navigator").Get("platform").String(), "Mac")
	on(window, "keydown", func(e js.Value) {
		key := e.Get("key").String()
		third := e.Call("getModifierState", "AltGraph").Bool()
		if !third && (e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool() || e.Get("altKey").Bool() && !mac) {
			return // the browser's own shortcuts
		}
		held := e.Get("repeat").Bool()
		if k, ok := keys[key]; ok {
			if k == tw.KeyTab && e.Get("shiftKey").Bool() {
				k = tw.KeyShiftTab
			}
			if !held || k != tw.KeyEnter && k != tw.KeyEscape {
				app.Post(func() { app.Press(k) })
			}
		} else if r := []rune(key); len(r) == 1 {
			app.Post(func() {
				if !held || app.Typing() { // a held space presses a button only once
					app.Type(key)
				}
			})
		} else {
			return
		}
		e.Call("preventDefault") // such as scrolling with the space bar
	})
	on(window, "paste", func(e js.Value) {
		text := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, e.Get("clipboardData").Call("getData", "text").String())
		app.Post(func() { app.Type(text) })
	})
}
