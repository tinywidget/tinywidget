//go:build esp32p4

package main

import (
	"device/esp"
	"time"
)

// startPVT lets the hardware adjust the core voltage, as ESP-IDF 5.5.1 does in
// components/esp_hw_support/port/esp32p4/pmu_pvt.c (pvt_auto_dbias_init and
// pvt_func_enable) if ESP_ENABLE_PVT is on. It returns false if the chip's
// eFuses have no calibration for that.
func startPVT() bool {
	sys2 := esp.EFUSE.RD_MAC_SYS_2.Get()
	if blk := (sys2>>11&3)*100 + sys2>>8&7; blk < 2 {
		return false
	}
	c, v, p := esp.HP_SYS_CLKRST, esp.PVT, esp.PMU
	c.SetREF_CLK_CTRL2_REG_REF_160M_CLK_EN(1)
	c.SetSOC_CLK_CTRL1_REG_PVT_SYS_CLK_EN(1)
	v.SetDBIAS_TIMER_TIMER_EN(0)
	time.Sleep(100 * time.Microsecond)
	v.SetDBIAS_CHANNEL_SEL0_DBIAS_CHANNEL0_SEL(49)
	v.SetDBIAS_CHANNEL_SEL0_DBIAS_CHANNEL1_SEL(53)
	v.SetDBIAS_CHANNEL0_SEL_DBIAS_CHANNEL0_CFG(0x13e80)
	v.SetDBIAS_CHANNEL1_SEL_DBIAS_CHANNEL1_CFG(0x13e80)
	v.SetDBIAS_CHANNEL2_SEL_DBIAS_CHANNEL2_CFG(0x10000)

	// What the low-power part gets more or less than the core.
	gap := int32(esp.EFUSE.RD_MAC_SYS_5.Get() >> 5 & 0x1f)
	if gap >= 16 {
		gap = 16 - gap
	}
	gap -= 8
	offset := uint32(gap) << 11
	if gap < 0 {
		offset = 1<<16 | uint32(-gap&0xf)<<11
	}
	v.SetDBIAS_CMD0(0x24 | offset)
	v.SetDBIAS_CMD1(0x5 | offset)
	v.SetDBIAS_CMD2(0x427 | offset)
	p.SetHP_ACTIVE_HP_REGULATOR0_DIG_DBIAS_INIT(1)
	v.SetDBIAS_TIMER_TIMER_TARGET(0x7d00)

	c.SetPERI_CLK_CTRL24_REG_PVT_CLK_DIV_NUM(1)
	c.SetPERI_CLK_CTRL25_REG_PVT_PERI_GROUP_CLK_DIV_NUM(1)
	c.SetPERI_CLK_CTRL24_REG_PVT_CLK_EN(1)
	c.SetPERI_CLK_CTRL25_REG_PVT_PERI_GROUP1_CLK_EN(1)
	c.SetPERI_CLK_CTRL25_REG_PVT_PERI_GROUP2_CLK_EN(1)
	c.SetPERI_CLK_CTRL25_REG_PVT_PERI_GROUP3_CLK_EN(1)
	c.SetPERI_CLK_CTRL25_REG_PVT_PERI_GROUP4_CLK_EN(1)
	v.SetCLK_CFG_MONITOR_CLK_PVT_EN(1)
	time.Sleep(100 * time.Microsecond)
	v.SetCOMB_PD_SITE3_UNIT0_VT1_CONF2_MONITOR_EDG_MOD_VT1_PD_SITE3_UNIT0(1)
	v.SetCOMB_PD_SITE3_UNIT0_VT1_CONF1_DELAY_LIMIT_VT1_PD_SITE3_UNIT0(164) // above: voltage too high
	v.SetCOMB_PD_SITE3_UNIT1_VT1_CONF1_DELAY_LIMIT_VT1_PD_SITE3_UNIT1(157) // below: too low

	v.SetCOMB_PD_SITE3_UNIT0_VT1_CONF1_MONITOR_EN_VT1_PD_SITE3_UNIT0(1)
	time.Sleep(time.Millisecond)
	p.SetHP_ACTIVE_HP_REGULATOR0_DIG_REGULATOR0_DBIAS_SEL(0) // from here on it decides
	p.SetHP_ACTIVE_HP_REGULATOR0_DIG_DBIAS_INIT(0)
	v.SetDBIAS_TIMER_TIMER_EN(1)
	time.Sleep(time.Millisecond)
	return true
}

// stopPVT goes back to a fixed voltage: the one it had found.
func stopPVT() {
	p := esp.PMU
	p.SetHP_ACTIVE_BIAS_HP_ACTIVE_DCM_VSET(p.GetHP_ACTIVE_HP_REGULATOR0_HP_DBIAS_VOL())
	p.SetHP_SLEEP_LP_REGULATOR0_HP_SLEEP_LP_REGULATOR_DBIAS(p.GetHP_ACTIVE_HP_REGULATOR0_LP_DBIAS_VOL())
	p.SetHP_ACTIVE_HP_REGULATOR0_DIG_REGULATOR0_DBIAS_SEL(1)
	esp.HP_SYS_CLKRST.SetPERI_CLK_CTRL24_REG_PVT_CLK_EN(0)
}

// voltage returns the settings in force: the fixed one, the loop's, and which
// of them counts.
func voltage() (fixed, loop uint32, auto bool) {
	p := esp.PMU
	return p.GetHP_ACTIVE_BIAS_HP_ACTIVE_DCM_VSET(), p.GetHP_ACTIVE_HP_REGULATOR0_HP_DBIAS_VOL(),
		p.GetHP_ACTIVE_HP_REGULATOR0_DIG_REGULATOR0_DBIAS_SEL() == 0
}
