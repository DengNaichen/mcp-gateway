package market

import (
	"github.com/DengNaichen/mcp-gateway/core/fault"
)

func invalid(message string) error { return fault.New(fault.Invalid, message, nil) }
