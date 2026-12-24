//go:build esp32s3

package qspi

import (
	"device"
	"device/esp"
	"runtime"
	"time"
	"unsafe"
)

// Functions in the chip's ROM. The second one's address comes from the
// target's json file.

//export Cache_Invalidate_Addr
func cacheInvalidate(addr, size uint32)

//export rom_Cache_WriteBack_Addr
func cacheWriteBack(addr, size uint32)

// WriteBack moves what the CPU wrote from its cache to the PSRAM.
//
// The chip has a bug if an interrupt handler uses the same memory meanwhile
// (ESP-IDF's esp_rom_cache_writeback_esp32s3.S). The only one that uses PSRAM
// is this package's, and it reads a picture that nobody writes to.
func WriteBack(pix []uint16) {
	addr, size := lines(pix)
	cacheWriteBack(addr, size)
}

// lines is the memory of the cache lines that pix touches.
func lines(pix []uint16) (addr, size uint32) {
	const line = 32
	from := address(&pix[0])
	to := (from + uint32(len(pix))*2 + line - 1) &^ (line - 1)
	from &^= line - 1
	return from, to - from
}

const (
	inMemTrans  = 1 << 4
	inDescBurst = 1 << 2
	inDataBurst = 1 << 3
	inLinkStart = 1 << 22

	inDone      = 1 << 1
	inDescError = 1 << 3
	inDescEmpty = 1 << 4

	blockField = 3 << 13 // of CONF1: 2 is for 64 bytes
	block64    = 2 << 13
)

var copyOut, copyIn [copyItems]descriptor

// CopyBlock copies within the PSRAM by DMA, 2.5 times as fast as the CPU.
// What the CPU wrote to src must have been written back. Both must start at a
// multiple of Block, and have a length that is one. Other goroutines run
// while it waits, but only one may call it at a time.
func CopyBlock(dst, src []uint16) error {
	WriteBack(dst) // or the cache could overwrite the copy later
	for len(src) > 0 {
		n := min(len(src), copyItems*copyItem/2)
		if err := copyBlock(dst[:n], src[:n]); err != nil {
			return err
		}
		dst, src = dst[n:], src[n:]
	}
	return nil
}

func copyBlock(dst, src []uint16) error {
	linkCopy(copyOut[:], address(&copyOut[0]), address(&src[0]), len(src)*2, true)
	linkCopy(copyIn[:], address(&copyIn[0]), address(&dst[0]), len(dst)*2, false)
	device.Asm("memw")

	// Channel 3, both directions. The peripheral can be any one that isn't
	// used.
	d := esp.DMA
	d.IN_CONF0_CH3.Set(confReset)
	d.IN_CONF0_CH3.Set(inDescBurst | inDataBurst | inMemTrans)
	d.OUT_CONF0_CH3.Set(confReset)
	d.OUT_CONF0_CH3.Set(confEOFMode | confDescBurst | confDataBurst)
	d.IN_CONF1_CH3.ReplaceBits(block64, blockField, 0)
	d.OUT_CONF1_CH3.ReplaceBits(block64, blockField, 0)
	d.IN_PERI_SEL_CH3.Set(1)
	d.OUT_PERI_SEL_CH3.Set(1)
	d.IN_INT_CLR_CH3.Set(0x3FF)
	d.IN_LINK_CH3.Set(address(&copyIn[0])&linkAddr | inLinkStart)
	d.OUT_LINK_CH3.Set(address(&copyOut[0])&linkAddr | linkStart)

	for began := time.Now(); ; {
		state := d.IN_INT_RAW_CH3.Get()
		if state&inDone != 0 {
			break
		}
		if state&(inDescError|inDescEmpty) != 0 || time.Since(began) > 100*time.Millisecond {
			return ErrCopy
		}
		runtime.Gosched()
	}
	addr, size := lines(dst)
	cacheInvalidate(addr, size) // the CPU may still have what was there before
	return nil
}

// Aligned tells if CopyBlock can use pix.
func Aligned(pix []uint16) bool {
	return uintptr(unsafe.Pointer(&pix[0]))%Block == 0 && len(pix)*2%Block == 0
}
