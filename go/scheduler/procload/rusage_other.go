//go:build !darwin && !linux

package procload

func kernelUsage(int) (own, reaped float64, footprint int64, ok, gone bool) {
	return 0, 0, 0, false, false
}
