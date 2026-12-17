package remote

import (
	"net"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsTransportErrors(t *testing.T) {
	for _, tc := range []struct {
		err    error
		reason string
		closed bool
	}{
		{windows.WSAECONNREFUSED, "connection_refused", false},
		{windows.WSAECONNRESET, "connection_reset", false},
		{windows.ERROR_BROKEN_PIPE, "connection_reset", true},
		{windows.ERROR_NO_DATA, "connection_reset", true},
		{windows.ERROR_ACCESS_DENIED, "", false},
	} {
		err := &net.OpError{Op: "write", Net: "tcp", Err: &os.SyscallError{Syscall: "write", Err: tc.err}}
		if got := networkReason(err); got != tc.reason {
			t.Errorf("%v: networkReason = %q, want %q", tc.err, got, tc.reason)
		}
		if got := ClosedStdio(err); got != tc.closed {
			t.Errorf("%v: ClosedStdio = %t, want %t", tc.err, got, tc.closed)
		}
	}
}

const (
	connectionRefusedFixture = windows.WSAECONNREFUSED
	connectionResetFixture   = windows.WSAECONNRESET
	pipeClosedFixture        = windows.ERROR_BROKEN_PIPE
)
