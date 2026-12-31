package usb

import "time"

// Features and status bits of a hub's port.
const (
	portEnable      = 1
	portReset       = 4
	portPower       = 8
	portConnected   = 16 // the "has changed" ones, to clear
	portResetDone   = 20
	statusConnected = 1 << 0
	statusEnabled   = 1 << 1
	statusLow       = 1 << 9
	changedConnect  = 1 << 16
	changedReset    = 1 << 20
)

type hub struct {
	ports []port
	next  time.Time // when to look at them again
}

// startHub turns a hub's ports on.
func (d *device) startHub() error {
	b := make([]byte, 9)
	n, err := d.controlIn(0x20, 6, 0x29<<8, 0, b)
	if err != nil {
		return err
	}
	if n < 7 || b[2] > 16 {
		return errDescriptor
	}
	h := &hub{ports: make([]port, b[2])}
	for i := range h.ports {
		if err := d.request(0x23, 3, portPower, uint16(i+1)); err != nil {
			return err
		}
	}
	// The hub says how long its power takes, in steps of 2 ms. Devices may
	// take 100 ms more to show up.
	h.next = time.Now().Add(time.Duration(b[5])*2*time.Millisecond + 100*time.Millisecond)
	d.hub = h
	return nil
}

func (d *device) stepHub(now time.Time) {
	if !now.Before(d.hub.next) {
		d.hub.next = now.Add(200 * time.Millisecond)
		for i := range d.hub.ports {
			s, err := d.portStatus(i + 1)
			d.result(err)
			if err != nil {
				break
			}
			connected := s&statusConnected != 0
			if s&changedConnect != 0 {
				d.request(0x23, 1, portConnected, uint16(i+1))
				if p := &d.hub.ports[i]; p.dev != nil { // another one, or it was out for a moment
					p.look(d.h, false, now, nil)
				}
			}
			p := &d.hub.ports[i]
			had, tries := p.dev != nil, p.tries
			p.look(d.h, connected, now, func() (Speed, error) { return d.resetPort(i + 1) })
			if connected && p.dev == nil && (had || p.tries != tries || p.tries == maxTries) {
				// Or it goes on answering in place of the next one to start,
				// or of one that gets its address.
				d.request(0x23, 1, portEnable, uint16(i+1))
			}
		}
		if d.broken {
			return
		}
	}
	for i := range d.hub.ports {
		if c := d.hub.ports[i].dev; c != nil && !c.broken {
			c.step(now)
		}
	}
}

func (d *device) portStatus(port int) (uint32, error) {
	b := make([]byte, 4)
	n, err := d.controlIn(0x23, 0, 0, uint16(port), b)
	if err == nil && n < 4 {
		err = errShort
	}
	return uint32(le16(b)) | uint32(le16(b[2:]))<<16, err
}

func (d *device) resetPort(port int) (Speed, error) {
	time.Sleep(100 * time.Millisecond) // until the plug sits firmly
	if err := d.request(0x23, 3, portReset, uint16(port)); err != nil {
		return 0, err
	}
	var s uint32
	for start := time.Now(); s&changedReset == 0; {
		if time.Since(start) > 500*time.Millisecond {
			return 0, ErrTimeout
		}
		time.Sleep(10 * time.Millisecond)
		var err error
		if s, err = d.portStatus(port); err != nil {
			return 0, err
		}
	}
	if err := d.request(0x23, 1, portResetDone, uint16(port)); err != nil {
		return 0, err
	}
	if s&statusConnected == 0 {
		return 0, ErrNoDevice // pulled out meanwhile
	}
	if s&statusEnabled == 0 {
		return 0, ErrBus
	}
	time.Sleep(20 * time.Millisecond) // the device's time to recover
	if s&statusLow != 0 {
		return Low, nil
	}
	return Full, nil
}
