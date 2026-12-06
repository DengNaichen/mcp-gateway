package upstream

import (
	"errors"
	"fmt"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/fault"
)

func TestImportFailurePreservesExistingFault(t *testing.T) {
	inner := &fault.Error{Kind: fault.Conflict, Code: "conflict", Message: "inner fault"}
	cause := fmt.Errorf("wrapped: %w", inner)
	err := failure("import failed", cause)
	classified, ok := errors.AsType[*fault.Error](err)
	if !ok || classified != inner || !errors.Is(err, ErrUpstream) || errors.Unwrap(err) != cause {
		t.Fatalf("import failure lost the original classification or cause: %v", err)
	}
}
