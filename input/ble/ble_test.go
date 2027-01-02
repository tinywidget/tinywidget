package ble

import (
	"bytes"
	"encoding/hex"
	"math/rand"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/hid"
	"github.com/tinywidget/tinywidget/widgettest"
)

// air is a radio with devices around it. It checks what the host does with it
// as strictly as the standard allows.
type air struct {
	// turns tells the race detector that the test and the host take turns,
	// which they do by sleeping in a synctest bubble.
	turns   sync.Mutex
	t       *testing.T
	peers   []*peer
	queue   [][]byte
	due     []due
	scan    byte // 0 off, 1 passive, 2 active
	active  byte
	asked   *address
	free    int
	size    int
	shared  bool // the buffers are shared with classic Bluetooth
	broken  error
	lastAd  time.Time
	noAnswr bool
}

type due struct {
	at time.Time
	f  func()
}

type attr struct {
	handle uint16
	uuid   uint16
	value  []byte
	prop   byte // of the characteristic declared here
}

// peer is a device: a keyboard with a GATT server.
type peer struct {
	a       *air
	at      address // how it calls itself now
	id      address // who it is
	irk     key
	name    string
	visible bool // to those it doesn't know
	off     bool

	io      byte
	auth    byte
	keySize byte
	digits  uint32 // what the user types
	delay   time.Duration

	attrs            []attr
	mtu              int
	split            int // of its packets
	noMTU            bool
	lights           []byte
	report           uint16
	signals, answers [][]byte

	handle uint16 // 0 if not connected
	rx     []byte
	secure bool
	ltk    key // from pairing
	ediv   [2]byte
	rnd    [8]byte
	bonded bool

	// Pairing.
	req, res  [7]byte
	stk       key
	stage     int
	round     int
	want      key
	mine      key
	na        key
	private   [32]byte
	public    [64]byte
	theirs    [64]byte
	hostKey   [32]byte
	mac       key
	usesTyped bool
	badCheck  bool // the same for the last one
	fades     bool // it goes out of range when it should get safe
	badReply  bool // it lies about its confirm value
	mirror    bool // it sends the host's own public key back
}

var hostAddr = address{0, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60}

func (a *air) event(code byte, p ...byte) {
	a.queue = append(a.queue, append([]byte{4, code, byte(len(p))}, p...))
}

func (a *air) done(op uint16, p ...byte) {
	lo, hi := put16(op)
	a.event(0x0E, append([]byte{1, lo, hi}, p...)...)
}

func (a *air) later(d time.Duration, f func()) { a.due = append(a.due, due{time.Now().Add(d), f}) }

func (a *air) pass() {
	a.turns.Lock()
	a.turns.Unlock()
}

func (a *air) Receive(buf []byte) (int, error) {
	a.pass()
	if a.broken != nil {
		return 0, a.broken
	}
	for i := 0; i < len(a.due); i++ {
		if d := a.due[i]; !time.Now().Before(d.at) {
			a.due = append(a.due[:i], a.due[i+1:]...)
			d.f()
			break
		}
	}
	if (a.scan > 0 || a.asked != nil) && time.Since(a.lastAd) > 50*time.Millisecond {
		a.lastAd = time.Now()
		for _, p := range a.peers {
			if p.off || p.handle != 0 {
				continue
			}
			if a.asked != nil && *a.asked == p.at {
				a.asked = nil
				p.connect()
				continue
			}
			if a.scan > 0 && p.visible {
				ad := []byte{2, 1, 6, 3, 3, 0x12, 0x18}
				a.advert(0, p.at, ad)
				if a.active == 1 {
					a.advert(4, p.at, append([]byte{byte(len(p.name) + 1), 9}, p.name...))
				}
			} else if a.scan > 0 {
				a.advert(0, p.at, nil)
			}
		}
	}
	if len(a.queue) == 0 {
		return 0, nil
	}
	n := copy(buf, a.queue[0])
	if n < len(a.queue[0]) {
		a.t.Errorf("a packet of %d bytes doesn't fit", len(a.queue[0]))
	}
	a.queue = a.queue[1:]
	return n, nil
}

func (a *air) advert(kind byte, at address, data []byte) {
	p := []byte{2, 1, kind, at[0], 0, 0, 0, 0, 0, 0, byte(len(data))}
	reversed(p[4:10], at[1:])
	a.event(0x3E, append(append(p, data...), 0xC0)...)
}

func (p *peer) connect() {
	p.handle = 0x40
	for _, o := range p.a.peers {
		if o != p && o.handle >= p.handle {
			p.handle = o.handle + 1
		}
	}
	p.secure, p.rx, p.stage, p.mtu = false, nil, 0, 23
	lo, hi := put16(p.handle)
	e := []byte{1, 0, lo, hi, 0, p.at[0], 0, 0, 0, 0, 0, 0, 12, 0, 0, 0, 0x2C, 1, 0}
	reversed(e[6:12], p.at[1:])
	p.a.event(0x3E, e...)
}

func (p *peer) disconnect(why byte) {
	if p.handle == 0 {
		return
	}
	lo, hi := put16(p.handle)
	p.a.event(0x05, 0, lo, hi, why)
	p.handle = 0
}

func (a *air) by(handle uint16) *peer {
	for _, p := range a.peers {
		if p.handle == handle && handle != 0 {
			return p
		}
	}
	return nil
}

func (a *air) Send(b []byte) error {
	b = bytes.Clone(b)
	if a.noAnswr {
		return nil
	}
	if b[0] == 2 {
		n := int(le16(b[3:]))
		if len(b) != 5+n || n > a.size {
			a.t.Errorf("bad data packet: % x", b)
		}
		if a.free--; a.free < 0 {
			a.t.Error("more packets than the radio can take")
		}
		handle := le16(b[1:]) & 0xFFF
		p := a.by(handle)
		if p == nil {
			a.free++
			return nil
		}
		a.later(2*time.Millisecond, func() {
			if p.handle == handle {
				a.event(0x13, 1, b[1], b[2]&0xF, 1, 0)
			}
			a.free++
		})
		if b[2]>>4 == 1 {
			p.rx = append(p.rx, b[5:]...)
		} else {
			p.rx = b[5:]
		}
		if len(p.rx) >= 4 && len(p.rx) == 4+int(le16(p.rx)) {
			switch m := p.rx[4:]; le16(p.rx[2:]) {
			case cidATT:
				p.attribute(m)
			case cidSMP:
				p.pairing(m)
			case cidSignal:
				p.signals = append(p.signals, m)
			}
		}
		return nil
	}
	if b[0] != 1 || len(b) != 4+int(b[3]) {
		a.t.Fatalf("bad command: % x", b)
	}
	op, p := le16(b[1:]), b[4:]
	length := map[uint16]int{cmdDisconnect: 3, cmdEventMask: 8, cmdLEEventMask: 8, cmdScanParams: 7, cmdScanEnable: 2,
		cmdConnect: 25, cmdConnUpdate: 14, cmdEncrypt: 28}[op]
	if len(p) != length {
		a.t.Errorf("command %#x with %d bytes", op, len(p))
	}
	switch op {
	case cmdAddress:
		r := make([]byte, 7)
		reversed(r[1:], hostAddr[1:])
		a.done(op, r...)
	case cmdLEBufferSize:
		if a.shared {
			a.done(op, 0, 0, 0, 0)
		} else {
			a.done(op, 0, byte(a.size), 0, byte(a.free))
		}
	case cmdBufferSize:
		a.done(op, 0, byte(a.size), 0, 64, byte(a.free), 0, 8, 0)
	case cmdRand:
		r := make([]byte, 9)
		rand.Read(r[1:])
		a.done(op, r...)
	case cmdScanParams:
		if a.scan != 0 {
			a.t.Error("changed the scan while it runs")
		}
		a.active = p[0]
		a.done(op, 0)
	case cmdScanEnable:
		a.scan = p[0]
		a.done(op, 0)
	case cmdConnect:
		if a.scan != 0 || a.asked != nil {
			a.t.Error("connecting at a bad time")
		}
		at := address{0: p[5]}
		reversed(at[1:], p[6:12])
		a.asked = &at
		a.event(0x0F, 0, 1, b[1], b[2])
	case cmdConnectCancel:
		a.done(op, 0)
		if a.asked != nil {
			a.asked = nil
			e := make([]byte, 19)
			e[0], e[1] = 1, 2
			a.event(0x3E, e...)
		}
	case cmdDisconnect:
		a.event(0x0F, 0, 1, b[1], b[2])
		if q := a.by(le16(p)); q != nil {
			q.disconnect(0x16)
		}
	case cmdConnUpdate:
		a.event(0x0F, 0, 1, b[1], b[2])
	case cmdEncrypt:
		a.event(0x0F, 0, 1, b[1], b[2])
		q := a.by(le16(p))
		if q == nil {
			break
		}
		k := flipKey(p[12:])
		var rnd [8]byte
		copy(rnd[:], p[2:])
		ediv := [2]byte(p[10:12])
		have, ok := q.ltk, q.bonded && rnd == q.rnd && ediv == q.ediv
		if q.stage == 100 { // just paired
			have, ok = q.stk, rnd == [8]byte{} && ediv == [2]byte{}
		}
		switch {
		case q.fades:
			q.disconnect(8)
		case !ok:
			a.event(0x08, 6, p[0], p[1], 0)
		case have != k:
			q.disconnect(0x3D)
		default:
			q.secure = true
			a.event(0x08, 0, p[0], p[1], 1)
			if q.stage == 100 {
				q.giveKeys()
			}
		}
	default:
		a.done(op, 0)
	}
	return nil
}

func (p *peer) send(cid uint16, b ...byte) {
	b = append([]byte{byte(len(b)), byte(len(b) >> 8), byte(cid), byte(cid >> 8)}, b...)
	flags := byte(2)
	for len(b) > 0 {
		n := min(len(b), p.split)
		p.a.queue = append(p.a.queue, append([]byte{2, byte(p.handle), byte(p.handle>>8) | flags<<4, byte(n), byte(n >> 8)}, b[:n]...))
		b, flags = b[n:], 1
	}
}

func (p *peer) sendKey(kind byte, k key) {
	f := flipKey(k[:])
	p.send(cidSMP, append([]byte{kind}, f[:]...)...)
}

func (p *peer) fail(why byte) {
	p.send(cidSMP, smpFailed, why)
	p.stage = 0
}

// pairing is the other side of what smp.go does.
func (p *peer) pairing(m []byte) {
	secure := p.res[3]&p.req[3]&8 != 0
	tk := key{}
	if p.usesTyped {
		tk = passkeyBytes(p.digits)
	}
	confirm := func(r key) key {
		var preq, pres [7]byte
		reversed(preq[:], p.req[:])
		reversed(pres[:], p.res[:])
		return c1(tk, r, preq, pres, hostAddr, p.at)
	}
	bit := func() byte {
		if !p.usesTyped {
			return 0
		}
		return 0x80 | byte(p.digits>>p.round&1)
	}
	own := [32]byte(p.public[:32])
	switch {
	case m[0] == smpRequest:
		copy(p.req[:], m)
		p.res = [7]byte{smpResponse, p.io, 0, p.auth, p.keySize, 0, m[6] & 3}
		if p.irk == (key{}) {
			p.res[6] &= 1
		}
		p.usesTyped = p.io == 2 && p.req[1] == 0 && (p.req[3]|p.auth)&4 != 0
		p.stage, p.round = 1, 0
		p.send(cidSMP, p.res[:]...)
	case m[0] == smpFailed:
		p.stage = 0
	case p.stage == 1 && !secure && m[0] == smpConfirm:
		p.want = flipKey(m[1:])
		p.stage = 2
		p.typed(func() {
			tk = passkeyBytes(p.digits)
			if !p.usesTyped {
				tk = key{}
			}
			rand.Read(p.mine[:])
			c := confirm(p.mine)
			if p.badReply {
				c[3]++
			}
			p.sendKey(smpConfirm, c)
		})
	case p.stage == 2 && !secure && m[0] == smpRandom:
		r := flipKey(m[1:])
		if confirm(r) != p.want {
			p.fail(4)
			return
		}
		p.stk = s1(tk, p.mine, r)
		p.stage = 100
		p.sendKey(smpRandom, p.mine)
	case p.stage == 1 && secure && m[0] == smpKey:
		reversed(p.theirs[:32], m[1:33])
		reversed(p.theirs[32:], m[33:])
		rand.Read(p.private[:])
		p.public, _ = publicKey(p.private, func() {})
		own = [32]byte(p.public[:32])
		var ok bool
		if p.hostKey, ok = sharedKey(p.private, p.theirs, func() {}); !ok {
			p.a.t.Error("the host's key isn't one")
		}
		b := make([]byte, 65)
		b[0] = smpKey
		reversed(b[1:33], p.public[:32])
		reversed(b[33:], p.public[32:])
		if p.mirror {
			copy(b, m)
		}
		p.send(cidSMP, b...)
		p.stage = 3
		if !p.usesTyped {
			rand.Read(p.mine[:])
			c := f4(own, [32]byte(p.theirs[:32]), p.mine, 0)
			if p.badReply {
				c[3]++
			}
			p.sendKey(smpConfirm, c)
		}
	case p.stage == 3 && p.usesTyped && m[0] == smpConfirm:
		p.want = flipKey(m[1:])
		answer := func() {
			rand.Read(p.mine[:])
			c := f4(own, [32]byte(p.theirs[:32]), p.mine, bit())
			if p.badReply && p.round == 7 {
				c[0]++
			}
			p.sendKey(smpConfirm, c)
		}
		if p.round == 0 {
			p.typed(answer)
		} else {
			answer()
		}
	case p.stage == 3 && m[0] == smpRandom:
		p.na = flipKey(m[1:])
		if p.usesTyped && f4([32]byte(p.theirs[:32]), own, p.na, bit()) != p.want {
			p.fail(4)
			return
		}
		p.sendKey(smpRandom, p.mine)
		if p.round++; p.usesTyped && p.round < 20 {
			return
		}
		p.mac, p.stk = f5(p.hostKey, p.na, p.mine, hostAddr, p.at)
		p.stage = 4
	case p.stage == 4 && m[0] == smpCheck:
		ioA, ioB := [3]byte{p.req[3], p.req[2], p.req[1]}, [3]byte{p.res[3], p.res[2], p.res[1]}
		if flipKey(m[1:]) != f6(p.mac, p.na, p.mine, tk, ioA, hostAddr, p.at) {
			p.fail(0x0B)
			return
		}
		for i := 0; i < 16-int(p.keySize); i++ {
			p.stk[i] = 0
		}
		p.stage = 100
		c := f6(p.mac, p.mine, p.na, tk, ioB, p.at, hostAddr)
		if p.badCheck {
			c[15]++
		}
		p.sendKey(smpCheck, c)
	default:
		p.a.t.Errorf("pairing: % x at stage %d", m, p.stage)
	}
}

func (p *peer) typed(f func()) {
	if !p.usesTyped {
		f()
		return
	}
	p.a.later(p.delay, f)
}

func (p *peer) giveKeys() {
	p.stage, p.bonded = 0, true
	if p.res[3]&p.req[3]&8 != 0 {
		p.ltk, p.ediv, p.rnd = p.stk, [2]byte{}, [8]byte{}
	} else {
		rand.Read(p.ltk[:])
		rand.Read(p.ediv[:])
		rand.Read(p.rnd[:])
		p.sendKey(smpLTK, p.ltk)
		p.send(cidSMP, append(append([]byte{smpID}, p.ediv[:]...), p.rnd[:]...)...)
	}
	if p.res[6]&2 != 0 {
		p.sendKey(smpIRK, p.irk)
		b := make([]byte, 8)
		b[0], b[1] = smpAddress, p.id[0]
		reversed(b[2:], p.id[1:])
		p.send(cidSMP, b...)
	}
}

// attribute is a small GATT server.
func (p *peer) attribute(m []byte) {
	fail := func(code byte) { p.send(cidATT, 1, m[0], m[1], m[2], code) }
	if len(m) > p.mtu {
		p.a.t.Errorf("a request of %d bytes", len(m))
	}
	find := func(h uint16) *attr {
		for i := range p.attrs {
			if p.attrs[i].handle == h {
				return &p.attrs[i]
			}
		}
		return nil
	}
	group := func(h uint16) uint16 { // the end of the service that starts there
		end := uint16(0xFFFF)
		for i := len(p.attrs) - 1; p.attrs[i].handle > h; i-- {
			if p.attrs[i].uuid == uuidPrimary {
				end = p.attrs[i].handle - 1
			}
		}
		return end
	}
	switch m[0] {
	case 0x02:
		if p.noMTU {
			fail(6)
			return
		}
		p.mtu = 100
		p.send(cidATT, 3, 100, 0)
	case 0x10, 0x08:
		from, to, uuid := le16(m[1:]), le16(m[3:]), le16(m[5:])
		var out []byte
		for _, x := range p.attrs {
			if x.handle < from || x.handle > to || x.uuid != uuid {
				continue
			}
			b := []byte{byte(x.handle), byte(x.handle >> 8)}
			if m[0] == 0x10 {
				e := group(x.handle)
				b = append(b, byte(e), byte(e>>8))
			}
			b = append(b, x.value...)
			if out == nil {
				out = []byte{m[0] + 1, byte(len(b))}
			}
			if len(b) != int(out[1]) || len(out)+len(b) > p.mtu {
				break
			}
			out = append(out, b...)
		}
		if out == nil {
			fail(0x0A)
			return
		}
		p.send(cidATT, out...)
	case 0x04:
		from, to := le16(m[1:]), le16(m[3:])
		out := []byte{5, 1}
		for _, x := range p.attrs {
			if x.handle >= from && x.handle <= to && len(out)+4 <= p.mtu {
				out = append(out, byte(x.handle), byte(x.handle>>8), byte(x.uuid), byte(x.uuid>>8))
			}
		}
		if len(out) == 2 {
			fail(0x0A)
			return
		}
		p.send(cidATT, out...)
	case 0x0A, 0x0C:
		x := find(le16(m[1:]))
		switch {
		case x == nil:
			fail(1)
		case !p.secure && x.uuid != uuidDeviceName:
			fail(5)
		case m[0] == 0x0A:
			p.send(cidATT, append([]byte{0x0B}, x.value[:min(len(x.value), p.mtu-1)]...)...)
		case int(le16(m[3:])) > len(x.value) || len(x.value) < p.mtu:
			fail(7)
		default:
			v := x.value[le16(m[3:]):]
			p.send(cidATT, append([]byte{0x0D}, v[:min(len(v), p.mtu-1)]...)...)
		}
	case 0x12, 0x52:
		x := find(le16(m[1:]))
		if x == nil || !p.secure {
			fail(5)
			return
		}
		x.value = m[3:]
		if m[0] == 0x12 {
			p.send(cidATT, 0x13)
		} else {
			p.lights = append(p.lights, m[3:]...)
		}
	case 0x01, 0x03, 0x1E:
		p.answers = append(p.answers, m)
	default:
		p.a.t.Errorf("request % x", m)
	}
}

// key sends a report of the keyboard.
func (p *peer) press(keys ...byte) {
	b := make([]byte, 11)
	b[0], b[1] = 0x1B, byte(p.report)
	copy(b[5:], keys)
	for _, x := range p.attrs {
		if x.uuid == uuidNotify && x.handle == p.report+1 && len(x.value) == 2 && x.value[0] == 1 {
			p.send(cidATT, b...)
			return
		}
	}
	p.a.t.Error("nobody has asked for reports")
}

const keyboardMap = "05010906a10185010507" + "19e029e71500250175019508810295017508810195067508150026ff00050719002aff008100" +
	"050819012903150025019503750191029501750591 01c0"

func newPeer(a *air, name string) *peer {
	s := ""
	for _, c := range keyboardMap {
		if c != ' ' {
			s += string(c)
		}
	}
	m, err := hex.DecodeString(s)
	if err != nil {
		a.t.Fatal(err)
	}
	if _, err := hid.Parse(m); err != nil {
		a.t.Fatal(err)
	}
	p := &peer{a: a, name: name, visible: true, io: 3, auth: 0x09, keySize: 16, split: 27, report: 24,
		at: address{0, 0xC4, 1, 2, 3, 4, byte(5 + len(a.peers))}}
	p.id = p.at
	long := append([]byte(name), " with a name that is longer than one message"...)
	p.attrs = []attr{
		{handle: 1, uuid: uuidPrimary, value: []byte{0x00, 0x18}},
		{handle: 2, uuid: uuidChar, value: []byte{2, 3, 0, 0x00, 0x2A}},
		{handle: 3, uuid: uuidDeviceName, value: long[:len(name)]},
		{handle: 10, uuid: uuidPrimary, value: []byte{0x0A, 0x18}},
		{handle: 11, uuid: uuidChar, value: []byte{2, 12, 0, 0x50, 0x2A}},
		{handle: 12, uuid: uuidPnP, value: []byte{2, 0x6D, 0x04, 0x42, 0xB3, 1, 0}},
		{handle: 20, uuid: uuidPrimary, value: []byte{0x12, 0x18}},
		{handle: 21, uuid: uuidChar, value: []byte{2, 22, 0, 0x4B, 0x2A}},
		{handle: 22, uuid: uuidReportMap, value: m},
		{handle: 23, uuid: uuidChar, value: []byte{0x12, 24, 0, 0x4D, 0x2A}},
		{handle: 24, uuid: uuidReport},
		{handle: 25, uuid: uuidNotify, value: []byte{0, 0}},
		{handle: 26, uuid: uuidReference, value: []byte{1, 1}},
		{handle: 27, uuid: uuidChar, value: []byte{0x0E, 28, 0, 0x4D, 0x2A}},
		{handle: 28, uuid: uuidReport},
		{handle: 29, uuid: uuidReference, value: []byte{1, 2}},
		// The battery, with a number of a maker's own.
		{handle: 40, uuid: uuidPrimary, value: bytes.Repeat([]byte{7}, 16)},
	}
	a.peers = append(a.peers, p)
	return p
}

type memory struct{ b []byte }

func (m *memory) Load() ([]byte, error) { return m.b, nil }
func (m *memory) Save(b []byte) error   { m.b = b; return nil }

type bench struct {
	*testing.T
	a      *air
	h      *Host
	in     *input.Devices
	keys   *memory
	errs   []error
	digits string
	end    chan error
}

func newBench(t *testing.T) *bench {
	b := &bench{T: t, a: &air{t: t, free: 4, size: 27}, keys: &memory{}}
	b.start()
	return b
}

func (b *bench) start() {
	b.a.broken, b.a.scan, b.a.asked, b.a.queue = nil, 0, nil, nil
	b.in = input.New()
	b.h = New(b.a)
	b.h.Store = b.keys
	b.h.OnError = func(what string, err error) { b.errs = append(b.errs, err) }
	b.h.OnPasskey = func(name, digits string, done bool) {
		b.digits = digits
		if !done {
			n, _ := strconv.Atoi(digits)
			for _, p := range b.a.peers {
				if p.digits == 0 {
					p.digits = uint32(n)
				}
			}
		}
	}
}

func (b *bench) run() {
	b.end = make(chan error, 1)
	go func(h *Host, in *input.Devices, end chan error) { end <- h.Run(in) }(b.h, b.in, b.end)
	time.Sleep(200 * time.Millisecond)
	synctest.Wait()
}

func (b *bench) stop() {
	b.a.broken = ErrGone
	for _, p := range b.a.peers {
		p.handle = 0
	}
	b.a.pass()
	if err := <-b.end; err != ErrGone {
		b.Error("ended with", err)
	}
}

func (b *bench) sleep(d time.Duration) { b.a.pass(); time.Sleep(d); synctest.Wait() }

// connected checks that a peer is there and that its keys arrive.
func (b *bench) connected(p *peer) {
	b.Helper()
	if p.handle == 0 || !p.secure {
		b.Fatalf("%s isn't connected safely; errors %v", p.name, b.errs)
	}
	found := false
	for _, i := range b.in.List() {
		if i.Name == p.name {
			found = true
			if i.Kind != hid.IsKeyboard || !i.Bluetooth || i.Vendor != 0x46D || i.Product != 0xB342 {
				b.Errorf("info %+v", i)
			}
		}
	}
	if !found {
		b.Fatalf("%s isn't in %v; errors %v", p.name, b.in.List(), b.errs)
	}
	if n := len(p.a.queue); n > 0 {
		b.Fatal("left in the queue:", n)
	}
}

func each(t *testing.T, f func(b *bench, p *peer)) {
	for _, c := range []struct {
		name string
		set  func(b *bench, p *peer)
	}{
		{"legacy just works", func(b *bench, p *peer) { p.auth = 1 }},
		{"legacy passkey", func(b *bench, p *peer) { p.auth, p.io = 5, 2 }},
		{"legacy, no display here", func(b *bench, p *peer) { p.auth, p.io, b.h.OnPasskey = 1, 2, nil }},
		{"secure just works", func(b *bench, p *peer) {}},
		{"secure passkey", func(b *bench, p *peer) { p.auth, p.io = 0x0D, 2 }},
		{"secure, short key", func(b *bench, p *peer) { p.keySize = 7 }},
		{"private address", func(b *bench, p *peer) {
			p.irk = key{1, 2, 3}
			p.id = address{1, 0xC1, 9, 9, 9, 9, 9}
			p.renew()
		}},
		{"small messages", func(b *bench, p *peer) { p.noMTU = true }},
		{"shared buffers", func(b *bench, p *peer) { b.a.shared = true; b.a.size = 200; b.a.free = 1; p.split = 250 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBench(t)
				p := newPeer(b.a, "Keys")
				p.delay = 20 * time.Second
				c.set(b, p)
				f(b, p)
			})
		})
	}
}

// renew gives a peer another private address.
func (p *peer) renew() {
	p.at = address{1, 0x40 | byte(rand.Intn(64)), byte(rand.Int()), byte(rand.Int())}
	var in key
	copy(in[13:], p.at[1:4])
	h := encrypt(p.irk, in)
	copy(p.at[4:], h[13:])
}

func TestPairAndReturn(t *testing.T) {
	each(t, func(b *bench, p *peer) {
		b.run()
		b.sleep(3 * time.Second)
		if p.handle != 0 || len(b.in.List()) > 0 {
			b.Fatal("connected to a stranger without being asked to")
		}
		b.h.Pair(time.Minute)
		b.sleep(5 * time.Second)
		if s := b.h.State(); p.usesTyped && (s.Joining != "Keys" || len(b.digits) != 6) {
			b.Errorf("while typing: %+v, digits %q", s, b.digits)
		}
		b.sleep(25 * time.Second)
		b.connected(p)
		if s := b.h.State(); s.Pairing || s.Joining != "" || len(s.Paired) != 1 || s.Paired[0] != "Keys" {
			b.Errorf("state %+v", s)
		}
		if b.digits != "" {
			b.Error("the digits stay")
		}
		if len(b.errs) > 0 {
			b.Error(b.errs)
		}

		// It goes to sleep and wakes up.
		p.disconnect(0x13)
		p.off = true
		b.sleep(time.Second)
		if len(b.in.List()) != 0 {
			b.Error("still there")
		}
		p.off, p.visible = false, false
		if p.irk != (key{}) {
			p.renew()
		}
		b.sleep(2 * time.Second)
		b.connected(p)

		// And after a restart.
		b.stop()
		b.start()
		b.run()
		b.sleep(2 * time.Second)
		b.connected(p)

		b.h.Forget()
		b.sleep(5 * time.Second)
		if p.handle != 0 || len(b.in.List()) > 0 || len(b.h.State().Paired) > 0 {
			b.Error("not forgotten")
		}
		b.stop()
	})
}

func TestReports(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		p := newPeer(b.a, "Keys")
		type stroke struct {
			k    input.Key
			down bool
		}
		var got []stroke
		b.in.OnKey = func(k input.Key, down bool) bool { got = append(got, stroke{k, down}); return true }
		b.run()
		b.h.Pair(time.Minute)
		b.sleep(5 * time.Second)
		b.connected(p)
		p.press(4)
		p.press(4, 5)
		p.press()
		p.send(cidATT, 0x1B, 99, 0, 1)                             // nobody's
		p.send(cidATT, 0x1B)                                       // too short
		p.send(cidATT, 0x02, 23, 0)                                // questions
		p.send(cidATT, 0x0A, 1, 0)                                 //
		p.send(cidSignal, 0x12, 7, 8, 0, 6, 0, 9, 0, 0, 0, 200, 0) // faster, please
		p.send(cidSignal, 0x12, 8, 8, 0, 9, 0, 6, 0, 0, 0, 200, 0) // nonsense
		b.sleep(time.Second)
		b.in.Poll(nil, time.Now())
		want := []stroke{{4, true}, {5, true}, {4, false}, {5, false}}
		if len(got) != 4 || got[0] != want[0] || got[1] != want[1] {
			t.Error(got)
		}
		if len(p.answers) != 2 || p.answers[0][0] != 3 || p.answers[1][0] != 1 {
			t.Errorf("answers % x", p.answers)
		}
		if len(p.signals) != 2 || p.signals[0][4] != 0 || p.signals[1][4] != 1 {
			t.Errorf("signals % x", p.signals)
		}
		b.connected(p)
		if len(p.lights) != 0 {
			t.Error("lights", p.lights)
		}
		b.in.OnKey = nil
		app := widgettest.NewScreen(200, 200).Start(&tw.Text{Data: "x"})
		p.press(0x39) // Caps Lock
		p.press()
		b.sleep(100 * time.Millisecond)
		b.in.Poll(app, time.Now())
		b.sleep(100 * time.Millisecond)
		if len(p.lights) != 1 || p.lights[0] != 2 {
			t.Error("lights", p.lights)
		}
		b.stop()
	})
}

func TestFailures(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(p *peer)
		want error
	}{
		{"wrong digits", func(p *peer) { p.auth, p.io, p.digits = 5, 2, 1_000_000 }, ErrPasskey},
		{"wrong digits, secure", func(p *peer) { p.auth, p.io, p.digits = 0x0D, 2, 1_000_001 }, ErrPasskey},
		{"a lie", func(p *peer) { p.badReply = true }, ErrPairing},
		{"a lie, legacy", func(p *peer) { p.auth, p.badReply = 1, true }, ErrPasskey},
		{"a lie, digits", func(p *peer) { p.auth, p.io, p.badReply = 0x0D, 2, true }, ErrPasskey},
		{"a lie at the end", func(p *peer) { p.badCheck = true }, ErrPairing},
		{"own key", func(p *peer) { p.mirror = true }, ErrPairing},
		{"weak key", func(p *peer) { p.keySize = 6 }, ErrPairing},
		{"no keyboard", func(p *peer) { p.attrs = p.attrs[:6] }, ErrProfile},
		{"nobody types", func(p *peer) { p.io, p.delay = 2, time.Hour }, ErrTimeout},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBench(t)
				p := newPeer(b.a, "Keys")
				c.set(p)
				b.run()
				b.h.Pair(3 * time.Second)
				b.sleep(90 * time.Second)
				if len(b.errs) != 1 || b.errs[0] != c.want {
					t.Errorf("errors %v, want %v", b.errs, c.want)
				}
				if p.handle != 0 || len(b.in.List()) > 0 || len(b.h.State().Paired) > 0 || b.digits != "" {
					t.Error("something is left of it")
				}
				b.stop()
			})
		})
	}
}

// The device was paired with something else since.
func TestDeviceForgot(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t)
			p := newPeer(b.a, "Keys")
			b.run()
			b.h.Pair(time.Minute)
			b.sleep(5 * time.Second)
			b.connected(p)
			if wrong {
				p.ltk[0]++
			} else {
				p.bonded = false
			}
			p.disconnect(0x13)
			b.sleep(20 * time.Second)
			if len(b.in.List()) > 0 || len(b.h.State().Paired) != 1 {
				t.Error("it must not pair by itself")
			}
			b.h.Pair(time.Minute)
			b.sleep(20 * time.Second)
			b.connected(p)
			if len(b.h.State().Paired) != 1 {
				t.Error(b.h.State())
			}
			b.stop()
		})
	}
}

// Bad reception while the user adds another device is no reason to drop one.
func TestKeepsBond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		p := newPeer(b.a, "Keys")
		b.run()
		b.h.Pair(time.Minute)
		b.sleep(5 * time.Second)
		b.connected(p)
		p.fades = true
		p.disconnect(8)
		b.h.Pair(3 * time.Second)
		b.sleep(10 * time.Second)
		if len(b.errs) == 0 || len(b.h.State().Paired) != 1 {
			t.Error(b.errs, b.h.State())
		}
		p.fades = false
		b.sleep(10 * time.Second)
		b.connected(p)
		b.stop()
	})
}

// The radio never says that it is done with what a lost device should get.
func TestCredits(t *testing.T) {
	h := New(sink{})
	h.aclFree, h.aclSize = 3, 27
	c := &conn{h: h, handle: 0x40}
	h.conns = []*conn{c}
	c.write(cidATT, make([]byte, 40)...)
	if h.aclFree != 1 {
		t.Error(h.aclFree)
	}
	h.handle([]byte{4, 0x05, 4, 0, 0x40, 0, 8})
	if h.aclFree != 3 || !c.gone || len(h.conns) != 0 {
		t.Error(h.aclFree, c.gone)
	}
}

func TestTwo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		p, q := newPeer(b.a, "One"), newPeer(b.a, "Two")
		q.off = true
		b.run()
		b.h.Pair(time.Minute)
		b.sleep(5 * time.Second)
		b.connected(p)
		q.off, q.auth, q.io, q.delay = false, 0x0D, 2, 10*time.Second
		b.h.Pair(time.Minute)
		b.sleep(5 * time.Second)
		// The first one goes on while the other is being paired.
		n := 0
		b.in.OnKey = func(input.Key, bool) bool { n++; return true }
		p.press(4)
		b.sleep(100 * time.Millisecond)
		b.in.Poll(nil, time.Now())
		if n != 1 || q.secure {
			t.Error("no key while pairing", n, q.secure)
		}
		b.sleep(10 * time.Second)
		b.connected(p)
		b.connected(q)
		// The one leaves in the middle of a request of the other.
		p.disconnect(8)
		b.sleep(5 * time.Second)
		b.connected(p)
		b.connected(q)
		b.stop()
	})
}

func TestNoRadio(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.a.noAnswr = true
		if err := b.h.Run(b.in); err != ErrTimeout {
			t.Error(err)
		}
	})
}

func TestBonds(t *testing.T) {
	in := []bond{{at: address{1, 2, 3}, ltk: key{4}, rand: [8]byte{5}, ediv: [2]byte{6, 7}, irk: key{8}, hasIRK: true, name: "Tästatur"}, {name: ""}}
	b := writeBonds(in)
	out := readBonds(b)
	if len(out) != 2 || out[0] != in[0] || out[1] != in[1] {
		t.Errorf("%+v", out)
	}
	for i := range b {
		if n := len(readBonds(b[:i])); n > 1 {
			t.Error(i, n)
		}
	}
}

// Nothing that a device or the radio sends may stop the program.
func FuzzPackets(f *testing.F) {
	f.Add([]byte{4, 0x3E, 12, 2, 1, 0, 0, 1, 2, 3, 4, 5, 6, 0, 0})
	f.Add([]byte{2, 0x40, 0x20, 7, 0, 3, 0, 4, 0, 0x1B, 24, 0})
	f.Add([]byte{2, 0x40, 0x20, 9, 0, 5, 0, 5, 0, 0x12, 1, 2, 3, 4})
	f.Fuzz(func(t *testing.T, p []byte) {
		if len(p) == 0 {
			return
		}
		h := New(sink{})
		h.aclFree, h.aclSize = 1000, 27
		h.in = input.New()
		c := &conn{h: h, handle: 0x40}
		h.conns = []*conn{c}
		for range 3 {
			h.handle(p)
		}
	})
}

type sink struct{}

func (sink) Send([]byte) error           { return nil }
func (sink) Receive([]byte) (int, error) { return 0, nil }
