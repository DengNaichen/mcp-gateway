package ingest

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchDocumentHonorsHostRedirectPolicyAndSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/doc", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("api"))
	}))
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if _, err := FetchDocument(t.Context(), client, srv.URL+"/redirect", 3); err == nil {
		t.Fatal("accepted redirect response")
	}
	if _, err := FetchDocument(t.Context(), client, srv.URL+"/doc", 2); err == nil {
		t.Fatal("accepted oversized document")
	}
	b, err := FetchDocument(t.Context(), client, srv.URL+"/doc", 3)
	if string(b) != "api" || err != nil {
		t.Fatal(string(b), err)
	}
}
