//go:build rk3506

// Package usbinput makes keyboards, mice and game controllers on the Luckfox
// Lyra Zero W's USB port work with TinyWidget, while Wi-Fi, a camera or
// others use the port too:
//
//	port, err := usb.Open() // tinygo_rk3506/usb
//	go usbinput.Run(port, in, nil)
package usbinput

import (
	"time"

	"github.com/tinywidget/tinywidget/input"
	inputusb "github.com/tinywidget/tinywidget/input/usb"

	"tinygo_rk3506/usb"
)

// Run listens to all input devices, also those that are connected later. It
// calls other, unless that is nil, on a goroutine for each device that is
// something else and works. Run only returns if the port fails.
func Run(h *usb.Host, in *input.Devices, other func(d *usb.Device)) error {
	return h.Watch(func(d *usb.Device) {
		if d.Err != nil {
			println("usb: port", d.Port+":", d.Err.Error())
			return
		}
		if d.Class == 9 { // a hub
			return
		}
		go func() {
			if Serve(in, d) == inputusb.ErrOther && other != nil {
				other(d)
			}
		}()
	})
}

// Serve listens to one device until it is disconnected. It returns
// inputusb.ErrOther if it is none of those that TinyWidget knows.
func Serve(in *input.Devices, d *usb.Device) error {
	for {
		err := inputusb.Serve(in, device{d}, inputusb.Descriptor{Vendor: d.Vendor, Product: d.Product,
			Name: d.Name, Config: d.Config, Speed: inputusb.Speed(d.Speed)})
		if err == nil || err == inputusb.ErrOther || d.Gone() {
			return err
		}
		println("usb:", d.Name+":", err.Error())
		time.Sleep(2 * time.Second)
	}
}

// device gives a usb.Device the names and errors of the other package.
type device struct{ *usb.Device }

func convert(err error) error {
	switch err {
	case usb.ErrNothing:
		return inputusb.ErrNAK
	case usb.ErrStall:
		return inputusb.ErrStall
	case usb.ErrBus:
		return inputusb.ErrBus
	case usb.ErrTimeout:
		return inputusb.ErrTimeout
	case usb.ErrGone:
		return inputusb.ErrNoDevice
	}
	return err
}

func (d device) ControlIn(requestType, request uint8, value, index uint16, data []byte) (int, error) {
	n, err := d.Device.ControlIn(requestType, request, value, index, data)
	return n, convert(err)
}

func (d device) ControlOut(requestType, request uint8, value, index uint16, data []byte) error {
	return convert(d.Device.ControlOut(requestType, request, value, index, data))
}

func (d device) Interrupt(endpoint uint8, maxPacket int, data []byte) (int, error) {
	n, err := d.Device.Interrupt(usb.Endpoint{Address: endpoint, Type: usb.Interrupt, MaxPacket: maxPacket}, data)
	return n, convert(err)
}

func (d device) Resume(endpoint uint8) error {
	return convert(d.Device.Resume(usb.Endpoint{Address: endpoint}))
}
