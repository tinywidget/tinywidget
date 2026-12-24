//go:build esp32p4

package dsi

import (
	"device/riscv"
	"machine"
	"runtime/volatile"
	"unsafe"
)

// The interrupt handler has to start each frame within the 3 ms between two of
// them. Something that keeps interrupts off for longer, such as erasing flash,
// spoils a frame, which shows as a flash. A chain of items makes the DMA send
// many frames without the handler.

// holdFrames is how many frames a chain has: half a second.
const holdFrames = 30

var (
	chainStore  [(holdFrames + 1) * 64]byte
	chainWanted bool // the handler should start the chain next
)

// chainAddr is where item i is. Like lliStore, it has to be aligned.
func chainAddr(i int) uintptr {
	return (uintptr(unsafe.Pointer(&chainStore[0]))+63)&^63 + uintptr(i)*64
}

func chainItem(i int) *[16]volatile.Register32 {
	return (*[16]volatile.Register32)(unsafe.Pointer(chainAddr(i) + sramUncached))
}

// Hold calls f while the display goes on showing the present framebuffer
// without the CPU, for up to half a second. So f may turn interrupts off for
// long. It must not call Show or WaitFrame.
func (v *Video) Hold(f func()) {
	machine.CacheWriteBack(chainAddr(0), holdFrames*64)
	machine.CacheInvalidateL1(chainAddr(0), holdFrames*64)
	one := (*[16]volatile.Register32)(unsafe.Pointer(lliAddr + sramUncached))
	for i := range holdFrames {
		item := chainItem(i)
		for w := range 9 {
			item[w].Set(one[w].Get())
		}
		for w := 10; w < 16; w++ {
			item[w].Set(0)
		}
		if i < holdFrames-1 {
			item[6].Set(uint32(chainAddr(i+1)) | llpMasterMem)
			item[9].Set(dmaCtlHi(true) &^ lliLast)
		} else {
			item[9].Set(dmaCtlHi(true))
		}
	}
	riscv.Asm("fence")
	volatile.StoreUint8((*uint8)(unsafe.Pointer(&chainWanted)), 1)
	WaitFrame()
	f()
	// End it with the frame that is going out, or the one after.
	for i := range holdFrames {
		chainItem(i)[9].Set(dmaCtlHi(true))
	}
	riscv.Asm("fence")
	WaitFrame()
}
