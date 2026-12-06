package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func TestProbeRejectsForeignInstances(t *testing.T) {
	root := t.TempDir()
	p := buildinfo.Current()
	base := map[string]any{"status": "ok", "version": p.Version, "channel": p.Channel, "application": p.Identifier, "instance_id": "test-instance", "data_identity": buildinfo.DataIdentity(root)}
	cases := []struct {
		name, key string
		value     any
	}{{"channel", "channel", "other"}, {"application", "application", "other.app"}, {"data", "data_identity", "different"}, {"version", "version", "different"}, {"missing-instance", "instance_id", ""}, {"legacy", "channel", nil}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := map[string]any{}
			for k, v := range base {
				payload[k] = v
			}
			payload[tc.key] = tc.value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/api/bootstrap" {
					_, _ = w.Write([]byte(`{}`))
					return
				}
				_ = json.NewEncoder(w).Encode(payload)
			}))
			defer srv.Close()
			if ProbeGatewayHealth(context.Background(), srv.URL, root) {
				t.Fatal("attached to foreign instance")
			}
		})
	}
}

func TestProbeRejectsAuthGatedGateway(t *testing.T) {
	root := t.TempDir()
	p := buildinfo.Current()
	healthPayload := map[string]any{
		"status":        "ok",
		"version":       p.Version,
		"channel":       p.Channel,
		"application":   p.Identifier,
		"instance_id":   "test-instance",
		"data_identity": buildinfo.DataIdentity(root),
	}

	authGated := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/bootstrap" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"authentication required"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(healthPayload)
	}))
	defer authGated.Close()
	if ProbeGatewayHealth(context.Background(), authGated.URL, root) {
		t.Fatal("attached to auth-gated gateway whose /api/bootstrap returned 401")
	}

	localOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/bootstrap" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_ = json.NewEncoder(w).Encode(healthPayload)
	}))
	defer localOnly.Close()
	if !ProbeGatewayHealth(context.Background(), localOnly.URL, root) {
		t.Fatal("rejected compatible local-only gateway")
	}
}
