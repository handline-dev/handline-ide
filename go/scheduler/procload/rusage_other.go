//go:build !darwin && !linux

package procload

func cpuTimes(int) (own, reaped float64, ok, gone bool) { return 0, 0, false, false }
