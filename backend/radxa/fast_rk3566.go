//go:build rk3566

package radxa

import "tinygo_rk3566/soc"

// fast makes the CPU fast, but not while the chip is hotter than 85 °C.
func fast() error {
	if err := soc.SetCPU(1104); err != nil {
		return err
	}
	go soc.KeepCool(1104, 85)
	return nil
}
