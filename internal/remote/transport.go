package remote

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/oauth2"
)

var sharedTransport = func() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 15 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = 8 * time.Second
	tr.IdleConnTimeout = 45 * time.Second
	tr.MaxIdleConnsPerHost = 8
	tr.HTTP2 = &http.HTTP2Config{SendPingTimeout: 10 * time.Second, PingTimeout: 4 * time.Second, WriteByteTimeout: 5 * time.Second}
	return tr
}()

// Select a fresh connection for writes the standard HTTP transport considers
// replayable. Preserve the host's proxy, TLS configuration and bearer wrapper.
func transportFor(base http.RoundTripper, fresh bool) (http.RoundTripper, bool) {
	switch tr := base.(type) {
	case nil:
		return transportFor(sharedTransport, fresh)
	case *http.Transport:
		if !fresh {
			return tr, true
		}
		clone := tr.Clone()
		clone.DisableKeepAlives = true
		return clone, true
	case *oauth2.Transport:
		underlying, known := transportFor(tr.Base, fresh)
		return &oauth2.Transport{Base: underlying, Source: tr.Source}, known
	default:
		return base, false
	}
}

func replayable(req *http.Request) bool {
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	}
	return hasHeader(req.Header, "Idempotency-Key") || hasHeader(req.Header, "X-Idempotency-Key")
}
func hasHeader(h http.Header, name string) bool { _, ok := h[http.CanonicalHeaderKey(name)]; return ok }
func networkReason(err error) string {
	if err == nil {
		return ""
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return ""
	}
	if e, ok := errors.AsType[*net.DNSError](err); ok {
		if e.IsTemporary || e.IsTimeout || runtime.GOOS == "darwin" && e.IsNotFound {
			return "dns_error"
		}
		return ""
	}
	// crypto/tls wraps peer alerts from a TLS connection in net.OpError.
	// Only transient peer alerts qualify; certificate and version errors remain terminal.
	if op, ok := errors.AsType[*net.OpError](err); ok && op.Op == "remote error" && op.Err != nil {
		switch op.Err.Error() {
		case "tls: internal error", "tls: handshake failure":
			return "tls_handshake"
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "attempt_timeout"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection_refused"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE), errors.Is(err, io.ErrClosedPipe):
		return "connection_reset"
	}
	if e, ok := errors.AsType[http2.StreamError](err); ok {
		switch e.Code {
		case http2.ErrCodeRefusedStream, http2.ErrCodeInternal, http2.ErrCodeCancel:
			return "stream_reset"
		}
	}
	if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
		return "connect_timeout"
	}
	return ""
}
func statusFailure(resp *http.Response, mcp bool) *CallError {
	status := resp.StatusCode
	retryable := status == 408 || status == 429 || status == 502 || status == 503 || status == 504 || mcp && status == 500
	e := &CallError{Status: status, Reason: "http_" + strconv.Itoa(status), Transient: retryable}
	if retryable {
		e.After = retryAfter(resp.Header, time.Now())
	}
	return e
}

func retryAfter(h http.Header, now time.Time) time.Duration {
	// Respect both headers when present. Never overflow a huge valid lower bound.
	numeric := func(raw string, unit time.Duration) time.Duration {
		if raw == "" || strings.Trim(raw, "0123456789") != "" {
			return 0
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n > math.MaxInt64/int64(unit) {
			return time.Duration(math.MaxInt64)
		}
		return time.Duration(n) * unit
	}
	raw := strings.TrimSpace(h.Get("Retry-After"))
	delay := numeric(raw, time.Second)
	if when, err := http.ParseTime(raw); err == nil {
		delay = max(0, when.Sub(now))
	}
	return max(delay, numeric(strings.TrimSpace(h.Get("Retry-After-Ms")), time.Millisecond))
}

func httpResponse(req *http.Request, base http.RoundTripper, write, redirects bool) (*http.Response, error) {
	base, traced := transportFor(base, write && replayable(req))
	var gettingConn, gotConn atomic.Bool
	if write && traced {
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{GetConn: func(string) { gettingConn.Store(true) }, GotConn: func(httptrace.GotConnInfo) { gotConn.Store(true) }}))
	}
	client := http.Client{Transport: base}
	if !redirects {
		client.CheckRedirect = noRedirect
	}
	resp, err := client.Do(req) //nolint:gosec // G704: tools use the authorized server endpoint; document imports fetch the validated owner-supplied URL.
	if err == nil {
		return resp, nil
	}
	reason := networkReason(err)
	if reason == "" && !write {
		return nil, err
	}
	return nil, &CallError{Reason: firstReason(reason), NotSent: write && gettingConn.Load() && !gotConn.Load(), Transient: reason != ""}
}
func firstReason(reason string) string {
	if reason == "" {
		return "unknown_delivery"
	}
	return reason
}

// GetResponse serves control-plane reads. Document downloads alone allow redirects.
func GetResponse(req *http.Request, redirects bool) (*http.Response, error) {
	return httpResponse(req, nil, false, redirects)
}

func StatusError(resp *http.Response) error { return statusFailure(resp, false) }
func readFailure(err error, write bool) error {
	if reason := networkReason(err); reason != "" {
		return &CallError{Reason: reason, Transient: true}
	}
	if write {
		return &CallError{Reason: "unknown_delivery"}
	}
	return err
}
