//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// openPTY returns a pseudo-terminal pair sized cols×rows.
func openPTY(t *testing.T, cols, rows uint16) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal support: %v", err)
	}
	fd := int(master.Fd()) //nolint:gosec // a file descriptor fits in int
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Skipf("unlock pty: %v", err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Skipf("pty number: %v", err)
	}
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("open pty slave: %v", err)
	}
	_ = unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Col: cols, Row: rows}) //nolint:gosec // fd fits in int
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })
	return master, slave
}

type ptyRun struct {
	mu  sync.Mutex
	out bytes.Buffer
	cmd *exec.Cmd
}

func (p *ptyRun) output() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return bytes.Clone(p.out.Bytes())
}

func (p *ptyRun) waitFor(t *testing.T, want string, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !bytes.Contains(p.output(), []byte(want)) {
		if time.Now().After(deadline) {
			t.Fatalf("no %q within %v; output %q", want, d, p.output())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// startOnPTY runs gatewayctl with args on a fresh terminal.
func startOnPTY(t *testing.T, args ...string) (*ptyRun, *os.File) {
	t.Helper()
	master, slave := openPTY(t, 100, 30)
	raw, _ := json.Marshal(args)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestGatewayctlExecSubprocess$")
	cmd.Env = append(os.Environ(), "GATEWAYCTL_EXEC_TEST_ARGS="+string(raw), "TERM=xterm-256color", "NO_COLOR=", "GATEWAY_TUI_THEME=")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	run := &ptyRun{cmd: cmd}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			run.mu.Lock()
			run.out.Write(buf[:n])
			run.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return run, master
}

func waitExit(t *testing.T, cmd *exec.Cmd, d time.Duration) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(d):
		_ = cmd.Process.Kill()
		t.Fatalf("gatewayctl did not exit within %v", d)
	}
}

// TestNoTerminalQueryAtStartup guards against Bubble Tea's package
// initializer querying the terminal background (termenv's 5 s OSC wait):
// a plain CLI command must not touch the terminal, and the TUI with an
// explicit theme must enter the alternate screen without any query.
func TestNoTerminalQueryAtStartup(t *testing.T) {
	run, _ := startOnPTY(t, "-url", "http://127.0.0.1:1", "list")
	waitExit(t, run.cmd, 3*time.Second)
	if out := run.output(); bytes.Contains(out, []byte("\x1b]11;?")) || bytes.Contains(out, []byte("\x1b[6n")) {
		t.Fatalf("gatewayctl list queried the terminal: %q", out)
	}

	start := time.Now()
	run, master := startOnPTY(t, "-url", "http://127.0.0.1:1", "tui", "-theme", "dark")
	run.waitFor(t, "\x1b[?1049h", 3*time.Second)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("startup took %v", elapsed)
	}
	if out := run.output(); bytes.Contains(out, []byte("\x1b]11;?")) {
		t.Fatalf("explicit theme still queried the terminal: %q", out)
	}
	run.waitFor(t, "Request pulse", 3*time.Second)
	_, _ = master.Write([]byte("q"))
	waitExit(t, run.cmd, 3*time.Second)
	out := run.output()
	if bytes.LastIndex(out, []byte("\x1b[?1049l")) < bytes.Index(out, []byte("\x1b[?1049h")) {
		t.Fatal("q did not leave the alternate screen")
	}
	if bytes.Contains(out, []byte("\x1b[?1000h")) || bytes.Contains(out, []byte("\x1b[?1002h")) {
		t.Fatal("mouse reporting must stay off")
	}
}

func TestTUICtrlCRestoresTerminal(t *testing.T) {
	run, master := startOnPTY(t, "-url", "http://127.0.0.1:1", "tui", "-no-color")
	run.waitFor(t, "Request pulse", 3*time.Second)
	_, _ = master.Write([]byte("2c\x03"))
	waitExit(t, run.cmd, 3*time.Second)
	out := run.output()
	if !bytes.Contains(out, []byte("\x1b[?1049l")) || bytes.LastIndex(out, []byte("\x1b[?25h")) < bytes.LastIndex(out, []byte("\x1b[?25l")) {
		t.Fatalf("ctrl+c left the terminal in the alternate screen or with a hidden cursor: %q", out[max(0, len(out)-200):])
	}
}

// exitedCleanly reports a child that returned from main rather than being
// killed by a signal it did not handle.
func exitedCleanly(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		t.Fatalf("gatewayctl was killed by %v instead of shutting down", ws.Signal())
	}
}

// TestTUISIGTERMRestoresTerminal: SIGTERM after the first frame cancels the
// console through its one signal owner and the terminal is restored; Bubble
// Tea's own handler must not race the exiting event loop.
func TestTUISIGTERMRestoresTerminal(t *testing.T) {
	for i := 0; i < 3; i++ {
		run, _ := startOnPTY(t, "-url", "http://127.0.0.1:1", "tui", "-no-color")
		run.waitFor(t, "Request pulse", 3*time.Second)
		if err := run.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		waitExit(t, run.cmd, 3*time.Second)
		exitedCleanly(t, run.cmd)
		out := run.output()
		if bytes.LastIndex(out, []byte("\x1b[?1049l")) < bytes.LastIndex(out, []byte("\x1b[?1049h")) || bytes.LastIndex(out, []byte("\x1b[?25h")) < bytes.LastIndex(out, []byte("\x1b[?25l")) {
			t.Fatalf("SIGTERM left the alternate screen or a hidden cursor: %q", out[max(0, len(out)-200):])
		}
	}
}

// TestTUISIGINTDuringThemeProbeRestoresTermios: the auto-theme probe turns
// off echo and canonical input; a SIGINT while it waits for the terminal
// must not exit with them still off.
func TestTUISIGINTDuringThemeProbeRestoresTermios(t *testing.T) {
	run, master := startOnPTY(t, "-url", "http://127.0.0.1:1", "tui", "-theme", "auto")
	run.waitFor(t, "\x1b]11;?", 3*time.Second)
	if err := run.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	waitExit(t, run.cmd, 3*time.Second)
	exitedCleanly(t, run.cmd)
	tio, err := unix.IoctlGetTermios(int(master.Fd()), unix.TCGETS) //nolint:gosec // fd fits in int
	if err != nil {
		t.Skipf("read termios: %v", err)
	}
	if tio.Lflag&(unix.ECHO|unix.ICANON) != unix.ECHO|unix.ICANON {
		t.Fatalf("termios left with lflag %#x: echo or canonical input still off", tio.Lflag)
	}
}
