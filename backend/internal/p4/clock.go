//go:build esp32p4

package p4

import "device/esp"

// slowCPU halves the processor's clock to 180 MHz. The clocks of the memory,
// the buses and the peripherals stay as they are. A second call does no harm.
//
// TEMPORARY, for TinyGo 0.45.0. At its 360 MHz, a JC4880P443C (chip revision
// v1.3) corrupted its internal memory while the display was on and the program
// wrote much to the PSRAM: 32 of every 256 bytes from 0x4FF40000 on got data
// that was on its way through the L2 cache. In a test with alternating clocks
// that came every time at 360 MHz, and never at 180. It began after hours of
// working well, so a short test at 360 MHz proves nothing.
//
// TinyGo sets the core voltage once. ESP-IDF keeps adjusting it
// (ESP_ENABLE_PVT), which may be what is missing. This can go once that has
// been tested at 360 MHz; see "Core clock" in PLAN.md.
func slowCPU() {
	c := esp.HP_SYS_CLKRST
	update := func() {
		c.SetROOT_CLK_CTRL0_REG_SOC_CLK_DIV_UPDATE(1)
		for c.GetROOT_CLK_CTRL0_REG_SOC_CLK_DIV_UPDATE() != 0 {
		}
	}
	// The memory's clock is divided from the processor's. In this order no
	// clock is ever faster than before.
	c.SetROOT_CLK_CTRL0_REG_CPU_CLK_DIV_NUM(2 - 1)
	update()
	c.SetROOT_CLK_CTRL1_REG_MEM_CLK_DIV_NUM(1 - 1)
	update()
}
