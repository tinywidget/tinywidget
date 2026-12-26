//go:build esp32

package s3248s035c

import (
	"device/esp"
	"machine"
	"runtime/volatile"
	"unsafe"
)

// bus sends to the display with the SPI hardware's own 64 bytes of memory.
type bus struct{ spi *machine.SPI }

func (b bus) Write(data []byte) error { return b.spi.Tx(data, nil) }

// direct connects clock and data straight to the SPI hardware. The way through
// the GPIO matrix, which machine.SPI uses, is not meant for 80 MHz.
func direct() {
	const hspi = 1 // the function of GPIO13 and GPIO14
	esp.IO_MUX.SetGPIO13_MCU_SEL(hspi)
	esp.IO_MUX.SetGPIO14_MCU_SEL(hspi)
}

// WritePixels works out the next 32 pixels while the last ones are leaving,
// and puts them in the hardware's memory after that, as it has only one.
func (b bus) WritePixels(pix []uint16) error {
	hw := b.spi.Bus
	fifo := (*[16]volatile.Register32)(unsafe.Pointer(&hw.W0))
	var words [16]uint32
	for sized := 0; len(pix) > 0; {
		n := min(len(pix), 32)
		for i := 0; i < n; i += 2 {
			w := uint32(pix[i])
			if i+1 < n {
				w |= uint32(pix[i+1]) << 16
			}
			words[i/2] = w>>8&0x00FF00FF | w&0x00FF00FF<<8 // high bytes first
		}
		for hw.CMD.Get() != 0 {
		}
		if n != sized {
			sized = n
			hw.MOSI_DLEN.Set(uint32(n)*16 - 1)
			hw.MISO_DLEN.Set(uint32(n)*16 - 1)
		}
		for i := range (n + 1) / 2 {
			fifo[i].Set(words[i])
		}
		hw.CMD.Set(esp.SPI_CMD_USR)
		pix = pix[n:]
	}
	for hw.CMD.Get() != 0 {
	}
	return nil
}

// touchBus is the I2C bus to the touch chip. In TinyGo 0.45, what a chip
// didn't take stays in the hardware's queue and breaks every transfer after
// that. So this sets up the bus again after an error. The touch chip needs it:
// it picks one of two addresses at each reset, and the other one fails.
type touchBus struct{}

func (touchBus) configure() error {
	return machine.I2C0.Configure(machine.I2CConfig{SDA: sda, SCL: scl, Frequency: 400_000})
}

func (b touchBus) Tx(addr uint16, w, r []byte) error {
	err := machine.I2C0.Tx(addr, w, r)
	if err != nil {
		b.configure()
	}
	return err
}
