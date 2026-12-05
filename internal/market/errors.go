package market

import (
	"gatewaylab/core/fault"
)

func invalid(message string) error { return fault.New(fault.Invalid, message, nil) }
