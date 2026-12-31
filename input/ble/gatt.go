package ble

import (
	"errors"
	"time"

	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/hid"
)

// Numbers of services, characteristics and descriptors.
const (
	uuidDeviceName = 0x2A00
	uuidDeviceInfo = 0x180A
	uuidPnP        = 0x2A50
	uuidHID        = 0x1812
	uuidReportMap  = 0x2A4B
	uuidReport     = 0x2A4D
	uuidPrimary    = 0x2800
	uuidChar       = 0x2803
	uuidNotify     = 0x2902
	uuidReference  = 0x2908
)

// reportHandle is a report of the device, by the number of its value.
type reportHandle struct {
	handle uint16
	id     uint8
	d      *bleDevice
}

// bleDevice is one of the device's HID services. Nearly all have just one.
type bleDevice struct {
	out      *input.Device
	lights   uint8
	lightsAt uint16 // where to write them, or 0
}

type attError uint8

func (attError) Error() string { return "ble: the device refused a request" }

const errNotFound = attError(0x0A)

var errAnswer = errors.New("ble: strange answer")

// attribute handles a message of the attribute protocol.
func (c *conn) attribute(p []byte) {
	switch {
	case p[0] == 0x1B && len(p) >= 3: // a report
		at := le16(p[1:])
		for i := range c.reports {
			if r := &c.reports[i]; r.handle == at {
				if len(p) > 3 {
					r.d.out.ReportID(r.id, p[3:])
				}
				return
			}
		}
	case p[0] == 0x1D: // the same, but it wants an answer
		c.later(cidATT, 0x1E)
	case p[0] == 0x02: // how long messages can be
		c.later(cidATT, 0x03, 247, 0)
	case p[0]&1 != 0: // an answer
		c.reply = append(c.reply[:0], p...)
		c.replied = true
	case p[0]&0x40 == 0 && len(p) >= 3: // a question; there is nothing to find here
		c.later(cidATT, 0x01, p[0], p[1], p[2], 0x06)
	}
}

// ask sends a request and returns the answer, without its first byte.
func (c *conn) ask(want uint8, p ...byte) ([]byte, error) {
	c.replied = false
	if err := c.write(cidATT, p...); err != nil {
		return nil, err
	}
	if !c.h.wait(10*time.Second, func() bool { return c.replied || c.gone }) {
		return nil, ErrTimeout
	}
	switch {
	case !c.replied:
		return nil, ErrGone
	case c.reply[0] == 0x01 && len(c.reply) >= 5:
		return nil, attError(c.reply[4])
	case c.reply[0] != want:
		return nil, errAnswer
	}
	// A copy, because the next answer takes its place.
	return append([]byte(nil), c.reply[1:]...), nil
}

// read returns a value of any length.
func (c *conn) read(at uint16, most int) ([]byte, error) {
	lo, hi := put16(at)
	b, err := c.ask(0x0B, 0x0A, lo, hi)
	if err != nil {
		return nil, err
	}
	for piece := len(b); piece >= 22 && len(b) < most; {
		l, u := put16(uint16(len(b)))
		more, err := c.ask(0x0D, 0x0C, lo, hi, l, u)
		if _, refused := err.(attError); refused {
			break // it was all
		}
		if err != nil {
			return nil, err
		}
		b = append(b, more...)
		if len(more) < piece {
			break
		}
	}
	return b[:min(len(b), most)], nil
}

type service struct{ uuid, start, end uint16 }

func (c *conn) services() (list []service, err error) {
	for at := uint16(1); ; {
		lo, hi := put16(at)
		b, err := c.ask(0x11, 0x10, lo, hi, 0xFF, 0xFF, uuidPrimary&0xFF, uuidPrimary>>8)
		if err == errNotFound {
			return list, nil
		}
		if err != nil {
			return nil, err
		}
		if len(b) < 1 || b[0] < 6 || len(b) < 1+int(b[0]) {
			return nil, errAnswer
		}
		size := int(b[0])
		end := at
		for b = b[1:]; len(b) >= size; b = b[size:] {
			s := service{start: le16(b), end: le16(b[2:])}
			if size == 6 { // the others belong to their makers
				s.uuid = le16(b[4:])
			}
			if s.start < at || s.end < s.start {
				return nil, errAnswer
			}
			list = append(list, s)
			end = s.end
		}
		if end == 0xFFFF {
			return list, nil
		}
		at = end + 1
	}
}

type characteristic struct {
	uuid, value, end uint16
	properties       uint8
}

func (c *conn) characteristics(s service) (list []characteristic, err error) {
	for at := s.start; ; {
		lo, hi := put16(at)
		b, err := c.ask(0x09, 0x08, lo, hi, byte(s.end), byte(s.end>>8), uuidChar&0xFF, uuidChar>>8)
		if err == errNotFound {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(b) < 1 || b[0] < 7 || len(b) < 1+int(b[0]) {
			return nil, errAnswer
		}
		size := int(b[0])
		last := at
		for b = b[1:]; len(b) >= size; b = b[size:] {
			decl := le16(b)
			ch := characteristic{properties: b[2], value: le16(b[3:]), end: s.end}
			if size == 7 {
				ch.uuid = le16(b[5:])
			}
			if decl < at || ch.value <= decl || len(list) == 64 {
				return nil, errAnswer
			}
			if n := len(list); n > 0 {
				list[n-1].end = decl - 1
			}
			list = append(list, ch)
			last = decl
		}
		if last >= s.end {
			break
		}
		at = last + 1
	}
	return list, nil
}

// descriptors calls f for each descriptor of a characteristic.
func (c *conn) descriptors(ch characteristic) (notify, reference uint16, err error) {
	for at := ch.value + 1; at != 0 && at <= ch.end; {
		lo, hi := put16(at)
		b, err := c.ask(0x05, 0x04, lo, hi, byte(ch.end), byte(ch.end>>8))
		if err == errNotFound {
			break
		}
		if err != nil {
			return 0, 0, err
		}
		if len(b) < 1 || b[0] != 1 && b[0] != 2 {
			return 0, 0, errAnswer
		}
		size := 4
		if b[0] == 2 {
			size = 18
		}
		last := at
		for b = b[1:]; len(b) >= size; b = b[size:] {
			handle := le16(b)
			if handle < last {
				return 0, 0, errAnswer
			}
			last = handle
			if size == 4 {
				switch le16(b[2:]) {
				case uuidNotify:
					notify = handle
				case uuidReference:
					reference = handle
				}
			}
		}
		at = last + 1
	}
	return notify, reference, nil
}

// discover finds the device's reports and asks for them.
func (c *conn) discover() error {
	// The longest message, which makes this much quicker.
	if _, err := c.ask(0x03, 0x02, 247, 0); err != nil {
		if _, refused := err.(attError); !refused {
			return err
		}
	}
	services, err := c.services()
	if err != nil {
		return err
	}
	info := input.Info{Bluetooth: true}
	for _, s := range services {
		if s.uuid != 0x1800 && s.uuid != uuidDeviceInfo {
			continue
		}
		list, err := c.characteristics(s)
		if err != nil {
			return err
		}
		for _, ch := range list {
			switch {
			case ch.uuid == uuidDeviceName && s.uuid == 0x1800:
				if b, err := c.read(ch.value, 64); err == nil && len(b) > 0 {
					c.name = clean(b)
				} else if c.gone {
					return ErrGone
				}
			case ch.uuid == uuidPnP:
				if b, err := c.read(ch.value, 7); err == nil && len(b) == 7 {
					info.Vendor, info.Product = le16(b[1:]), le16(b[3:])
				} else if c.gone {
					return ErrGone
				}
			}
		}
	}
	info.Name = c.name
	for _, s := range services {
		if s.uuid == uuidHID {
			if err := c.listen(s, info); err != nil {
				return err
			}
		}
	}
	if len(c.devices) == 0 {
		return ErrProfile
	}
	return nil
}

// listen starts a HID service.
func (c *conn) listen(s service, info input.Info) error {
	list, err := c.characteristics(s)
	if err != nil {
		return err
	}
	var m *hid.Map
	for _, ch := range list {
		if ch.uuid == uuidReportMap {
			b, err := c.read(ch.value, 2048)
			if err != nil {
				return err
			}
			if m, err = hid.Parse(b); err != nil {
				return err
			}
		}
	}
	if m == nil || m.Kind == 0 {
		return nil
	}
	d := &bleDevice{}
	var reports []reportHandle
	var notify []uint16
	for _, ch := range list {
		if ch.uuid != uuidReport {
			continue
		}
		at, reference, err := c.descriptors(ch)
		if err != nil {
			return err
		}
		id, kind := uint8(0), uint8(1)
		if reference != 0 {
			b, err := c.read(reference, 2)
			if err != nil {
				return err
			}
			if len(b) == 2 {
				id, kind = b[0], b[1]
			}
		}
		switch {
		case kind == 1 && at != 0:
			reports = append(reports, reportHandle{ch.value, id, d})
			notify = append(notify, at)
		case kind == 2 && m.LED && id == m.LEDs:
			d.lightsAt = ch.value
		}
	}
	if len(reports) == 0 {
		return nil
	}
	d.out = c.h.in.Connect(info, m)
	c.devices = append(c.devices, d)
	c.reports = append(c.reports, reports...)
	for _, at := range notify {
		lo, hi := put16(at)
		if _, err := c.ask(0x13, 0x12, lo, hi, 1, 0); err != nil {
			return err
		}
	}
	return nil
}

// lights tells a keyboard which of its lights should be on.
func (c *conn) lights() {
	for _, d := range c.devices {
		if want := d.out.Lights(); want != d.lights && d.lightsAt != 0 && c.h.aclFree > 0 {
			d.lights = want
			lo, hi := put16(d.lightsAt)
			c.write(cidATT, 0x52, lo, hi, want)
		}
	}
}
