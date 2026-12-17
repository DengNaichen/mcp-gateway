package main

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/erikgeiser/coninput"
)

func TestWindowsSecretKeyInput(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []rune
		want string
		err  error
	}{
		{"edit", []rune{'密', 0xd83d, 0xde00, '\b', '钥', '\r'}, "密钥", nil},
		{"interrupt", []rune{'x', '\x03'}, "", context.Canceled},
		{"eof", []rune{'\x1a'}, "", io.EOF},
		{"partial EOF", []rune{'x'}, "x", io.EOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keys := tc.keys
			line, err := readSecretKeys(t.Context(), func() (coninput.KeyEventRecord, error) {
				if len(keys) == 0 {
					return coninput.KeyEventRecord{}, io.EOF
				}
				key := coninput.KeyEventRecord{KeyDown: true, Char: keys[0], RepeatCount: 1}
				keys = keys[1:]
				return key, nil
			})
			if line != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("readSecretKeys = %q, %v", line, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readSecretKeys(ctx, func() (coninput.KeyEventRecord, error) {
		t.Fatal("cancelled input tried to read a key")
		return coninput.KeyEventRecord{}, nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read error = %v", err)
	}
}
