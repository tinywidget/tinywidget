//go:build esp32p4

package usb

import (
	"device/esp"
	"errors"
	irq "runtime/interrupt"
	"time"
	"unsafe"
)

// Sound goes through channel 1, a packet in each frame of a millisecond. The
// controller doesn't go on to the next packet by itself, so an interrupt does it.
// That needs nothing from the program, which can draw in the meantime.
const (
	haintmsk = dwc2Base + 0x418

	ch1char   = dwc2Base + 0x520
	ch1splt   = dwc2Base + 0x524
	ch1int    = dwc2Base + 0x528
	ch1intmsk = dwc2Base + 0x52C
	ch1tsiz   = dwc2Base + 0x530
	ch1dma    = dwc2Base + 0x534

	sendInterrupt = 13 // of the processor; TinyGo and TinyWidget use others
)

type sender struct {
	mem    []byte // the pieces
	size   int    // the most that a piece can have
	step   int    // from one piece to the next
	length []uint16
	char   uint32

	// These are shared with the interrupt.
	waiting, first int
	running        bool
	frame          uint32 // the one that the packet is for
	failed         int

	next   int // the piece that Send fills
	closed bool
}

var sending *sender // the only one there can be

func (c *dwc2) openSender(p Pipe, n int) (Sender, error) {
	if sending != nil && !sending.closed {
		return nil, errors.New("usb: sound goes to another device already")
	}
	if load(ch1char)&chEnable != 0 && !stopSending() {
		return nil, errors.New("usb: the controller doesn't stop")
	}
	sending = nil
	step := (p.MaxPacket + 63) &^ 63
	b := make([]byte, n*step+cacheLine)
	skip := int(-uintptr(unsafe.Pointer(&b[0])) % cacheLine)
	s := &sender{mem: b[skip : skip+n*step], size: p.MaxPacket, step: step, length: make([]uint16, n),
		char: uint32(p.MaxPacket) | uint32(p.Endpoint)<<11 | 1<<18 | 1<<20 | uint32(p.Address)<<22 | chEnable}
	store(ch1int, 0x3FFF)
	store(ch1splt, 0)
	store(ch1intmsk, intHalted)
	sending = s
	store(haintmsk, 1<<1)
	store(gintmsk, 1<<25)
	change(gahbcfg, 0, 1)
	// The number in the matrix is the processor's plus 16.
	esp.INTERRUPT_CORE0.USB_OTG_INT_MAP.Set(sendInterrupt + 16)
	if err := irq.New(sendInterrupt, func(irq.Interrupt) { sendNext() }).Enable(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// sendNext is the interrupt: a packet is over.
func sendNext() {
	why := load(ch1int)
	store(ch1int, why)
	s := sending
	if s == nil || !s.running || why&intHalted == 0 {
		return
	}
	if why&intDone == 0 {
		s.failed++
		if why&intOverrun != 0 { // it was too late for its frame
			s.start()
			return
		}
	}
	s.waiting--
	if s.first++; s.first == len(s.length) {
		s.first = 0
	}
	if s.running = s.waiting > 0; !s.running {
		return
	}
	last := s.frame
	s.start()
	if late := (s.frame - last - 1) & 0x3FFF; late < 1000 {
		s.failed += int(late)
	}
}

// start sends the first piece in the next frame.
func (s *sender) start() {
	store(ch1tsiz, 1<<19|uint32(s.length[s.first]))
	store(ch1dma, uint32(uintptr(unsafe.Pointer(&s.mem[s.first*s.step]))))
	s.frame = (load(hfnum) + 1) & 0x3FFF
	store(ch1char, s.char|(s.frame&1)*chOddFrame)
}

func (s *sender) Send(data []byte) bool {
	if s.closed || len(data) > s.size || s.Waiting() == len(s.length) {
		return false
	}
	b := s.mem[s.next*s.step:][:s.step]
	copy(b, data)
	beforeOut(uintptr(unsafe.Pointer(&b[0])), uintptr(s.step))
	s.length[s.next] = uint16(len(data))
	if s.next++; s.next == len(s.length) {
		s.next = 0
	}
	state := irq.Disable()
	s.waiting++
	irq.Restore(state)
	return true
}

func (s *sender) Start() {
	state := irq.Disable()
	if !s.closed && !s.running && s.waiting > 0 {
		s.running = true
		s.start()
	}
	irq.Restore(state)
}

func (s *sender) Waiting() int {
	state := irq.Disable()
	defer irq.Restore(state)
	return s.waiting
}

func (s *sender) Failed() int {
	state := irq.Disable()
	defer irq.Restore(state)
	return s.failed
}

func (s *sender) Close() {
	if s.closed {
		return
	}
	state := irq.Disable()
	s.closed, s.running, s.waiting = true, false, 0
	irq.Restore(state)
	store(haintmsk, 0)
	// If it doesn't stop, the controller may still read the memory. So that
	// nothing else gets it, sending keeps pointing there.
	if load(ch1char)&chEnable == 0 || stopSending() {
		sending = nil
	}
}

func stopSending() bool {
	store(ch1char, load(ch1char)|chEnable|chDisable)
	ok := waitFor(ch1char, chEnable, 0, 10*time.Millisecond)
	store(ch1int, 0x3FFF)
	return ok
}
