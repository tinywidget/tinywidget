package usb

import (
	"errors"
	"time"

	"github.com/tinywidget/tinywidget/input"
)

// Device is one on a bus that another driver runs, which other things use too.
// The driver has given it an address.
type Device interface {
	// Gone returns whether it was disconnected.
	Gone() bool
	ControlIn(requestType, request uint8, value, index uint16, data []byte) (int, error)
	ControlOut(requestType, request uint8, value, index uint16, data []byte) error
	// Interrupt moves data to or from an interrupt endpoint. It returns ErrNAK
	// if the device has nothing to say, and ErrStall if the endpoint stopped.
	Interrupt(endpoint uint8, maxPacket int, data []byte) (int, error)
	// Resume makes an endpoint go on after ErrStall.
	Resume(endpoint uint8) error
}

// Descriptor is what the device has said about itself.
type Descriptor struct {
	Vendor, Product uint16
	Name            string
	Config          []byte // the whole configuration descriptor
	Speed           Speed
}

// ErrOther means that a device is no keyboard, mouse, touchscreen or game controller.
var ErrOther = errors.New("usb: not an input device")

// Serve passes what a device says to in, until it is disconnected. Then it
// returns nil. After another error than ErrOther it can be called again.
//
// It is for boards where a Controller can't have the USB port for itself.
func Serve(in *input.Devices, dev Device, desc Descriptor) error {
	var failed error
	h := &Host{in: in, OnError: func(_ string, err error) { failed = err }}
	d := &device{h: h, link: dev, speed: desc.Speed, vendor: desc.Vendor, product: desc.Product, name: desc.Name}
	var err error
	if d.interfaces, err = parseConfig(desc.Config, desc.Speed); err != nil {
		return err
	}
	if len(desc.Config) < 9 || !d.isInput() {
		return ErrOther
	}
	defer d.close()
	if err := d.request(0x00, 9, uint16(desc.Config[5]), 0); err != nil {
		return err
	}
	if err := d.startDrivers(); err != nil {
		return err
	}
	if len(d.uses) == 0 {
		return ErrOther
	}
	for ; !dev.Gone(); time.Sleep(time.Millisecond) {
		if d.step(time.Now()); d.broken && !dev.Gone() {
			return failed
		}
	}
	return nil
}

// isInput returns whether an interface looks like one that has a driver.
func (d *device) isInput() bool {
	for _, i := range d.interfaces {
		if i.class == 3 || i.class == 0xFF && (i.subClass == 0x5D || i.subClass == 0x47) {
			return true
		}
	}
	return false
}
