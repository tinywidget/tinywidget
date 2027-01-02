package usb

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/tinywidget/tinywidget/input"
)

// shared is a Device that another driver has found.
type shared struct {
	*turns
	d    *device
	gone bool
}

func (s *shared) Gone() bool {
	s.pass()
	return s.gone
}
func (s *shared) ControlIn(requestType, request uint8, value, index uint16, data []byte) (int, error) {
	return s.d.controlIn(requestType, request, value, index, data)
}
func (s *shared) ControlOut(requestType, request uint8, value, index uint16, data []byte) error {
	return s.d.controlOut(requestType, request, value, index, data)
}
func (s *shared) Interrupt(address uint8, maxPacket int, data []byte) (int, error) {
	return s.d.interrupt(s.endpoint(address), data)
}
func (s *shared) Resume(address uint8) error {
	s.endpoint(address).pid = Data0
	return s.d.request(0x02, 1, 0, uint16(address))
}

func (s *shared) endpoint(address uint8) *endpoint {
	for _, i := range s.d.interfaces {
		for j := range i.endpoints {
			if i.endpoints[j].address == address {
				return &i.endpoints[j]
			}
		}
	}
	return nil
}

func TestServe(t *testing.T) {
	kb := newKeyboard()
	xbox := &fake{speed: Full, vendor: 0x045E, product: 0x028E, name: "Pad", config: "0904000002ff5d01000705810320000407050103200008"}
	camera := &fake{speed: Full, name: "Camera", config: "09040000010e0100000705830310000a"}
	for _, f := range []*fake{kb, xbox, camera} {
		t.Run(f.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f.restart()
				b := &bus{t: t, root: f}
				h := New(b)
				d := &device{h: h, speed: f.speed, ep0: 8}
				if err := d.identify(); err != nil {
					t.Fatal(err)
				}
				config := make([]byte, 9+len(f.config)/2)
				if _, err := d.controlIn(0x80, 6, 2<<8, 0, config); err != nil {
					t.Fatal(err)
				}
				s, in := &shared{turns: &b.turns, d: d}, input.New()
				result := make(chan error, 1)
				sleep := func(d time.Duration) { b.pass(); time.Sleep(d); synctest.Wait() }
				go func() {
					result <- Serve(in, s, Descriptor{Vendor: f.vendor, Product: f.product, Name: d.name, Config: config, Speed: f.speed})
				}()
				sleep(time.Second)
				if f == camera {
					if err := <-result; err != ErrOther {
						t.Error(err)
					}
					want(t, in, "")
					return
				}
				want(t, in, f.name+";")
				if f == xbox {
					f.in = [][]byte{{0, 20, 0, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}}
					sleep(100 * time.Millisecond)
					pad(t, in, input.Gamepad{Buttons: input.A})
				}
				s.gone = true
				b.pass()
				if err := <-result; err != nil {
					t.Error(err)
				}
				want(t, in, "")

				// Many errors in a row end it too, and it can start again.
				s.gone = false
				go func() {
					result <- Serve(in, s, Descriptor{Vendor: f.vendor, Product: f.product, Name: d.name, Config: config, Speed: f.speed})
				}()
				sleep(time.Second)
				f.bad = 1000
				b.pass()
				if err := <-result; err != ErrBus {
					t.Error(err)
				}
				want(t, in, "")
			})
		})
	}
}
