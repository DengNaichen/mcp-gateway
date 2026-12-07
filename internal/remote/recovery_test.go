package remote

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/http2"

	"github.com/DengNaichen/mcp-gateway/core/fault"
)

func TestReadRecoversFromUnavailable(t *testing.T) {
	var calls atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer host.Close()
	_, err := CallHTTP(t.Context(), nil, Server{ID: t.Name(), Endpoint: host.URL}, Tool{ReadOnly: true}, nil, nil)
	if err != nil || calls.Load() != 2 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
}

func TestHTTPWriteDispatch(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		for _, mapped := range []bool{false, true} {
			for _, mode := range []string{"502", "429", "drop", "truncated", "timeout"} {
				t.Run(fmt.Sprintf("%s/mapped=%v/%s", method, mapped, mode), func(t *testing.T) {
					var calls atomic.Int32
					reached := make(chan struct{})
					host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.URL.Path == "/warm" {
							w.WriteHeader(204)
							return
						}
						_, _ = io.Copy(io.Discard, r.Body)
						if calls.Add(1) == 1 {
							close(reached)
						}
						switch mode {
						case "drop":
							c, _, err := w.(http.Hijacker).Hijack()
							if err != nil {
								t.Error(err)
								return
							}
							_ = c.Close()
						case "timeout":
							<-r.Context().Done()
						case "truncated":
							w.Header().Set("Content-Length", "500")
							_, _ = io.WriteString(w, "half")
						default:
							status, _ := strconv.Atoi(mode)
							w.Header().Set("Retry-After", "60")
							w.WriteHeader(status)
						}
					}))
					defer host.Close()
					source := Server{ID: t.Name(), Endpoint: host.URL, Headers: map[string]string{"Idempotency-Key": "existing"}}
					_, err := CallHTTP(t.Context(), nil, source, Tool{Path: "/warm", ReadOnly: true}, nil, nil)
					if err != nil {
						t.Fatal(err)
					}
					tool := Tool{Path: "/write", Method: method}
					if mapped {
						tool.HTTP = &HTTPMapping{}
					}
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					if mode == "timeout" {
						go func() {
							select {
							case <-reached:
								cancel()
							case <-ctx.Done():
							}
						}()
					}
					_, err = CallHTTP(ctx, nil, source, tool, nil, nil)
					e, ok := errors.AsType[*fault.Error](err)
					if calls.Load() != 1 || !ok || e.Code != "upstream_outcome_unknown" || e.RetryAfter != 0 {
						t.Fatalf("calls=%d err=%v", calls.Load(), err)
					}
				})
			}
		}
	}
}

func TestRetryAfterBounds(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		seconds, ms string
		want        time.Duration
	}{
		{"3", "", 3 * time.Second}, {"", "15", 15 * time.Millisecond}, {"2", "2500", 2500 * time.Millisecond}, {now.Add(4 * time.Second).Format(http.TimeFormat), "", 4 * time.Second}, {now.Add(-time.Second).Format(http.TimeFormat), "", 0}, {"-1", "NaN", 0}, {"0", "", 0}, {"9999999999999999999999999", "", time.Duration(math.MaxInt64)},
	} {
		h := http.Header{"Retry-After": {tc.seconds}, "Retry-After-Ms": {tc.ms}}
		if got := retryAfter(h, now); got != tc.want {
			t.Errorf("%q %q got=%v want=%v", tc.seconds, tc.ms, got, tc.want)
		}
	}
}

func TestSharedCooldownAndRetryBudget(t *testing.T) {
	id := t.Name()
	var calls int
	limited := func(context.Context) (int, error) {
		calls++
		return 0, &CallError{Status: 429, After: time.Minute, Transient: true, Reason: "http_429"}
	}
	for range 2 {
		_, err := Read(t.Context(), id, false, limited)
		e, ok := errors.AsType[*fault.Error](err)
		if !ok || e.Code != "upstream_rate_limited" || e.RetryAfter < 59*time.Second {
			t.Fatalf("err=%v", err)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	id += "/tokens"
	calls = 0
	failing := func(context.Context) (int, error) { calls++; return 0, io.EOF }
	for range 6 {
		_, _ = Read(t.Context(), id, false, failing)
	}
	if calls != 11 {
		t.Fatalf("attempts for six calls=%d", calls)
	}
	for range 2 {
		_, _ = Read(t.Context(), id, false, func(context.Context) (int, error) { return 1, nil })
	}
	_, _ = Read(t.Context(), id, false, failing)
	if calls != 13 {
		t.Fatal("budget did not recover")
	}
}

func TestHTTPWriteBeforeConnectAndOpaqueTransport(t *testing.T) {
	var calls atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(200) }))
	defer host.Close()
	tr := sharedTransport.Clone()
	defer tr.CloseIdleConnections()
	var dials atomic.Int32
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if dials.Add(1) == 1 {
			return nil, syscall.ECONNREFUSED
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	_, err := CallHTTP(t.Context(), tr, Server{ID: t.Name(), Endpoint: host.URL}, Tool{Method: "POST"}, nil, nil)
	if err != nil || calls.Load() != 1 || dials.Load() != 2 {
		t.Fatalf("dials=%d calls=%d err=%v", dials.Load(), calls.Load(), err)
	}
	// A host can send a request without running the standard library's GotConn hook.
	var dispatches int
	opaque := roundTripFunc(func(*http.Request) (*http.Response, error) { dispatches++; return nil, io.EOF })
	_, err = CallHTTP(t.Context(), opaque, Server{Endpoint: host.URL}, Tool{Method: "POST"}, nil, nil)
	e, ok := errors.AsType[*fault.Error](err)
	if dispatches != 1 || !ok || e.Code != "upstream_outcome_unknown" {
		t.Fatalf("%d %v", dispatches, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReadAttemptTimeoutKeepsParentBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
		defer cancel()
		ctx, report := Observe(ctx, 2)
		var calls int
		tr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		})
		_, err := CallHTTP(ctx, tr, Server{Endpoint: "https://example.test"}, Tool{ReadOnly: true}, nil, nil)
		if err != nil || report.Outcome != "recovered" || calls != 2 || ctx.Err() != nil {
			t.Fatalf("calls=%d report=%+v err=%v", calls, report, err)
		}
	})
}

func TestNetworkRetryClassification(t *testing.T) {
	for _, tc := range []struct {
		err   error
		retry bool
	}{
		{&net.DNSError{IsTimeout: true}, true}, {&net.DNSError{IsTemporary: true}, true}, {&net.DNSError{IsNotFound: true}, runtime.GOOS == "darwin"},
		{&net.OpError{Op: "remote error", Err: errors.New("tls: internal error")}, true}, {x509.UnknownAuthorityError{}, false},
		{&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, false}, {tls.RecordHeaderError{}, false},
		{syscall.ECONNRESET, true}, {syscall.EPIPE, true}, {io.ErrUnexpectedEOF, true},
		{http2.StreamError{Code: http2.ErrCodeRefusedStream}, true}, {context.Canceled, false},
	} {
		if got := networkReason(tc.err) != ""; got != tc.retry {
			t.Fatalf("%T retry=%v", tc.err, got)
		}
	}
}

func TestAttemptOverride(t *testing.T) {
	t.Setenv("GATEWAY_UPSTREAM_MAX_ATTEMPTS", "1")
	var calls int
	fail := func(context.Context) (int, error) { calls++; return 0, io.EOF }
	_, _ = Read(t.Context(), "", false, fail)
	if calls != 1 {
		t.Fatalf("disabled attempts=%d", calls)
	}
	ctx, r := Observe(t.Context(), 3)
	_, _ = Read(ctx, "", false, fail)
	if r.Attempts != 3 || calls != 4 {
		t.Fatalf("report=%+v calls=%d", r, calls)
	}
}

func TestMCPStructuredRejectionWinsOverTransientStatus(t *testing.T) {
	resp := &http.Response{StatusCode: 503, ContentLength: -1, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"bad arguments"}}`))}
	failure := mcpStatus(resp)
	if failure.Transient || failure.Reason != "rpc_error" {
		t.Fatalf("%+v", failure)
	}
}

func TestHTTP2WriteKeepsProtocolAndDoesNotReplay(t *testing.T) {
	var calls atomic.Int32
	host := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Errorf("protocol=%s", r.Proto)
		}
		if r.URL.Path == "/warm" {
			w.WriteHeader(204)
			return
		}
		calls.Add(1)
		panic(http.ErrAbortHandler) // lose the response after the application accepted the write
	}))
	host.EnableHTTP2 = true
	host.StartTLS()
	defer host.Close()
	base := host.Client().Transport
	s := Server{ID: t.Name(), Endpoint: host.URL}
	_, err := CallHTTP(t.Context(), base, s, Tool{ReadOnly: true, Method: "GET", Path: "/warm"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = CallHTTP(t.Context(), base, s, Tool{Method: "GET", Path: "/write"}, nil, nil)
	e, ok := errors.AsType[*fault.Error](err)
	if calls.Load() != 1 || !ok || e.Code != "upstream_outcome_unknown" {
		t.Fatalf("writes=%d err=%v", calls.Load(), err)
	}
}

func TestReadRetriesOnlyTransientNetworkFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		calls int
	}{
		{"dns", &net.DNSError{IsTemporary: true}, 2}, {"tls", &net.OpError{Op: "remote error", Err: errors.New("tls: internal error")}, 2},
		{"certificate", &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			tr := roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return nil, tc.err
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok"))}, nil
			})
			_, err := CallHTTP(t.Context(), tr, Server{Endpoint: "https://example.test"}, Tool{ReadOnly: true}, nil, nil)
			if calls != tc.calls || (err == nil) != (calls == 2) {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestRuntimeBudgetIsolation(t *testing.T) {
	var a, b Budgets
	_, first := a.Observe(t.Context(), 1, "alice")
	first.changeBudget("same", 0, time.Hour)
	for _, tc := range []struct {
		owner   *Budgets
		scope   string
		blocked bool
	}{{&a, "alice", true}, {&a, "bob", false}, {&b, "alice", false}} {
		_, r := tc.owner.Observe(t.Context(), 1, tc.scope)
		left, _ := r.changeBudget("same", 0, 0)
		if (left > 0) != tc.blocked {
			t.Fatalf("scope %q cooldown %v", tc.scope, left)
		}
	}
}
