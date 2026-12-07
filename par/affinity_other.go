//go:build !linux

package par

import "errors"

type cpuMask struct{}

var errUnsupported = errors.New("par: CPU affinity is only supported on Linux")

func maskOf([]int) (cpuMask, error) { return cpuMask{}, errUnsupported }
func bindThread(cpuMask) error      { return errUnsupported }
func bindProcess(cpuMask) error     { return errUnsupported }
