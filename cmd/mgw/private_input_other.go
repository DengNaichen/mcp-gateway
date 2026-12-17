//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

func (c *command) readConsoleSecret(file *os.File, prompt string) (string, error) {
	ctx, stop := signal.NotifyContext(c.ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	stty := func(arg string) ([]byte, error) {
		cmd := exec.Command("stty", arg)
		cmd.Stdin = file
		return cmd.Output()
	} // #nosec G204 -- terminal mode from stty -g
	saved, err := stty("-g")
	if err != nil {
		return "", errors.New("cannot inspect terminal input")
	}
	if _, err := stty("-echo"); err != nil {
		return "", errors.New("cannot mask terminal input")
	}
	defer func() { _, _ = stty(strings.TrimSpace(string(saved))); _, _ = fmt.Fprintln(c.errOut) }()
	if _, err := fmt.Fprint(c.errOut, prompt); err != nil {
		return "", err
	}
	line := exec.CommandContext(ctx, "head", "-n", "1")
	line.Stdin = file
	raw, err := line.Output()
	if err == nil && len(raw) == 0 {
		return "", io.EOF
	}
	return string(raw), err
}
