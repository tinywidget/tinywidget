//go:build esp32p4 || esp32s3 || rk3506

package usb

import (
	"errors"
	"runtime/volatile"
	"time"
	"unsafe"
)

// The controllers of the ESP32-P4, ESP32-S3 and RK3506 are all a Synopsys DWC2.
// Register names are Synopsys's; dwc2Base and the PHYs are in the files for
// the chips.
const (
	gahbcfg   = dwc2Base + 0x008
	gusbcfg   = dwc2Base + 0x00C
	grstctl   = dwc2Base + 0x010
	gintsts   = dwc2Base + 0x014
	gintmsk   = dwc2Base + 0x018
	grxfsiz   = dwc2Base + 0x024
	gnptxfsiz = dwc2Base + 0x028
	gsnpsid   = dwc2Base + 0x040
	ghwcfg3   = dwc2Base + 0x04C
	hptxfsiz  = dwc2Base + 0x100
	hcfg      = dwc2Base + 0x400
	hfir      = dwc2Base + 0x404
	hfnum     = dwc2Base + 0x408
	hprt0     = dwc2Base + 0x440
	pcgctl    = dwc2Base + 0xE00

	// Channel 0, the only one used.
	hcchar = dwc2Base + 0x500
	hcsplt = dwc2Base + 0x504
	hcint  = dwc2Base + 0x508
	hctsiz = dwc2Base + 0x510
	hcdma  = dwc2Base + 0x514

	prtConnected = 1 << 0
	prtEnabled   = 1 << 2
	prtReset     = 1 << 8
	prtPower     = 1 << 12
	// Writing 1 to these clears them, and for prtEnabled turns the port off.
	prtWriteClears = 1<<1 | prtEnabled | 1<<3 | 1<<5

	chEnable   = 1 << 31
	chDisable  = 1 << 30
	chOddFrame = 1 << 29

	intDone    = 1 << 0
	intHalted  = 1 << 1
	intStall   = 1 << 3
	intNAK     = 1 << 4
	intOverrun = 1 << 9  // the frame was over too soon
	intToggle  = 1 << 10 // the packet had come before
)

func load(r uintptr) uint32     { return volatile.LoadUint32((*uint32)(unsafe.Pointer(r))) }
func store(r uintptr, v uint32) { volatile.StoreUint32((*uint32)(unsafe.Pointer(r)), v) }

// change sets the bits in mask to those in v.
func change(r uintptr, mask, v uint32) { store(r, load(r)&^mask|v) }

// waitFor returns whether the bits in mask became want in time.
func waitFor(r uintptr, mask, want uint32, d time.Duration) bool {
	for start := time.Now(); load(r)&mask != want; time.Sleep(20 * time.Microsecond) {
		if time.Since(start) > d {
			return load(r)&mask == want
		}
	}
	return true
}

const (
	bufSize   = 1024 // a multiple of every packet size and of a cache line
	cacheLine = 128
)

type dwc2 struct {
	buf []byte // the controller reads and writes only this
}

// Open starts the USB port as a host. It doesn't switch on any power: the
// device needs 5 V from the board or from elsewhere.
//
// On the ESP32-P4 this is the high-speed port, which works at full speed. On
// the ESP32-S3 it is the only one, on GPIO19 and GPIO20: from then on, there
// is no USB serial, and to flash the board again, hold BOOT while resetting it.
// On the RK3506 it is the second one.
func Open() (Controller, error) {
	startPHY()
	time.Sleep(10 * time.Millisecond)
	if id := load(gsnpsid); id>>16 != 0x4F54 {
		return nil, errors.New("usb: the controller doesn't answer")
	}
	store(gahbcfg, 0) // no interrupts
	store(gintmsk, 0)
	if err := resetCore(); err != nil {
		return nil, err
	}
	// Always a host, with the PHY that the chip has.
	change(gusbcfg, 1<<30|1<<9|1<<8|1<<6|1<<4|1<<3|7, 1<<29|usbConfig)
	if err := resetCore(); err != nil { // makes it use the PHY settings
		return nil, err
	}
	if !waitFor(gintsts, 1, 1, 200*time.Millisecond) {
		return nil, errors.New("usb: the controller doesn't become a host")
	}
	store(pcgctl, 0)
	change(hcfg, 1<<23|7, 1<<2|clockSelect) // no descriptors in memory, and never high speed
	store(gahbcfg, 1<<5)                    // DMA

	// Its memory, in words: receiving, sending, and sending on a schedule.
	// The last part holds the state of the channels.
	depth := load(ghwcfg3) >> 16
	if depth < 200 {
		return nil, errors.New("usb: the controller has too little memory")
	}
	depth = min(depth, 1024)
	rx, tx, periodic := depth/2, depth/4, depth/8
	store(grxfsiz, rx)
	store(gnptxfsiz, tx<<16|rx)
	store(hptxfsiz, periodic<<16|(rx+tx))
	store(grstctl, 0x10<<6|1<<5) // empty all that sends
	if !waitFor(grstctl, 1<<5, 0, 10*time.Millisecond) {
		return nil, ErrTimeout
	}
	store(grstctl, 1<<4) // and what receives
	if !waitFor(grstctl, 1<<4, 0, 10*time.Millisecond) {
		return nil, ErrTimeout
	}

	// Starting on a cache line keeps other data out of the buffer's lines.
	b := make([]byte, bufSize+cacheLine)
	skip := int(-uintptr(unsafe.Pointer(&b[0])) % cacheLine)
	change(hprt0, prtWriteClears, prtPower)
	return &dwc2{buf: b[skip : skip+bufSize]}, nil
}

func resetCore() error {
	const idle, done = 1 << 31, 1 << 29
	failed := errors.New("usb: the controller doesn't reset")
	if !waitFor(grstctl, idle, idle, 100*time.Millisecond) {
		return failed
	}
	change(grstctl, 0, 1)
	// From version 4.20a on, a bit tells the end and the program clears the reset.
	if load(gsnpsid)&0xFFFF >= 0x420A {
		if !waitFor(grstctl, done, done, 100*time.Millisecond) {
			return failed
		}
		change(grstctl, 1, done)
	} else if !waitFor(grstctl, 1, 0, 100*time.Millisecond) {
		return failed
	}
	if !waitFor(grstctl, idle, idle, 100*time.Millisecond) {
		return failed
	}
	time.Sleep(time.Millisecond)
	return nil
}

func (c *dwc2) Connected() bool { return load(hprt0)&prtConnected != 0 }

func (c *dwc2) Reset() (Speed, error) {
	time.Sleep(100 * time.Millisecond) // until the plug sits firmly
	for {
		if !c.Connected() {
			return 0, ErrNoDevice
		}
		change(hprt0, prtWriteClears, prtReset)
		time.Sleep(50 * time.Millisecond)
		change(hprt0, prtWriteClears|prtReset, 0)
		if !waitFor(hprt0, prtEnabled, prtEnabled, 100*time.Millisecond) {
			return 0, ErrTimeout
		}
		s := Speed(load(hprt0) >> 17 & 3)
		if s != Full && s != Low {
			return 0, ErrBus
		}
		// How many ticks of the PHY's clock a frame takes. If that clock has to
		// change for the device's speed, the reset has to be done again.
		clock, frame := clockFor(s)
		store(hfir, frame)
		if load(hcfg)&3 == clock {
			time.Sleep(20 * time.Millisecond) // the device's time to recover
			return s, nil
		}
		change(hcfg, 3, clock)
	}
}

func (c *dwc2) Transfer(p *Pipe, data []byte, timeout time.Duration) (int, error) {
	if behindHub(p) {
		return c.slow(p, data, timeout)
	}
	if !p.Interrupt {
		if len(data) > len(c.buf) {
			n, err := c.Transfer(p, data[:len(c.buf)], timeout)
			if err != nil || n < len(c.buf) {
				return n, err
			}
			more, err := c.Transfer(p, data[n:], timeout)
			return n + more, err
		}
		return c.chunk(p, data, timeout)
	}
	// One packet at a time, because the device may be busy after each.
	total := 0
	for start := time.Now(); ; {
		n := min(len(data)-total, p.MaxPacket)
		got, err := c.chunk(p, data[total:total+n], timeout)
		total += got
		if err == ErrNAK && total > 0 && time.Since(start) < timeout {
			time.Sleep(200 * time.Microsecond)
			continue // the rest is still to come
		}
		if err != nil || got < p.MaxPacket || total == len(data) {
			return total, err
		}
	}
}

// behindHub returns whether p is of a low-speed device that a hub is between.
func behindHub(p *Pipe) bool {
	return p.Speed == Low && Speed(load(hprt0)>>17&3) == Full
}

// slow is Transfer for a low-speed device behind a hub. On the Lyra Zero W, a
// mouse there never answered what was sent right after the start of a frame,
// so this sends each packet well inside of one, and again if it is lost.
func (c *dwc2) slow(p *Pipe, data []byte, timeout time.Duration) (int, error) {
	total := 0
	for start, lost := time.Now(), 0; ; {
		n := min(len(data)-total, p.MaxPacket)
		frame := load(hfir) & 0xFFFF
		for wait := time.Now(); time.Since(wait) < 5*time.Millisecond; time.Sleep(20 * time.Microsecond) {
			if left := load(hfnum) >> 16; left < frame/10*9 && left > frame/4 {
				break
			}
		}
		got, err := c.chunk(p, data[total:total+n], timeout)
		if err == ErrBus && lost < 3 {
			lost++
			continue
		}
		total += got
		if err == ErrNAK && total > 0 && time.Since(start) < timeout {
			continue // the rest is still to come
		}
		if err != nil || got < p.MaxPacket || total == len(data) {
			return total, err
		}
		lost = 0
	}
}

// chunk is a transfer that fits in the buffer. The controller cuts it into
// packets and, for control transfers, repeats those that the device is too
// busy for.
func (c *dwc2) chunk(p *Pipe, data []byte, timeout time.Duration) (int, error) {
	packets := max((len(data)+p.MaxPacket-1)/p.MaxPacket, 1)
	size := len(data)
	if p.In {
		size = packets * p.MaxPacket // it stores whole packets only
	}
	if size > len(c.buf) {
		return 0, errShort
	}
	start := uintptr(unsafe.Pointer(&c.buf[0]))
	if p.In {
		beforeIn(start, bufSize)
	} else {
		copy(c.buf, data)
		beforeOut(start, bufSize)
	}
	char := uint32(p.MaxPacket) | uint32(p.Endpoint)<<11 | 1<<20 | uint32(p.Address)<<22 | chEnable
	if p.In {
		char |= 1 << 15
	}
	if p.Speed == Low {
		char |= 1 << 17
	}
	store(hcint, 0x3FFF)
	store(hcsplt, 0)
	store(hctsiz, uint32(p.PID)<<29|uint32(packets)<<19|uint32(size))
	store(hcdma, uint32(start))
	// The controller sends interrupt transfers at the start of a frame. To send
	// one later, slow makes it a control transfer, which looks the same on the
	// wire, but goes on by itself when the device has nothing.
	later := p.Interrupt && behindHub(p)
	if p.Interrupt && !later {
		char |= interrupt << 18
		if load(hfnum)&1 == 0 { // in the next frame
			char |= chOddFrame
		}
	}
	store(hcchar, char)

	var halted bool
	if later {
		for start := time.Now(); !halted && load(hcint)&intNAK == 0 && time.Since(start) < timeout; time.Sleep(20 * time.Microsecond) {
			halted = load(hcint)&intHalted != 0
		}
	} else {
		halted = waitFor(hcint, intHalted, intHalted, timeout)
	}
	if !halted {
		store(hcchar, load(hcchar)|chEnable|chDisable)
		if !waitFor(hcint, intHalted, intHalted, 10*time.Millisecond) {
			return 0, errors.New("usb: the controller doesn't stop")
		}
	}
	why, left := load(hcint), load(hctsiz)
	n := 0
	if p.In {
		n = min(size-int(left&0x7FFFF), len(data))
		afterIn(start, bufSize)
		copy(data[:n], c.buf)
	}
	switch {
	case why&intDone != 0:
		p.PID = PID(left >> 29 & 3)
		if !p.In {
			n = size
		}
		return n, nil
	case why&intStall != 0:
		return n, ErrStall
	case !halted && !p.Interrupt:
		return n, ErrTimeout
	case p.Interrupt && (!halted || why&(intNAK|intOverrun|intToggle) != 0):
		return 0, ErrNAK
	}
	return n, ErrBus
}
