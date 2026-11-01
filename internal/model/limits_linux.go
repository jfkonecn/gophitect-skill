//go:build linux

package model

import "syscall"

// The hard address-space limit contains allocations during parsing as well as execution.
// Go's initial virtual mapping fits below 2 GiB on supported Linux amd64 builds.
func limitWorker() error {
	for resource, limit := range map[int]uint64{syscall.RLIMIT_AS: 2 << 30, syscall.RLIMIT_CPU: 1, syscall.RLIMIT_CORE: 0, syscall.RLIMIT_NOFILE: 16} {
		if e := syscall.Setrlimit(resource, &syscall.Rlimit{Cur: limit, Max: limit}); e != nil {
			return e
		}
	}
	return nil
}
