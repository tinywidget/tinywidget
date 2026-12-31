//go:build esp32p4

package usb

import (
	"device/esp"
	"machine"
)

const (
	dwc2Base = uintptr(0x5000_0000)
	utmi     = uintptr(0x5009_C000)

	usbConfig   = 1<<3 | 5 // the high-speed PHY, 16 bits wide, and the time it takes to answer
	clockSelect = 0        // always its 30 MHz
)

// startPHY does the same as ESP-IDF's usb_utmi_hal_init.
func startPHY() {
	esp.HP_SYS_CLKRST.SetSOC_CLK_CTRL1_REG_USB_OTG20_SYS_CLK_EN(1)
	r := esp.LP_AON_CLKRST
	r.SetLP_AONCLKRST_HP_USB_CLKRST_CTRL1_LP_AONCLKRST_USB_OTG20_PHYREF_CLK_EN(1)
	r.SetLP_AONCLKRST_HP_USB_CLKRST_CTRL1_LP_AONCLKRST_RST_EN_USB_OTG20(1)
	r.SetLP_AONCLKRST_HP_USB_CLKRST_CTRL1_LP_AONCLKRST_RST_EN_USB_OTG20_PHY(1)
	r.SetLP_AONCLKRST_HP_USB_CLKRST_CTRL1_LP_AONCLKRST_RST_EN_USB_OTG20_PHY(0)
	r.SetLP_AONCLKRST_HP_USB_CLKRST_CTRL1_LP_AONCLKRST_RST_EN_USB_OTG20(0)
	// Without this, it doesn't notice when a device is pulled out.
	esp.HP_SYS.SetUSBOTG20_CTRL_OTG_SUSPENDM(1)
	// For low speed: signals side by side, and keeping the device awake.
	change(utmi+0x18, 0, 1<<0|1<<3)
}

func clockFor(Speed) (sel, frame uint32) { return clockSelect, 30_000 }

func beforeOut(start, size uintptr) { machine.CacheWriteBack(start, size) }

// The lines must not hold anything that could be written back over what comes.
func beforeIn(start, size uintptr) { machine.CacheInvalidate(start, size) }
func afterIn(start, size uintptr)  { machine.CacheInvalidate(start, size) }
