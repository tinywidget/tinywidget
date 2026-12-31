//go:build meter && tinygo.riscv32

package meter

import "device/riscv"

var (
	now   Kind
	since uint32
	spent [Kinds]uint64
)

// Enter says that work of kind k begins. Pass what it returns to Leave.
func Enter(k Kind) Kind {
	before := now
	Leave(k)
	return before
}

// Leave says that the work has ended.
func Leave(before Kind) {
	t := clock()
	spent[now] += uint64(t - since)
	since, now = t, before
}

// Reset starts counting afresh.
func Reset() {
	spent = [Kinds]uint64{}
	since = clock()
}

// Cycles is how many clock cycles went into work of kind k since Reset, without
// other kinds of work inside it.
func Cycles(k Kind) uint64 { return spent[k] }

func clock() uint32 { return uint32(riscv.AsmFull("csrr {}, mcycle", nil)) }
