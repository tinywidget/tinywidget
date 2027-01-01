//go:build !(meter && tinygo.riscv32)

package meter

// Enter says that work of kind k begins. Pass what it returns to Leave.
func Enter(k Kind) Kind { return 0 }

// Leave says that the work has ended.
func Leave(before Kind) {}

// Reset starts counting afresh.
func Reset() {}

// Cycles is how many clock cycles went into work of kind k since Reset, without
// other kinds of work inside it.
func Cycles(k Kind) uint64 { return 0 }
