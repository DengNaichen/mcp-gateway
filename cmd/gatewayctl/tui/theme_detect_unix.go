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
// answers, so a terminal that ignores OSC 11 ends the wait early.
func detectDarkBackground(*os.File) bool {
	if t := os.Getenv("TERM"); strings.HasPrefix(t, "screen") || strings.HasPrefix(t, "tmux") || t == "dumb" {
		return true
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return true
	}
	defer func() { _ = tty.Close() }()
	fd := int(tty.Fd()) //nolint:gosec // a file descriptor always fits in int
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
	if _, err := tty.WriteString("\x1b]11;?\x07\x1b[c"); err != nil {
		return true
	}
	if dark, ok := parseBackgroundReply(readReply(fd, themeQueryTimeout)); ok {
		return dark
	}
	return true
}

func readReply(fd int, timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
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
