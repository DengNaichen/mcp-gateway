// Package ingest provides stateless helpers for hosts that own upstream access policy.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/input"
)

// FetchDocument uses the host client for DNS, egress and redirect policy.
func FetchDocument(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	if client == nil || limit <= 0 || limit == math.MaxInt64 {
		return nil, errors.New("document client and positive size limit required")
	}
	if err := registry.ValidateURL(url); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("document request: HTTP %d", resp.StatusCode)
	}
	return input.ReadBounded(resp.Body, limit)
}

// CheckHTTPConnectivity sends HEAD using the supplied headers and caller deadline.
// Redirects are returned to the caller to avoid forwarding credentials.
func CheckHTTPConnectivity(ctx context.Context, transport http.RoundTripper, url string, headers http.Header) (int, error) {
	if transport == nil {
		return 0, errors.New("connectivity transport required")
	}
	if err := registry.ValidateURL(url); err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header = headers.Clone()
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode, nil
}
