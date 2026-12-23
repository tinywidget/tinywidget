// Package desktop shows a tinywidget app in a window on a PC, with the mouse
// as the finger.
package desktop

import (
	"github.com/hajimehoshi/ebiten/v2"

	tw "tinywidget"
	"tinywidget/paint"
)

// Window is the display and the pointer of an app.
type Window struct {
	w, h        int
	front, back []uint16
	rgba        []byte
	image       *ebiten.Image
	app         *tw.App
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
	return &Window{w: w, h: h, front: make([]uint16, w*h), back: make([]uint16, w*h), rgba: make([]byte, w*h*4)}
}

// Run shows the app until the window is closed. Use it instead of App.Run,
// because on a PC the window library owns the main loop.
func (win *Window) Run(app *tw.App) error {
	win.app = app
	return ebiten.RunGame(game{win})
}

func (win *Window) Size() (w, h int) { return win.w, win.h }
func (win *Window) Back() []uint16   { return win.back }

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

// game is what Ebitengine calls 60 times a second.
type game struct{ win *Window }

func (g game) Update() error {
	_, err := g.win.app.Step()
	return err
}

func (g game) Draw(screen *ebiten.Image) {
	if g.win.image != nil {
		screen.DrawImage(g.win.image, nil)
	}
}

func (g game) Layout(int, int) (int, int) { return g.win.w, g.win.h }
