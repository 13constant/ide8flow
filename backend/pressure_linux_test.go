package backend

import "syscall"

func init() {
	pressureProcess = func() (float64, float64) {
		var r syscall.Rusage
		if syscall.Getrusage(syscall.RUSAGE_SELF, &r) != nil {
			return -1, -1
		}
		return float64(r.Utime.Nano()+r.Stime.Nano()) / 1e9, float64(r.Maxrss) / 1024
	}
}
