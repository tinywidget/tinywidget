//go:build rk3506

package usb

import (
	"time"
)

// The RK3506's second controller ("OTG1" in its manual), which on the Luckfox
// Lyra Zero W goes to a hub. The clock and PHY settings are the ones that
// Rockchip's Linux uses, as in github.com/tinywidget/tinygo_rk3506.
const (
	dwc2Base = uintptr(0xFF78_0000)

	gate1   = uintptr(0xFF9A_0804)
	gate7   = uintptr(0xFF9A_081C)
	grfPhy1 = uintptr(0xFF28_8070) // bits 0-8: suspend the PHY's port 1
	phyBase = uintptr(0xFF2B_0000)

	usbConfig   = 1<<3 | 5 // the high-speed PHY, 16 bits wide, and the time it takes to answer
	clockSelect = 0        // always its 30 MHz
)

func startPHY() {
	// The upper half of a register says which bits to change, and 0 is on.
	store(gate1, 1<<4<<16)
	store(gate7, 0xF<<8<<16)
	time.Sleep(10 * time.Microsecond)
	store(grfPhy1, 0x1FF<<16)
	change(phyBase+0x41C, 0x3F<<2, 0x27<<2) // 480 MHz output
	change(phyBase+0x430, 1<<2|7<<4, 5<<4)  // receiver off in suspend; signal level
	change(phyBase+0x494, 0xF<<3, 3<<3)
	time.Sleep(2 * time.Millisecond)
}

func clockFor(Speed) (sel, frame uint32) { return clockSelect, 30_000 }

//export a7_dcache_clean
func dcacheClean(start, end uintptr)

//export a7_dcache_discard
func dcacheDiscard(start, end uintptr)

func beforeOut(start, size uintptr) { dcacheClean(start, start+size) }

// The lines must not hold anything that could be written back over what comes.
func beforeIn(start, size uintptr) { dcacheDiscard(start, start+size) }
func afterIn(start, size uintptr)  { dcacheDiscard(start, start+size) }
