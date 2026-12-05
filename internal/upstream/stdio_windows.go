package upstream

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/procutil"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func stdioTransport(cmd *exec.Cmd) mcp.Transport {
	return &windowsStdioTransport{command: cmd}
}

type windowsStdioTransport struct{ command *exec.Cmd }

func (t *windowsStdioTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	stdout, err := t.command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stdin, err := t.command.StdinPipe()
	if err != nil {
		_ = stdout.Close()
		return nil, err
	}
	stop, err := procutil.Start(t.command)
	if err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	transport := &mcp.IOTransport{
		Reader: io.NopCloser(stdout), // Wait closes stdout after the MCP server shuts down.
		Writer: &windowsStdioWriter{WriteCloser: stdin, command: t.command, stop: stop},
	}
	return transport.Connect(ctx)
}

type windowsStdioWriter struct {
	io.WriteCloser
	command *exec.Cmd
	stop    func()
}

func (w *windowsStdioWriter) Close() error {
	defer w.stop()
	closeErr := w.WriteCloser.Close()
	waited := make(chan error, 1)
	go func() { waited <- w.command.Wait() }()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case err := <-waited:
		return errors.Join(closeErr, err)
	case <-timer.C:
		w.stop()
		return errors.Join(closeErr, <-waited)
	}
}
