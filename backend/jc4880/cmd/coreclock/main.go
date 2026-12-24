//go:build esp32p4

// coreclock looks for the damage that a JC4880P443C did to its internal memory
// at 360 MHz, and tries what may prevent it. From backend/jc4880:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/coreclock
//
// With the display on, it writes noise to the PSRAM and then counts the words
// of internal memory that hold it, which should be none. The ways to run take
// turns, since the board can work well for hours. If the damage stops the
// program, the numbers up to then are printed after the next reset.
package main

import (
	"device/esp"
	"time"
	"unsafe"

	"github.com/tinywidget/tinywidget/backend/jc4880"
)

const (
	noise = 0x9E3779B1
	words = 1 << 20
	magic = 0xC0FFEE04
)

type result struct{ rounds, bad, hits uint32 }

type state struct {
	magic, mode uint32
	results     [4]result
}

// kept is in the low-power memory, which survives a reset.
var kept = (*state)(unsafe.Pointer(uintptr(0x50108100)))

const (
	usual = 27 // the voltage step that TinyGo sets
	most  = 31 // the highest
)

var modes = [...]struct {
	name string
	cpu  uint32 // divides 360 MHz
	step uint32 // of the voltage; 0 lets the hardware adjust it
}{
	{"360 MHz, usual voltage   ", 1, usual},
	{"360 MHz, adjusted voltage", 1, 0},
	{"360 MHz, highest voltage ", 1, most},
	{"180 MHz, usual voltage   ", 2, usual},
}

func main() {
	time.Sleep(2 * time.Second)
	if kept.magic == magic && kept.mode < uint32(len(modes)) {
		println("before the reset, which came in:", modes[kept.mode].name)
		report()
	}
	*kept = state{magic: magic}
	if _, err := jc4880.Open(); err != nil {
		println(err.Error())
		return
	}
	inverse := uint32(1)
	for range 5 {
		inverse *= 2 - noise*inverse
	}
	sys2 := esp.EFUSE.RD_MAC_SYS_2.Get()
	println("eFuse block version", (sys2>>11&3)*100+sys2>>8&7)
	low := esp.PMU.GetHP_SLEEP_LP_REGULATOR0_HP_SLEEP_LP_REGULATOR_DBIAS()
	round := uint32(0)
	for turn := 1; ; turn++ {
		for i, m := range modes {
			kept.mode = uint32(i)
			clocks(2, 1) // change the voltage at the slow clock
			if m.step > 0 {
				esp.PMU.SetHP_ACTIVE_BIAS_HP_ACTIVE_DCM_VSET(m.step)
				time.Sleep(time.Millisecond)
			} else if !startPVT() {
				println("this chip has no calibration for the adjustment")
				return
			}
			clocks(m.cpu, 2/m.cpu)
			r := &kept.results[i]
			from, to := uint32(99), uint32(0)
			start := time.Now()
			for range 8 {
				round = round%4000 + 1
				n := hunt(inverse, round)
				r.rounds++
				r.hits += n
				if n > 0 {
					r.bad++
				}
				_, v, _ := voltage()
				from, to = min(from, v), max(to, v)
			}
			fixed, _, auto := voltage()
			took := time.Since(start).Milliseconds()
			clocks(2, 1)
			if m.step == 0 {
				stopPVT()
				esp.PMU.SetHP_SLEEP_LP_REGULATOR0_HP_SLEEP_LP_REGULATOR_DBIAS(low)
			}
			esp.PMU.SetHP_ACTIVE_BIAS_HP_ACTIVE_DCM_VSET(usual)
			println(m.name, "ms", took, "auto", auto, "fixed", fixed, "loop", from, "to", to)
		}
		println("turn", turn)
		report()
	}
}

func report() {
	for i, r := range kept.results {
		println("  ", modes[i].name, "rounds", r.rounds, "damaged", r.bad, "words", r.hits)
	}
}

// hunt writes noise to the PSRAM and returns how many words of internal memory
// have it, in pieces of at least four, as a single one can be a coincidence.
// Each round has noise of its own, so that damage counts once.
//
//go:noinline
func hunt(inverse, round uint32) (hits uint32) {
	m := (*[words]uint32)(unsafe.Pointer(uintptr(0x48400000)))
	for i := range uint32(words) {
		m[i] = (round*words + i) * noise
	}
	run, next := uint32(0), uint32(0)
	for at := uintptr(0x4FF40000); at < 0x4FF80000; at += 4 {
		i := *(*uint32)(unsafe.Pointer(at)) * inverse
		if i/words != round {
			run = 0
			continue
		}
		if i != next {
			run = 0
		}
		run++
		next = i + 1
		switch {
		case run == 4:
			hits += 4
		case run > 4:
			hits++
		}
	}
	return hits
}

// clocks divides the 360 MHz for the processor, and that for the memory.
func clocks(cpu, mem uint32) {
	c := esp.HP_SYS_CLKRST
	update := func() {
		c.SetROOT_CLK_CTRL0_REG_SOC_CLK_DIV_UPDATE(1)
		for c.GetROOT_CLK_CTRL0_REG_SOC_CLK_DIV_UPDATE() != 0 {
		}
	}
	c.SetROOT_CLK_CTRL1_REG_MEM_CLK_DIV_NUM(4 - 1) // slow in between
	update()
	c.SetROOT_CLK_CTRL0_REG_CPU_CLK_DIV_NUM(cpu - 1)
	update()
	c.SetROOT_CLK_CTRL1_REG_MEM_CLK_DIV_NUM(mem - 1)
	update()
}
