package main

import (
	"log/slog"
	"os"

	"gatewaylab/cmd/gateway-desktop/internal/desktop"
)

func main() {
	if err := desktop.Run(); err != nil {
		slog.Error("gateway desktop stopped", "error", err)
		os.Exit(1)
	}
}
