package ble

import (
	"time"
)

// Commands to the radio.
const (
	cmdDisconnect    = 0x0406
	cmdEventMask     = 0x0C01
	cmdReset         = 0x0C03
	cmdBufferSize    = 0x1005
	cmdAddress       = 0x1009
	cmdLEEventMask   = 0x2001
	cmdLEBufferSize  = 0x2002
	cmdScanParams    = 0x200B
	cmdScanEnable    = 0x200C
	cmdConnect       = 0x200D
	cmdConnectCancel = 0x200E
	cmdConnUpdate    = 0x2013
	cmdRand          = 0x2018
	cmdEncrypt       = 0x2019
)

// Channels of a connection.
const (
	cidATT    = 4
	cidSignal = 5
	cidSMP    = 6
)

// conn is a connection to a device.
type conn struct {
	h      *Host
	handle uint16
	at     address
	name   string
	gone   bool
	why    uint8 // it is gone
	sent   int   // packets that the radio hasn't said to be done with

	in      []byte // a packet that hasn't arrived completely
	reply   []byte // to the last request of the attribute protocol
	replied bool
	smp     [][]byte // messages about pairing that nobody has read
	secure  bool
	encDone bool
	encFail uint8

	reports []reportHandle
	devices []*bleDevice
}

func (h *Host) send(p []byte) {
	if err := h.t.Send(p); err != nil && h.failed == nil {
		h.failed = err
	}
}

// command sends a command and waits for the radio to take it. It returns what
// came back, without the status.
func (h *Host) command(op uint16, params ...byte) ([]byte, error) {
	lo, hi := put16(op)
	h.answered = 0
	h.send(append([]byte{1, lo, hi, byte(len(params))}, params...))
	if !h.wait(2*time.Second, func() bool { return h.answered == op }) {
		if h.failed != nil {
			return nil, h.failed
		}
		return nil, ErrTimeout
	}
	if h.status != 0 {
		return nil, ErrRadio
	}
	return h.answer, nil
}

// wait handles what comes in until done is true, or for at most d.
func (h *Host) wait(d time.Duration, done func() bool) bool {
	for start := time.Now(); !done(); {
		if time.Since(start) > d || h.failed != nil {
			return false
		}
		h.pump(5 * time.Millisecond)
	}
	return true
}

// pump handles all packets that are there. If there are none, it waits for
// one, but at most for d.
func (h *Host) pump(d time.Duration) {
	for start := time.Now(); h.failed == nil; {
		n, err := h.t.Receive(h.buf)
		if err != nil {
			h.failed = err
			return
		}
		if n > 0 {
			for n > 0 && err == nil {
				h.handle(h.buf[:n])
				n, err = h.t.Receive(h.buf)
			}
			if err != nil {
				h.failed = err
			}
			return
		}
		if time.Since(start) >= d {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func (h *Host) start() error {
	if _, err := h.command(cmdReset); err != nil {
		// The first one after switching on can get lost.
		if _, err = h.command(cmdReset); err != nil {
			return err
		}
	}
	if _, err := h.command(cmdEventMask, 0xFF, 0xFF, 0xFB, 0xFF, 0x07, 0xF8, 0xBF, 0x3D); err != nil {
		return err
	}
	if _, err := h.command(cmdLEEventMask, 0x1F, 0, 0, 0, 0, 0, 0, 0); err != nil {
		return err
	}
	b, err := h.command(cmdAddress)
	if err != nil {
		return err
	}
	if len(b) < 6 {
		return ErrRadio
	}
	reversed(h.own[1:], b[:6])
	if b, err = h.command(cmdLEBufferSize); err != nil {
		return err
	}
	if len(b) >= 3 && le16(b) > 0 {
		h.aclSize, h.aclFree = int(le16(b)), int(b[2])
	} else { // it shares them with classic Bluetooth
		if b, err = h.command(cmdBufferSize); err != nil {
			return err
		}
		if len(b) < 5 {
			return ErrRadio
		}
		h.aclSize, h.aclFree = int(le16(b)), int(le16(b[3:]))
	}
	if h.aclSize < 23 || h.aclFree == 0 {
		return ErrRadio
	}
	h.aclSize = min(h.aclSize, 251)
	return nil
}

// random fills b from the radio's generator, because not every chip that
// TinyGo runs on has one of its own.
func (h *Host) random(b []byte) error {
	for len(b) > 0 {
		r, err := h.command(cmdRand)
		if err != nil {
			return err
		}
		if len(r) < 8 {
			return ErrRadio
		}
		b = b[copy(b, r[:8]):]
	}
	return nil
}

// scan looks for known devices (1), for new ones too (2), or not at all.
func (h *Host) scan(how uint8) {
	if h.scanning == how {
		return
	}
	if h.scanning != 0 {
		h.command(cmdScanEnable, 0, 0)
	}
	h.scanning = 0
	if how == 0 {
		return
	}
	active := how - 1 // asking for more than devices say by themselves
	// For 30 ms of every 60 or 120, in steps of 0.625 ms. The rest is for the
	// connections and for Wi-Fi.
	if _, err := h.command(cmdScanParams, active, 96*(2-active), 0, 48, 0, 0, 0); err != nil {
		h.report("scanning", err)
		return
	}
	if _, err := h.command(cmdScanEnable, 1, 0); err != nil {
		h.report("scanning", err)
		return
	}
	h.scanning = how
}

// open connects to a device.
func (h *Host) open(at address) (*conn, error) {
	h.opened, h.openFail = nil, 0
	p := []byte{96, 0, 48, 0, 0, at[0], 0, 0, 0, 0, 0, 0, 0, // how to listen, and for whom
		9, 0, 12, 0, 0, 0, 0x2C, 1, 0, 0, 0, 0} // every 11 to 15 ms; gone after 3 s of silence
	reversed(p[6:12], at[1:])
	if _, err := h.command(cmdConnect, p...); err != nil {
		return nil, err
	}
	done := func() bool { return h.opened != nil || h.openFail != 0 }
	if !h.wait(4*time.Second, done) {
		h.command(cmdConnectCancel)
		if !h.wait(time.Second, done) || h.opened == nil {
			return nil, ErrTimeout
		}
	}
	if h.opened == nil {
		return nil, ErrGone
	}
	return h.opened, nil
}

func (h *Host) disconnect(c *conn) {
	if c.gone {
		return
	}
	lo, hi := put16(c.handle)
	h.command(cmdDisconnect, lo, hi, 0x13) // the user ended it
	if !h.wait(4*time.Second, func() bool { return c.gone }) {
		h.lost(c)
	}
}

// forgotten reports whether the device doesn't know the key any more: it has
// none (6), it refused (5), or what it says can't be read (0x3D).
func (c *conn) forgotten() bool {
	for _, code := range []uint8{c.encFail, c.why} {
		if code == 0x05 || code == 0x06 || code == 0x3D {
			return true
		}
	}
	return false
}

func (h *Host) byHandle(handle uint16) *conn {
	for _, c := range h.conns {
		if c.handle == handle&0xFFF {
			return c
		}
	}
	return nil
}

// lost cleans up after a connection.
func (h *Host) lost(c *conn) {
	c.gone = true
	h.aclFree += c.sent // the radio has thrown them away
	c.sent = 0
	kept := make([]*conn, 0, len(h.conns)) // somebody may be going through the old one
	for _, o := range h.conns {
		if o != c {
			kept = append(kept, o)
		}
	}
	h.conns = kept
	c.drop()
}

func (c *conn) drop() {
	for _, d := range c.devices {
		d.out.Close()
	}
	c.devices, c.reports = nil, nil
}

func (h *Host) handle(p []byte) {
	switch {
	case p[0] == 4 && len(p) >= 3 && len(p) >= 3+int(p[2]):
		h.event(p[1], p[3:3+int(p[2])])
	case p[0] == 2 && len(p) >= 5 && len(p) >= 5+int(le16(p[3:])):
		if c := h.byHandle(le16(p[1:])); c != nil {
			c.data(p[2]>>4&3, p[5:5+int(le16(p[3:]))])
		}
	}
}

func (h *Host) event(code uint8, b []byte) {
	switch {
	case code == 0x0E && len(b) >= 3: // command complete
		h.answered, h.status, h.answer = le16(b[1:]), 0, nil
		if len(b) > 3 {
			h.status = b[3]
			h.answer = append(h.answer, b[4:]...)
		}
	case code == 0x0F && len(b) >= 4: // command taken
		h.answered, h.status, h.answer = le16(b[2:]), b[0], nil
	case code == 0x05 && len(b) >= 4: // disconnected
		if c := h.byHandle(le16(b[1:])); c != nil && b[0] == 0 {
			c.why = b[3]
			h.lost(c)
		}
	case code == 0x08 && len(b) >= 4 || code == 0x30 && len(b) >= 3: // encrypted
		if c := h.byHandle(le16(b[1:])); c != nil {
			c.encDone, c.encFail = true, b[0]
			c.secure = b[0] == 0 && (code == 0x30 || b[3] != 0)
		}
	case code == 0x13 && len(b) >= 1: // packets sent
		for i := 1; i+4 <= len(b); i += 4 {
			if c := h.byHandle(le16(b[i:])); c != nil {
				n := min(int(le16(b[i+2:])), c.sent)
				c.sent -= n
				h.aclFree += n
			}
		}
	case code == 0x3E && len(b) >= 1:
		h.leEvent(b[0], b[1:])
	}
}

func (h *Host) leEvent(code uint8, b []byte) {
	switch {
	case code == 1 && len(b) >= 11: // connected
		if b[0] != 0 {
			h.openFail = b[0]
			return
		}
		c := &conn{h: h, handle: le16(b[1:]) & 0xFFF}
		c.at[0] = b[4] & 1
		reversed(c.at[1:], b[5:11])
		h.conns = append(h.conns[:len(h.conns):len(h.conns)], c)
		h.opened = c
	case code == 2 && len(b) >= 1: // devices seen
		n := int(b[0])
		b = b[1:]
		for range n {
			if len(b) < 10 || len(b) < 10+int(b[8]) {
				return
			}
			h.saw(b[0], b[1], b[2:8], b[9:9+int(b[8])])
			b = b[10+int(b[8]):]
		}
	}
}

// saw notes a device that was heard.
func (h *Host) saw(kind, addrType uint8, addr, data []byte) {
	at := address{0: addrType & 1}
	reversed(at[1:], addr)
	var s *sighting
	for i := range h.found {
		if h.found[i].at == at {
			s = &h.found[i]
		}
	}
	if s == nil {
		if len(h.found) == 16 {
			return
		}
		h.found = append(h.found, sighting{at: at})
		s = &h.found[len(h.found)-1]
	}
	s.can = s.can || kind <= 1
	for len(data) > 1 && data[0] > 0 && int(data[0]) < len(data) {
		field := data[2 : 1+data[0]]
		switch data[1] {
		case 0x02, 0x03: // services
			for ; len(field) >= 2; field = field[2:] {
				s.device = s.device || le16(field) == uuidHID
			}
		case 0x08, 0x09:
			s.name = clean(field)
		case 0x19: // what it looks like: from 961 on, keyboards and so on
			s.device = s.device || len(field) >= 2 && le16(field)>>6 == 0x3C0>>6
		}
		data = data[1+data[0]:]
	}
}

// clean makes a name of what a stranger sent.
func clean(b []byte) string {
	s := make([]rune, 0, 32)
	for _, r := range string(b) {
		if r == 0 || len(s) == 32 {
			break
		}
		if r < ' ' {
			r = '?'
		}
		s = append(s, r)
	}
	return string(s)
}

// data takes a piece of a packet from the device.
func (c *conn) data(flags uint8, b []byte) {
	if flags == 1 { // more of the same
		if len(c.in) == 0 {
			return
		}
		c.in = append(c.in, b...)
	} else {
		c.in = append(c.in[:0], b...)
	}
	if len(c.in) < 4 {
		return
	}
	size := 4 + int(le16(c.in))
	if size > 1024 {
		c.in = c.in[:0]
		return
	}
	if len(c.in) < size {
		return
	}
	p := c.in[4:size]
	cid := le16(c.in[2:])
	c.in = c.in[:0]
	if len(p) == 0 {
		return
	}
	switch cid {
	case cidATT:
		c.attribute(p)
	case cidSMP:
		if len(c.smp) < 8 {
			c.smp = append(c.smp, append([]byte(nil), p...))
		}
	case cidSignal:
		c.signal(p)
	}
}

// write sends a packet to the device, in as many pieces as the radio wants.
func (c *conn) write(cid uint16, p ...byte) error {
	b := make([]byte, 0, 4+len(p))
	lo, hi := put16(uint16(len(p)))
	b = append(append(b, lo, hi, byte(cid), byte(cid>>8)), p...)
	flags := byte(0)
	for len(b) > 0 {
		h := c.h
		if !h.wait(3*time.Second, func() bool { return h.aclFree > 0 || c.gone }) {
			return ErrTimeout
		}
		if c.gone {
			return ErrGone
		}
		n := min(len(b), h.aclSize)
		lo, hi := put16(c.handle)
		h.aclFree--
		c.sent++
		h.send(append([]byte{2, lo, hi | flags<<4, byte(n), byte(n >> 8)}, b[:n]...))
		b, flags = b[n:], 1
	}
	return nil
}

// signal answers what the device wants of the connection itself.
func (c *conn) signal(p []byte) {
	if len(p) < 4 {
		return
	}
	switch {
	case p[0] == 0x12 && len(p) >= 12: // other times to listen
		least, most := le16(p[4:]), le16(p[6:])
		ok := least >= 6 && most >= least && most <= 3200 && le16(p[8:]) < 500 && le16(p[10:]) >= 10 && le16(p[10:]) <= 3200
		result := byte(0)
		if !ok {
			result = 1
		}
		c.later(cidSignal, 0x13, p[1], 2, 0, result, 0)
		if ok {
			lo, hi := put16(c.handle)
			c.h.send(append(append([]byte{1, cmdConnUpdate & 0xFF, cmdConnUpdate >> 8, 14, lo, hi}, p[4:12]...), 0, 0, 0, 0))
		}
	case p[0] != 0x01 && p[0] != 0x13 && p[0]&1 == 0: // a request that means nothing here
		c.later(cidSignal, 0x01, p[1], 2, 0, 0, 0)
	}
}

// later is write for the middle of handling something, where one can't wait.
func (c *conn) later(cid uint16, p ...byte) {
	if c.h.aclFree > 0 {
		c.write(cid, p...)
	}
}
