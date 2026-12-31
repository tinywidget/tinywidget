// Package desktop shows a tinywidget app in a window on a PC, with the mouse
// as the finger. The PC's keyboard and game controllers work, too.
package desktop

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/paint"
)

// Window is the display and the pointer of an app.
type Window struct {
	Density *tw.Sizes // tw.Regular if nil; set it before NewApp
	// Devices has the game controllers. They move the focus, unless its
	// OnGamepad says otherwise.
	Devices *input.Devices

	w, h        int
	front, back []uint16
	rgba        []byte
	image       *ebiten.Image
	app         *tw.App
	typed       []rune
	pads        []pad
}

// Open prepares a window for a screen of w x h pixels.
func Open(title string, w, h int) *Window {
	ebiten.SetWindowTitle(title)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ww, wh := w, h
	if _, monitor := ebiten.Monitor().Size(); monitor > 0 && wh > monitor*9/10 {
		ww, wh = w*monitor*9/10/h, monitor*9/10
	}
	ebiten.SetWindowSize(ww, wh)
	return &Window{Devices: input.New(), w: w, h: h, front: make([]uint16, w*h), back: make([]uint16, w*h), rgba: make([]byte, w*h*4)}
}

// Run shows the app until the window is closed. Use it instead of App.Run,
// because on a PC the window library owns the main loop.
func (win *Window) Run(app *tw.App) error {
	win.app = app
	app.AddInput(win.Devices)
	return ebiten.RunGame(game{win})
}

func (win *Window) Size() (w, h int) { return win.w, win.h }

// Sizes is the set that Density asks for.
func (win *Window) Sizes() *tw.Sizes {
	if win.Density == nil {
		return &tw.Regular
	}
	return win.Density
}

func (win *Window) Back() []uint16 { return win.back }

func (win *Window) Show([]paint.Rect) error {
	win.front, win.back = win.back, win.front
	for i, p := range win.front {
		r, g, b := byte(p>>11), byte(p>>5&63), byte(p&31)
		px := win.rgba[i*4:][:4]
		px[0], px[1], px[2], px[3] = r<<3|r>>2, g<<2|g>>4, b<<3|b>>2, 255
	}
	if win.image == nil {
		win.image = ebiten.NewImage(win.w, win.h)
	}
	win.image.WritePixels(win.rgba)
	return nil
}

func (win *Window) Read() (x, y int, down bool, err error) {
	x, y = ebiten.CursorPosition()
	return x, y, ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), nil
}

// keys that aren't characters.
var keys = []struct {
	from ebiten.Key
	to   tw.Key
}{
	{ebiten.KeyBackspace, tw.KeyBackspace},
	{ebiten.KeyEnter, tw.KeyEnter},
	{ebiten.KeyNumpadEnter, tw.KeyEnter},
	{ebiten.KeyArrowLeft, tw.KeyLeft},
	{ebiten.KeyArrowRight, tw.KeyRight},
	{ebiten.KeyArrowUp, tw.KeyUp},
	{ebiten.KeyArrowDown, tw.KeyDown},
	{ebiten.KeyTab, tw.KeyTab},
	{ebiten.KeyEscape, tw.KeyEscape},
}

// readKeys passes on what is typed on the PC's keyboard.
func (win *Window) readKeys() {
	win.typed = ebiten.AppendInputChars(win.typed[:0])
	// A held space bar types more spaces, but presses a button only once.
	if len(win.typed) > 0 && (win.app.Typing() || inpututil.KeyPressDuration(ebiten.KeySpace) <= 1) {
		win.app.Type(string(win.typed))
	}
	for _, k := range keys {
		to := k.to
		if to == tw.KeyTab {
			if ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyControl) {
				continue // for changing windows
			}
			if ebiten.IsKeyPressed(ebiten.KeyShift) {
				to = tw.KeyShiftTab
			}
		}
		// Once when pressed, and again and again while held.
		repeats := to != tw.KeyEnter && to != tw.KeyEscape
		if d := inpututil.KeyPressDuration(k.from); d == 1 || repeats && d > 25 && d%3 == 0 {
			win.app.Press(to)
		}
	}
}

// game is what Ebitengine calls 60 times a second.
type game struct{ win *Window }

func (g game) Update() error {
	g.win.readKeys()
	g.win.readPads()
	if _, dy := ebiten.Wheel(); dy != 0 {
		x, y := ebiten.CursorPosition()
		g.win.app.ScrollAt(x, y, int(-dy*float64(g.win.app.Theme().TileHeight)))
	}
	_, err := g.win.app.Step()
	return err
}

func (g game) Draw(screen *ebiten.Image) {
	if g.win.image != nil {
		screen.DrawImage(g.win.image, nil)
	}
}

func (g game) Layout(int, int) (int, int) { return g.win.w, g.win.h }
