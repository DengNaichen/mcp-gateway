package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"unicode/utf16"

	"github.com/erikgeiser/coninput"
	"golang.org/x/sys/windows"
)

func (c *command) readConsoleSecret(file *os.File, prompt string) (string, error) {
	ctx, stop := signal.NotifyContext(c.ctx, os.Interrupt)
	defer stop()
	handle := windows.Handle(file.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return "", err
	}
	// Read console input events without echo or line buffering. Disable
	// processed input so Ctrl+C can cancel without ending the process first.
	if err := windows.SetConsoleMode(handle, mode&^(windows.ENABLE_ECHO_INPUT|windows.ENABLE_LINE_INPUT|windows.ENABLE_PROCESSED_INPUT|windows.ENABLE_VIRTUAL_TERMINAL_INPUT)); err != nil {
		return "", err
	}
	defer func() { _ = windows.SetConsoleMode(handle, mode); _, _ = fmt.Fprintln(c.errOut) }()
	if _, err := fmt.Fprint(c.errOut, prompt); err != nil {
		return "", err
	}
	return readSecretKeys(ctx, func() (coninput.KeyEventRecord, error) {
		// A console input handle is signaled when it has events. Use a bounded
		// wait to honor context cancellation without leaving a blocked reader.
		status, err := windows.WaitForSingleObject(handle, 50)
		if err != nil || status == uint32(windows.WAIT_TIMEOUT) {
			return coninput.KeyEventRecord{}, err
		}
		var events [1]coninput.InputRecord
		n, err := coninput.ReadConsoleInput(handle, events[:])
		if n == 0 || err != nil {
			return coninput.KeyEventRecord{}, err
		}
		key, _ := events[0].Unwrap().(coninput.KeyEventRecord)
		return key, nil
	})
}

func readSecretKeys(ctx context.Context, next func() (coninput.KeyEventRecord, error)) (string, error) {
	var line []uint16
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		key, err := next()
		if errors.Is(err, io.EOF) {
			return string(utf16.Decode(line)), io.EOF
		}
		if err != nil {
			return "", err
		}
		if !key.KeyDown {
			continue
		}
		switch key.Char {
		case '\r', '\n':
			return string(utf16.Decode(line)), nil
		case '\x03': // Ctrl+C
			return "", context.Canceled
		case '\x04', '\x1a': // Ctrl+D, Ctrl+Z
			return string(utf16.Decode(line)), io.EOF
		case '\b':
			for range key.RepeatCount {
				if len(line) == 0 {
					break
				}
				last := line[len(line)-1]
				line = line[:len(line)-1]
				if last >= 0xdc00 && last <= 0xdfff && len(line) > 0 && line[len(line)-1] >= 0xd800 && line[len(line)-1] <= 0xdbff {
					line = line[:len(line)-1]
				}
			}
		default:
			if key.Char >= ' ' && key.Char != '\x7f' {
				for range key.RepeatCount {
					line = append(line, uint16(key.Char)) //nolint:gosec // Console key Char originates from a UTF-16 code unit.
				}
			}
		}
	}
}
