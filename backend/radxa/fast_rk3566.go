//go:build rk3566

package radxa

import "tinygo_rk3566/soc"

func fast() error { return soc.SetCPU(1104) }
