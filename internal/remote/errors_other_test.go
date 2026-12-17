//go:build !windows

package remote

import "syscall"

const (
	connectionRefusedFixture = syscall.ECONNREFUSED
	connectionResetFixture   = syscall.ECONNRESET
	pipeClosedFixture        = syscall.EPIPE
)
