//go:build rp2350

// Package piospi sends to an SPI display on any two pins of an RP2350, with
// one of its programmable I/O blocks (PIO0, state machine 0, which it takes
// for itself). DMA channel 11 feeds that with pixels, straight from memory.
package piospi

import (
	"device/rp"
	"errors"
	"machine"
	"runtime"
	"runtime/volatile"
	"unsafe"
)

// Bus sends in SPI mode 0. The display has to be selected already.
type Bus struct{ scl, sda machine.Pin }

const (
	txStall = 1 << 24 // in FDEBUG: state machine 0 has run out of data
	dmaErrs = rp.DMA_CH0_CTRL_TRIG_AHB_ERROR | rp.DMA_CH0_CTRL_TRIG_READ_ERROR | rp.DMA_CH0_CTRL_TRIG_WRITE_ERROR
)

var errDMA = errors.New("piospi: DMA bus error")

// Open sets the bus up, at the highest clock that isn't over hz.
func Open(scl, sda machine.Pin, hz uint32) *Bus {
	b := &Bus{scl, sda}
	b.scl.Low()
	b.scl.Configure(machine.PinConfig{Mode: machine.PinOutput})
	b.sda.Configure(machine.PinConfig{Mode: machine.PinOutput})

	rp.RESETS.RESET.SetBits(rp.RESETS_RESET_PIO0)
	rp.RESETS.RESET.ClearBits(rp.RESETS_RESET_PIO0)
	for !rp.RESETS.RESET_DONE.HasBits(rp.RESETS_RESET_PIO0) {
	}
	p := rp.PIO0
	// Two instructions for each bit:
	p.INSTR_MEM0.Set(0x6001) // out pins, 1  side 0
	p.INSTR_MEM1.Set(0xB042) // nop          side 1
	div := (machine.CPUFrequency() + 2*hz - 1) / (2 * hz)
	p.SM0_CLKDIV.Set(div << 16)
	p.SM0_EXECCTRL.Set(1 << 12) // wrap from the second to the first
	// Take 16 bits at a time, highest first. Writes of 16 bits appear in both
	// halves of the register, so the upper half is the pixel.
	p.SM0_SHIFTCTRL.Set(1<<30 | 16<<25 | 1<<17)
	for _, pin := range [...]machine.Pin{scl, sda} { // make both outputs
		p.SM0_PINCTRL.Set(1<<26 | uint32(pin)<<5)
		p.SM0_INSTR.Set(0xE081) // set pindirs, 1
	}
	p.SM0_PINCTRL.Set(1<<29 | 1<<20 | uint32(scl)<<10 | uint32(sda))
	p.SM0_INSTR.Set(0) // jmp 0
	p.CTRL.Set(1)
	return b
}

const (
	funcSIO  = 5 // the program moves the pin
	funcPIO0 = 6
)

// connect says what moves the two pins. Pin.Configure can't be used for that:
// it lets go of the pin for a moment, and a pull-up on the clock then makes
// that one bit too many.
func (b *Bus) connect(function uint32) {
	for _, pin := range [...]machine.Pin{b.sda, b.scl} {
		ctrl := (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&rp.IO_BANK0.GPIO0_CTRL), 8*uintptr(pin)))
		ctrl.Set(function)
	}
}

// Write sends bytes. It moves the pins itself, which is quick enough for
// commands.
func (b *Bus) Write(data []byte) error {
	for _, v := range data {
		for range 8 {
			b.sda.Set(v&0x80 != 0)
			b.scl.High()
			v <<= 1
			b.scl.Low()
		}
	}
	return nil
}

// WritePixels sends pixels, high byte first, and returns when they are out.
func (b *Bus) WritePixels(pix []uint16) error {
	if len(pix) == 0 {
		return nil
	}
	b.connect(funcPIO0)
	d := rp.DMA
	d.CH11_READ_ADDR.Set(uint32(uintptr(unsafe.Pointer(&pix[0]))))
	d.CH11_WRITE_ADDR.Set(uint32(uintptr(unsafe.Pointer(&rp.PIO0.TXF0))))
	d.CH11_TRANS_COUNT.Set(uint32(len(pix)))
	d.CH11_CTRL_TRIG.Set(rp.DMA_CH0_CTRL_TRIG_INCR_READ |
		rp.DMA_CH0_CTRL_TRIG_DATA_SIZE_SIZE_HALFWORD<<rp.DMA_CH0_CTRL_TRIG_DATA_SIZE_Pos |
		rp.DMA_CH0_CTRL_TRIG_TREQ_SEL_PIO0_TX0<<rp.DMA_CH0_CTRL_TRIG_TREQ_SEL_Pos |
		11<<rp.DMA_CH0_CTRL_TRIG_CHAIN_TO_Pos | // itself, so none
		dmaErrs | // clears old ones
		rp.DMA_CH0_CTRL_TRIG_EN)
	for d.CH11_CTRL_TRIG.HasBits(rp.DMA_CH0_CTRL_TRIG_BUSY) {
	}
	failed := d.CH11_CTRL_TRIG.HasBits(dmaErrs)
	runtime.KeepAlive(pix)
	// What is still on its way is out once the state machine waits for more.
	for rp.PIO0.FSTAT.Get()>>24&1 == 0 { // the queue isn't empty
	}
	rp.PIO0.FDEBUG.Set(txStall) // clears it
	for !rp.PIO0.FDEBUG.HasBits(txStall) {
	}

	b.connect(funcSIO)
	if failed {
		return errDMA
	}
	return nil
}
