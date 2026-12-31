package ble

import (
	"time"
)

// Messages of the Security Manager.
const (
	smpRequest  = 0x01
	smpResponse = 0x02
	smpConfirm  = 0x03
	smpRandom   = 0x04
	smpFailed   = 0x05
	smpLTK      = 0x06
	smpID       = 0x07
	smpIRK      = 0x08
	smpAddress  = 0x09
	smpSecurity = 0x0B
	smpKey      = 0x0C
	smpCheck    = 0x0D
)

// encrypt makes the connection safe with a key that both sides know.
func (c *conn) encrypt(ltk key, ediv [2]byte, rand [8]byte) error {
	c.encDone, c.secure = false, false
	lo, hi := put16(c.handle)
	p := append([]byte{lo, hi}, rand[:]...)
	p = append(p, ediv[:]...)
	k := flipKey(ltk[:])
	if _, err := c.h.command(cmdEncrypt, append(p, k[:]...)...); err != nil {
		return err
	}
	if !c.h.wait(10*time.Second, func() bool { return c.encDone || c.gone }) {
		return ErrTimeout
	}
	if c.gone {
		return ErrGone
	}
	if !c.secure {
		return ErrPairing
	}
	return nil
}

// next waits for a message of some kind and length about pairing.
func (c *conn) next(kind uint8, size int, d time.Duration) ([]byte, error) {
	for {
		if !c.h.wait(d, func() bool { return len(c.smp) > 0 || c.gone }) {
			return nil, ErrTimeout
		}
		if len(c.smp) == 0 {
			return nil, ErrGone
		}
		p := c.smp[0]
		c.smp = c.smp[1:]
		switch {
		case p[0] == smpFailed:
			if len(p) > 1 && (p[1] == 0x01 || p[1] == 0x04) {
				return nil, ErrPasskey
			}
			return nil, ErrPairing
		case p[0] == kind && len(p) == 1+size:
			return p[1:], nil
		case p[0] == smpSecurity || p[0] == 0x0E: // it wants what is going on; it counts key presses
		default:
			c.write(cidSMP, smpFailed, 0x08)
			return nil, ErrPairing
		}
	}
}

func (c *conn) sendKey(kind uint8, k key) error {
	f := flipKey(k[:])
	return c.write(cidSMP, append([]byte{kind}, f[:]...)...)
}

func (c *conn) nextKey(kind uint8, d time.Duration) (k key, err error) {
	p, err := c.next(kind, 16, d)
	if err == nil {
		k = flipKey(p)
	}
	return k, err
}

// pairing is what both functions below need.
type pairing struct {
	c         *conn
	req, res  [7]byte // as they were sent
	passkey   uint32
	hasDigits bool
	wait      time.Duration // for the user
}

const (
	answerTime = 10 * time.Second
	userTime   = 60 * time.Second // the standard says that it is over after 30 without a message
)

// pair agrees on keys with a device, and returns the bond.
func (c *conn) pair() (*bond, error) {
	c.smp = nil
	p := &pairing{c: c, wait: answerTime}
	// This side has a display if somebody can show the digits; it can't type.
	// It wants to be remembered (1), protected against others in between (4)
	// and Secure Connections (8), and gets the device's keys.
	p.req = [7]byte{smpRequest, 0, 0, 0x0D, 16, 0, 3}
	if c.h.OnPasskey == nil {
		p.req[1], p.req[3] = 3, 0x09 // nothing at all
	}
	if err := c.write(cidSMP, p.req[:]...); err != nil {
		return nil, err
	}
	b, err := c.next(smpResponse, 6, answerTime)
	if err != nil {
		return nil, err
	}
	p.res[0] = smpResponse
	copy(p.res[1:], b)
	size := int(min(p.res[4], 16))
	if size < 7 || p.res[5] != 0 || p.res[6]&^3 != 0 {
		c.write(cidSMP, smpFailed, 0x06)
		return nil, ErrPairing
	}

	if (p.req[3]|p.res[3])&4 != 0 && p.req[1] == 0 && (p.res[1] == 2 || p.res[1] == 4) {
		// It has keys to type the digits with.
		var r [4]byte
		if err := c.h.random(r[:]); err != nil {
			return nil, err
		}
		p.passkey = (uint32(r[0]) | uint32(r[1])<<8 | uint32(r[2])<<16 | uint32(r[3])<<24) % 1_000_000
		p.hasDigits, p.wait = true, userTime
		var digits [6]byte
		for i, v := 5, p.passkey; i >= 0; i-- {
			digits[i] = '0' + byte(v%10)
			v /= 10
		}
		c.h.OnPasskey(c.name, string(digits[:]), false)
		defer c.h.OnPasskey(c.name, "", true)
	}

	k := &bond{at: c.at}
	secure := p.res[3]&8 != 0
	var ltk key
	if secure {
		ltk, err = p.secure()
	} else {
		ltk, err = p.legacy()
	}
	if err != nil {
		return nil, err
	}
	for i := 0; i < 16-size; i++ {
		ltk[i] = 0
	}
	if err := c.encrypt(ltk, [2]byte{}, [8]byte{}); err != nil {
		return nil, err
	}
	// Now the device sends its keys.
	if secure {
		k.ltk = ltk
	} else {
		if p.res[6]&1 == 0 {
			return nil, ErrPairing // nothing to come back with
		}
		if k.ltk, err = c.nextKey(smpLTK, answerTime); err != nil {
			return nil, err
		}
		if b, err = c.next(smpID, 10, answerTime); err != nil {
			return nil, err
		}
		copy(k.ediv[:], b)
		copy(k.rand[:], b[2:])
	}
	if p.res[6]&2 != 0 {
		if k.irk, err = c.nextKey(smpIRK, answerTime); err != nil {
			return nil, err
		}
		if b, err = c.next(smpAddress, 7, answerTime); err != nil {
			return nil, err
		}
		k.hasIRK = k.irk != key{}
		k.at[0] = b[0] & 1
		reversed(k.at[1:], b[1:])
	}
	return k, nil
}

// legacy is pairing as it was before Bluetooth 4.2.
func (p *pairing) legacy() (stk key, err error) {
	c := p.c
	tk := passkeyBytes(p.passkey)
	var mine key
	if err = c.h.random(mine[:]); err != nil {
		return stk, err
	}
	// The messages go in with their last byte first.
	var preq, pres [7]byte
	reversed(preq[:], p.req[:])
	reversed(pres[:], p.res[:])
	confirm := func(r key) key { return c1(tk, r, preq, pres, c.h.own, c.at) }
	if err = c.sendKey(smpConfirm, confirm(mine)); err != nil {
		return stk, err
	}
	want, err := c.nextKey(smpConfirm, p.wait)
	if err != nil {
		return stk, err
	}
	if err = c.sendKey(smpRandom, mine); err != nil {
		return stk, err
	}
	theirs, err := c.nextKey(smpRandom, answerTime)
	if err != nil {
		return stk, err
	}
	if confirm(theirs) != want {
		c.write(cidSMP, smpFailed, 0x04)
		return stk, ErrPasskey
	}
	return s1(tk, theirs, mine), nil
}

// secure is LE Secure Connections, where listening to all of it doesn't give
// the key away.
func (p *pairing) secure() (ltk key, err error) {
	c := p.c
	// Making the keys takes a moment on a small chip. Others go on meanwhile.
	pause := func() { c.h.pump(0); time.Sleep(0) }
	var private [32]byte
	var public [64]byte
	for ok := false; !ok; {
		if err = c.h.random(private[:]); err != nil {
			return ltk, err
		}
		public, ok = publicKey(private, pause)
	}
	msg := make([]byte, 65)
	msg[0] = smpKey
	reversed(msg[1:33], public[:32])
	reversed(msg[33:], public[32:])
	if err = c.write(cidSMP, msg...); err != nil {
		return ltk, err
	}
	b, err := c.next(smpKey, 64, answerTime)
	if err != nil {
		return ltk, err
	}
	var theirs [64]byte
	reversed(theirs[:32], b[:32])
	reversed(theirs[32:], b[32:])
	ax, bx := [32]byte(public[:32]), [32]byte(theirs[:32])
	shared, ok := sharedKey(private, theirs, pause)
	if !ok || ax == bx { // its own key, sent back by somebody in between
		c.write(cidSMP, smpFailed, 0x0B)
		return ltk, ErrPairing
	}

	var na, nb, r key
	if !p.hasDigits {
		want, err := c.nextKey(smpConfirm, answerTime)
		if err != nil {
			return ltk, err
		}
		if err = c.h.random(na[:]); err != nil {
			return ltk, err
		}
		if err = c.sendKey(smpRandom, na); err != nil {
			return ltk, err
		}
		if nb, err = c.nextKey(smpRandom, answerTime); err != nil {
			return ltk, err
		}
		if f4(bx, ax, nb, 0) != want {
			c.write(cidSMP, smpFailed, 0x04)
			return ltk, ErrPairing
		}
	} else {
		r = passkeyBytes(p.passkey)
		wait := p.wait
		// One bit of the digits after the other, so that somebody who guesses
		// learns only one.
		for i := range 20 {
			bit := 0x80 | byte(p.passkey>>i&1)
			if err = c.h.random(na[:]); err != nil {
				return ltk, err
			}
			if err = c.sendKey(smpConfirm, f4(ax, bx, na, bit)); err != nil {
				return ltk, err
			}
			want, err := c.nextKey(smpConfirm, wait)
			if err != nil {
				return ltk, err
			}
			if err = c.sendKey(smpRandom, na); err != nil {
				return ltk, err
			}
			if nb, err = c.nextKey(smpRandom, answerTime); err != nil {
				return ltk, err
			}
			if f4(bx, ax, nb, bit) != want {
				c.write(cidSMP, smpFailed, 0x04)
				return ltk, ErrPasskey
			}
			wait = answerTime
		}
	}
	mac, ltk := f5(shared, na, nb, c.h.own, c.at)
	ioA, ioB := [3]byte{p.req[3], p.req[2], p.req[1]}, [3]byte{p.res[3], p.res[2], p.res[1]}
	if err = c.sendKey(smpCheck, f6(mac, na, nb, r, ioA, c.h.own, c.at)); err != nil {
		return ltk, err
	}
	got, err := c.nextKey(smpCheck, answerTime)
	if err != nil {
		return ltk, err
	}
	if got != f6(mac, nb, na, r, ioB, c.at, c.h.own) {
		c.write(cidSMP, smpFailed, 0x0B)
		return ltk, ErrPairing
	}
	return ltk, nil
}
