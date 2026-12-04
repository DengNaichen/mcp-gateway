//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package tui

import (
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// themeQueryTimeout is a hard bound on the OSC 11 background query.
// Terminals that answer do so within a few milliseconds even over SSH; tmux
// without passthrough and many multiplexers never answer, and must not
// stall startup.
const themeQueryTimeout = 80 * time.Millisecond

// detectDarkBackground asks the terminal for its background color (OSC 11)
// followed by a primary device attributes request (DA1) that every terminal
// answers, so a terminal that ignores OSC 11 ends the wait early. The whole
// exchange, the query write included, is bounded by themeQueryTimeout: the
// terminal is opened non-blocking, so a stalled terminal cannot hold the
// write. The caller handles SIGINT/SIGTERM before this runs, so the termios
// restore below always happens.
func detectDarkBackground(*os.File) bool {
	if t := os.Getenv("TERM"); strings.HasPrefix(t, "screen") || strings.HasPrefix(t, "tmux") || t == "dumb" {
		return true
	}
	deadline := time.Now().Add(themeQueryTimeout)
	fd, err := unix.Open("/dev/tty", unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return true
	}
	defer func() { _ = unix.Close(fd) }()
	old, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return true
	}
	raw := *old
	raw.Lflag &^= unix.ECHO | unix.ICANON
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 0, 0
	if err := unix.IoctlSetTermios(fd, ioctlSetTermios, &raw); err != nil {
		return true
	}
	defer func() { _ = unix.IoctlSetTermios(fd, ioctlSetTermios, old) }()
	if !writeAll(fd, []byte("\x1b]11;?\x07\x1b[c"), deadline) {
		return true
	}
	if dark, ok := parseBackgroundReply(readReply(fd, deadline)); ok {
		return dark
	}
	return true
}

// writeAll writes b to the non-blocking fd, waiting for room no later than
// deadline.
func writeAll(fd int, b []byte, deadline time.Time) bool {
	for len(b) > 0 {
		n, err := unix.Write(fd, b)
		if n > 0 {
			b = b[n:]
		}
		switch {
		case err == nil || err == unix.EINTR:
			continue
		case err != unix.EAGAIN:
			return false
		}
		left := time.Until(deadline)
		if left <= 0 {
			return false
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}} //nolint:gosec // fd from unix.Open
		if _, err := unix.Poll(fds, int(left/time.Millisecond)+1); err != nil && err != unix.EINTR {
			return false
		}
	}
	return true
}

func readReply(fd int, deadline time.Time) string {
	var buf []byte
	tmp := make([]byte, 256)
	for !replyComplete(buf) {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // fd from os.File
		n, err := unix.Poll(fds, int(left/time.Millisecond)+1)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n <= 0 {
			break
		}
		r, err := unix.Read(fd, tmp)
		if r > 0 {
			buf = append(buf, tmp[:r]...)
		}
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil || r <= 0 {
			break
		}
	}
	return string(buf)
}

// replyComplete reports whether the DA1 answer (ESC [ ? … c) has arrived;
// terminals answer in order, so OSC 11 has been answered or ignored by then.
func replyComplete(buf []byte) bool {
	s := string(buf)
	i := strings.Index(s, "\x1b[?")
	return i >= 0 && strings.IndexByte(s[i:], 'c') > 0
}
