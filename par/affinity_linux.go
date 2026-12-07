package par

import (
	"fmt"
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

// cpuMask is a Linux cpu_set_t for up to 1024 CPUs.
type cpuMask [1024 / 64]uint64

func maskOf(cpus []int) (cpuMask, error) {
	var m cpuMask
	if len(cpus) == 0 {
		return m, fmt.Errorf("par: empty CPU list")
	}
	for _, c := range cpus {
		if c < 0 || c >= len(m)*64 {
			return m, fmt.Errorf("par: CPU %d out of range", c)
		}
		m[c/64] |= 1 << (c % 64)
	}
	return m, nil
}

func setAffinity(tid int, m cpuMask) error {
	_, _, e := syscall.RawSyscall(syscall.SYS_SCHED_SETAFFINITY, uintptr(tid), unsafe.Sizeof(m), uintptr(unsafe.Pointer(&m)))
	if e != 0 {
		return e
	}
	return nil
}

// bindThread binds the calling OS thread (tid 0) to m.
func bindThread(m cpuMask) error { return setAffinity(0, m) }

// bindProcess binds every existing thread of the process to m. Threads the
// Go runtime starts later inherit the mask of an unpinned thread (the runtime
// starts new threads from a thread that is not locked by a goroutine).
func bindProcess(m cpuMask) error {
	ents, err := os.ReadDir("/proc/self/task")
	if err != nil {
		return err
	}
	for _, e := range ents {
		tid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if err := setAffinity(tid, m); err != nil {
			return fmt.Errorf("par: bind thread %d: %w", tid, err)
		}
	}
	return nil
}
