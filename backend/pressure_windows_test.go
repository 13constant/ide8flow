package backend

import (
	"syscall"
	"unsafe"
)

// Only the synthetic server process is pinned. Record peak working set
// rather than treating Go's reserved virtual address space as resident RAM.
func init() {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	setAffinity := kernel.NewProc("SetProcessAffinityMask")
	memoryInfo := kernel.NewProc("K32GetProcessMemoryInfo")
	pressurePin = func(cpus int) bool {
		h, err := syscall.GetCurrentProcess()
		if err != nil {
			return false
		}
		mask := uintptr(1)
		if cpus == 2 {
			mask |= 1 << 2
		} // Logical CPUs 0 and 2 on the test machine.
		ok, _, _ := setAffinity.Call(uintptr(h), mask)
		return ok != 0
	}
	pressureProcess = func() (float64, float64) {
		h, err := syscall.GetCurrentProcess()
		if err != nil {
			return -1, -1
		}
		var start, end, k, u syscall.Filetime
		if syscall.GetProcessTimes(h, &start, &end, &k, &u) != nil {
			return -1, -1
		}
		ticks := (uint64(k.HighDateTime)<<32 | uint64(k.LowDateTime)) + (uint64(u.HighDateTime)<<32 | uint64(u.LowDateTime))
		var info struct {
			Size, Faults uint32
			Peak         uintptr
			Rest         [7]uintptr
		}
		info.Size = uint32(unsafe.Sizeof(info))
		peak := -1.0
		if memoryInfo.Find() == nil {
			if ok, _, _ := memoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&info)), uintptr(info.Size)); ok != 0 {
				peak = float64(info.Peak) / (1 << 20)
			}
		}
		return float64(ticks) / 1e7, peak
	}
}
