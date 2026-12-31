//go:build esp32s3

package usb

import (
	"device/esp"
	"machine"
	"runtime/volatile"
	"time"
	"unsafe"
)

const (
	dwc2Base = uintptr(0x6008_0000)

	usbConfig   = 1 << 6 // the full-speed PHY
	clockSelect = 1      // 48 MHz
)

// startPHY takes the PHY away from the USB serial port and sets it up for a
// host, as ESP-IDF's usb_phy.c does.
func startPHY() {
	esp.USB_DEVICE.SetCONF0_DP_PULLUP(0) // the PC sees that the serial port is gone
	esp.USB_DEVICE.SetCONF0_PAD_PULL_OVERRIDE(1)
	time.Sleep(20 * time.Millisecond)

	esp.SYSTEM.SetPERIP_CLK_EN0_USB_CLK_EN(1)
	esp.SYSTEM.SetPERIP_RST_EN0_USB_RST(1)
	esp.SYSTEM.SetPERIP_RST_EN0_USB_RST(0)
	esp.RTC_CNTL.SetUSB_CONF_SW_HW_USB_PHY_SEL(1)
	esp.RTC_CNTL.SetUSB_CONF_SW_USB_PHY_SEL(1)
	w := esp.USB_WRAP
	w.SetOTG_CONF_CLK_EN(1)
	w.SetOTG_CONF_AHB_CLK_FORCE_ON(1)
	w.SetOTG_CONF_PHY_CLK_FORCE_ON(1)
	w.SetOTG_CONF_PHY_SEL(0)
	w.SetOTG_CONF_USB_PAD_ENABLE(1)
	// A host pulls both lines down.
	w.SetOTG_CONF_DP_PULLUP(0)
	w.SetOTG_CONF_DM_PULLUP(0)
	w.SetOTG_CONF_DP_PULLDOWN(1)
	w.SetOTG_CONF_DM_PULLDOWN(1)
	w.SetOTG_CONF_PAD_PULL_OVERRIDE(1)

	// The signals of a plug's fifth pin and of the 5 V: this side is the host.
	const low, high = 0x3C, 0x38
	for signal, level := range map[uintptr]uint32{58: low, 59: high, 60: low, 61: high} {
		in := (*volatile.Register32)(unsafe.Pointer(uintptr(unsafe.Pointer(&esp.GPIO.FUNC0_IN_SEL_CFG)) + 4*signal))
		in.Set(esp.GPIO_FUNC_IN_SEL_CFG_SEL | level<<esp.GPIO_FUNC_IN_SEL_CFG_IN_SEL_Pos)
	}
	// The strongest drive for D- and D+.
	for _, pin := range []machine.Pin{19, 20} {
		mux := (*volatile.Register32)(unsafe.Pointer(uintptr(unsafe.Pointer(&esp.IO_MUX.GPIO0)) + 4*uintptr(pin)))
		mux.ReplaceBits(3, 3, esp.IO_MUX_GPIO_FUN_DRV_Pos)
	}
}

// clockFor: at low speed the PHY divides its clock by 8.
func clockFor(s Speed) (sel, frame uint32) {
	if s == Low {
		return 2, 6_000
	}
	return 1, 48_000
}

// The chip has no cache in front of its own memory.
func beforeOut(start, size uintptr) {}
func beforeIn(start, size uintptr)  {}
func afterIn(start, size uintptr)   {}
