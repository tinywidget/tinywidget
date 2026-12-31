//go:build js

package web

import (
	"syscall/js"

	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/hid"
)

// pads are the game controllers. A browser tells about one only after a button
// was pressed on it while the page is open.
type pads struct {
	in    *input.Devices
	there map[int]*input.Device
}

func (p *pads) add(e js.Value) {
	g := e.Get("gamepad")
	if g.Get("mapping").String() == "standard" { // or else the buttons could be anything
		p.there[g.Get("index").Int()] = p.in.Connect(input.Info{Name: g.Get("id").String(), Kind: hid.IsGamepad}, nil)
	}
}

func (p *pads) remove(e js.Value) {
	i := e.Get("gamepad").Get("index").Int()
	if d := p.there[i]; d != nil {
		d.Close()
		delete(p.there, i)
	}
}

// read passes on what they do now. The browser has no events for that.
func (p *pads) read() {
	if len(p.there) == 0 {
		return
	}
	list := js.Global().Get("navigator").Call("getGamepads")
	for i, d := range p.there {
		from := list.Index(i)
		if !from.Truthy() {
			continue
		}
		var g input.Gamepad
		buttons, axes := from.Get("buttons"), from.Get("axes")
		for n := range min(buttons.Length(), 17) { // in the order of input.Buttons
			b := buttons.Index(n)
			if b.Get("pressed").Bool() {
				g.Buttons |= 1 << n
			}
			switch input.Buttons(1) << n {
			case input.LT:
				g.LTrigger = uint8(b.Get("value").Float() * 255)
			case input.RT:
				g.RTrigger = uint8(b.Get("value").Float() * 255)
			}
		}
		if axes.Length() >= 4 {
			for n, to := range []*int16{&g.LX, &g.LY, &g.RX, &g.RY} {
				*to = int16(min(max(axes.Index(n).Float(), -1), 1) * 32767)
			}
		}
		d.Pad(g)
	}
}
