//go:build esp32s3

package qspi

import (
	"device"
	"device/esp"
	"errors"
	"machine"
	"runtime"
	"runtime/interrupt"
	"runtime/volatile"
	"time"
	"unsafe"
)

var (
	ErrTimeout = errors.New("qspi: the picture was not sent in time")
	ErrCopy    = errors.New("qspi: the DMA did not copy")
)

// Config is where the display is connected.
type Config struct {
	CS, SCK        machine.Pin
	D0, D1, D2, D3 machine.Pin
	Frequency      uint32 // in Hz; 80 MHz divided by a whole number
}

// Bus is the link to the display. Each transfer starts with an opcode and a
// command on D0 alone; pixels follow on all four lines.
type Bus struct {
	cs machine.Pin
	w  [4 + 32]byte
}

// Outputs of the GPIO matrix (gpio_sig_map.h). D0 is TinyGo's SDO.
const (
	signalQ  = 102 // D1
	signalHD = 104 // D3
	signalWP = 105 // D2
)

const (
	opCommand = 0x02
	opPixels  = 0x32
)

// The DMA channel. TinyGo's I2S uses channel 0, and its Wi-Fi driver takes
// from the low ones too. Channel 3 is for copies.
var (
	outConf0   = &esp.DMA.OUT_CONF0_CH4
	outLink    = &esp.DMA.OUT_LINK_CH4
	outPeriSel = &esp.DMA.OUT_PERI_SEL_CH4
)

const (
	confReset     = 1 << 0
	confEOFMode   = 1 << 3
	confDescBurst = 1 << 4
	confDataBurst = 1 << 5

	linkStart = 1 << 21
	linkAddr  = 1<<20 - 1 // the DMA adds the rest of the internal memory's address

	periSPI2 = 0
)

// One of the buffers goes out while the other one is filled.
var (
	buffers [2][chunk / 2]uint32
	lists   [2][chunk*2/maxItem + 1]descriptor
	filled  [2]int // bytes in each buffer; 0 for none

	// The picture that is on its way. The interrupt handler owns these while
	// sending is 1.
	rest    []uint16 // not in a buffer yet
	sending uint32
	csPin   machine.Pin
)

// cpuInterrupt is a free CPU interrupt of level 1. TinyGo's drivers use 1, 2,
// 5, 8, 9, 10 and 18, and its Wi-Fi 12, 13 and 17.
const cpuInterrupt = 4

// Open sets up the SPI and the DMA.
func Open(cfg Config) (*Bus, error) {
	cfg.CS.Configure(machine.PinConfig{Mode: machine.PinOutput})
	cfg.CS.High()
	// The clock must rest low. Espressif and Waveshare set mode 3, but the
	// AXS15231B on the ESP32-S3-Touch-LCD-3.5B showed no pictures with a clock
	// that rests high.
	err := machine.SPI0.Configure(machine.SPIConfig{
		Frequency: cfg.Frequency, Mode: machine.Mode0,
		SCK: cfg.SCK, SDO: cfg.D0, SDI: machine.NoPin, CS: machine.NoPin,
	})
	if err != nil {
		return nil, err
	}
	for _, p := range [...]struct {
		pin    machine.Pin
		signal uint32
	}{{cfg.D1, signalQ}, {cfg.D2, signalWP}, {cfg.D3, signalHD}} {
		p.pin.Configure(machine.PinConfig{Mode: machine.PinOutput})
		(*[49]volatile.Register32)(unsafe.Pointer(&esp.GPIO.FUNC0_OUT_SEL_CFG))[p.pin].Set(p.signal)
	}

	if esp.SYSTEM.GetPERIP_CLK_EN1_DMA_CLK_EN() == 0 { // others may use it already
		esp.SYSTEM.SetPERIP_CLK_EN1_DMA_CLK_EN(1)
		esp.SYSTEM.SetPERIP_RST_EN1_DMA_RST(1)
		esp.SYSTEM.SetPERIP_RST_EN1_DMA_RST(0)
	}
	esp.DMA.MISC_CONF.SetBits(esp.DMA_MISC_CONF_CLK_EN)
	outPeriSel.Set(periSPI2)

	csPin = cfg.CS
	esp.INTERRUPT_CORE0.SetSPI_INTR_2_MAP(cpuInterrupt)
	interrupt.New(cpuInterrupt, func(interrupt.Interrupt) { next() }).Enable()
	return &Bus{cs: cfg.CS}, nil
}

// Command sends a command with up to 32 bytes of parameters.
func (b *Bus) Command(cmd byte, params []byte) error {
	if err := b.Wait(); err != nil {
		return err
	}
	b.cs.Low()
	err := b.header(opCommand, cmd, params)
	b.cs.High()
	return err
}

func (b *Bus) header(op, cmd byte, params []byte) error {
	b.w[0], b.w[1], b.w[2], b.w[3] = op, 0, cmd, 0
	return machine.SPI0.Tx(b.w[:4+copy(b.w[4:], params)], nil)
}

// Send sends a command and then the pixels, on all four lines. It returns at
// once; the pixels must not change until Wait returns. There must be some.
func (b *Bus) Send(cmd byte, pix []uint16) error {
	if err := b.Wait(); err != nil {
		return err
	}
	b.cs.Low()
	if err := b.header(opPixels, cmd, nil); err != nil {
		b.cs.High()
		return err
	}
	rest = pix
	fill(0)
	fill(1)
	quad(true)
	esp.SPI2.SetDMA_INT_CLR_TRANS_DONE_INT_CLR(1)
	esp.SPI2.SetDMA_INT_ENA_TRANS_DONE_INT_ENA(1)
	volatile.StoreUint32(&sending, 1)
	start(0)
	return nil
}

// Wait returns when the pixels have been sent. Other goroutines run meanwhile.
func (b *Bus) Wait() error {
	for began := time.Now(); volatile.LoadUint32(&sending) != 0; {
		if time.Since(began) > 200*time.Millisecond {
			state := interrupt.Disable()
			finish()
			interrupt.Restore(state)
			return ErrTimeout
		}
		runtime.Gosched()
	}
	return nil
}

// next runs in the interrupt handler, when a buffer has gone out.
func next() {
	esp.SPI2.SetDMA_INT_CLR_TRANS_DONE_INT_CLR(1)
	if volatile.LoadUint32(&sending) == 0 {
		return
	}
	done := current
	if filled[done^1] == 0 {
		finish()
		return
	}
	start(done ^ 1)
	fill(done)
}

func finish() {
	esp.SPI2.SetDMA_INT_ENA_TRANS_DONE_INT_ENA(0)
	quad(false)
	csPin.High()
	rest = nil
	volatile.StoreUint32(&sending, 0)
}

// fill puts the next pixels in buffer i.
func fill(i int) {
	n := min(len(rest), chunk)
	filled[i] = n * 2
	if n == 0 {
		return
	}
	swapBytes(buffers[i][:], rest[:n])
	rest = rest[n:]
	link(lists[i][:], address(&lists[i][0]), address(&buffers[i][0]), n*2)
}

// quad switches between pixels by DMA on four lines, and what machine.SPI
// needs.
func quad(on bool) {
	spi, yes, no := esp.SPI2, uint32(0), uint32(1)
	if on {
		yes, no = 1, 0
	}
	spi.SetUSER_DOUTDIN(no)
	spi.SetUSER_USR_MISO(no)
	spi.SetUSER_FWRITE_QUAD(yes)
	spi.SetDMA_CONF_DMA_TX_ENA(yes)
}

func address[T any](p *T) uint32 { return uint32(uintptr(unsafe.Pointer(p))) }

var current int // the buffer that goes out

// start sends buffer i. See ESP-IDF's spi_hal_hw_prepare_tx and
// spi_hal_user_start.
func start(i int) {
	current = i
	device.Asm("memw") // the buffer and its list are in memory now
	spi := esp.SPI2
	spi.SetDMA_CONF_DMA_AFIFO_RST(1)
	spi.SetDMA_CONF_DMA_AFIFO_RST(0)
	outConf0.Set(confReset)
	outConf0.Set(confEOFMode | confDescBurst | confDataBurst)
	outLink.Set(address(&lists[i][0])&linkAddr | linkStart)

	spi.SetMS_DLEN_MS_DATA_BITLEN(uint32(filled[i])*8 - 1)
	spi.SetCMD_UPDATE(1)
	for spi.GetCMD_UPDATE() != 0 {
	}
	spi.SetCMD_USR(1)
}
