package desktop

import (
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/hid"
)

// pad is a game controller of the PC.
type pad struct {
	id   ebiten.GamepadID
	to   *input.Device
	last input.Gamepad
}

// buttons are Ebitengine's, which go by their places, too.
var buttons = []struct {
	from ebiten.StandardGamepadButton
	to   input.Buttons
}{
	{ebiten.StandardGamepadButtonRightBottom, input.A},
	{ebiten.StandardGamepadButtonRightRight, input.B},
	{ebiten.StandardGamepadButtonRightLeft, input.X},
	{ebiten.StandardGamepadButtonRightTop, input.Y},
	{ebiten.StandardGamepadButtonFrontTopLeft, input.LB},
	{ebiten.StandardGamepadButtonFrontTopRight, input.RB},
	{ebiten.StandardGamepadButtonFrontBottomLeft, input.LT},
	{ebiten.StandardGamepadButtonFrontBottomRight, input.RT},
	{ebiten.StandardGamepadButtonCenterLeft, input.Back},
	{ebiten.StandardGamepadButtonCenterRight, input.Start},
	{ebiten.StandardGamepadButtonLeftStick, input.LS},
	{ebiten.StandardGamepadButtonRightStick, input.RS},
	{ebiten.StandardGamepadButtonLeftTop, input.Up},
	{ebiten.StandardGamepadButtonLeftBottom, input.Down},
	{ebiten.StandardGamepadButtonLeftLeft, input.Left},
	{ebiten.StandardGamepadButtonLeftRight, input.Right},
	{ebiten.StandardGamepadButtonCenterCenter, input.Home},
}

// readPads passes on what the controllers do. Those whose layout Ebitengine
// doesn't know are left out, because their buttons could be anything.
func (win *Window) readPads() {
	ids := ebiten.AppendGamepadIDs(nil)
	win.pads = slices.DeleteFunc(win.pads, func(p pad) bool {
		if slices.Contains(ids, p.id) {
			return false
		}
		p.to.Close()
		return true
	})
	for _, id := range ids {
		if ebiten.IsStandardGamepadLayoutAvailable(id) && !slices.ContainsFunc(win.pads, func(p pad) bool { return p.id == id }) {
			d := win.Devices.Connect(input.Info{Name: ebiten.GamepadName(id), Kind: hid.IsGamepad}, nil)
			win.pads = append(win.pads, pad{id: id, to: d})
		}
	}
	for i := range win.pads {
		p := &win.pads[i]
		g := input.Gamepad{
			LX: axis(p.id, ebiten.StandardGamepadAxisLeftStickHorizontal), LY: axis(p.id, ebiten.StandardGamepadAxisLeftStickVertical),
			RX: axis(p.id, ebiten.StandardGamepadAxisRightStickHorizontal), RY: axis(p.id, ebiten.StandardGamepadAxisRightStickVertical),
			LTrigger: uint8(ebiten.StandardGamepadButtonValue(p.id, ebiten.StandardGamepadButtonFrontBottomLeft) * 255),
			RTrigger: uint8(ebiten.StandardGamepadButtonValue(p.id, ebiten.StandardGamepadButtonFrontBottomRight) * 255),
		}
		for _, b := range buttons {
			if ebiten.IsStandardGamepadButtonPressed(p.id, b.from) {
				g.Buttons |= b.to
			}
		}
		if g != p.last {
			p.last = g
			p.to.Pad(g)
		}
	}
}

func axis(id ebiten.GamepadID, a ebiten.StandardGamepadAxis) int16 {
	return int16(min(max(ebiten.StandardGamepadAxisValue(id, a), -1), 1) * 32767)
}
