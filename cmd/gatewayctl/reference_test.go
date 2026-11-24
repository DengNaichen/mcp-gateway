package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReferenceImportEmptyDirectoryDoesNotContactGateway(t *testing.T) {
	var requests atomic.Int64
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusTeapot)
	}))
	defer host.Close()
	err := runWithArgs([]string{"-url", host.URL, "ref", "import", "pack", t.TempDir(), "-repos", "*"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "contains no Markdown files") || requests.Load() != 0 {
		t.Fatalf("empty import = %v, HTTP requests = %d", err, requests.Load())
	}
}
