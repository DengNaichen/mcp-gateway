//go:build !windows

package main

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func currentParentProcessName() string {
	ppid := os.Getppid()
	if ppid <= 1 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "comm=", "-p", strconv.Itoa(ppid)).Output() //nolint:gosec // G204: fixed ps binary with numeric parent PID
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
