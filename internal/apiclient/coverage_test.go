package apiclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// clientExclusions are the documented /api routes the typed client leaves out
// on purpose, with the reason. Every other route needs a Client method.
var clientExclusions = map[string]string{
	"POST /api/maintenance/sources/{id}/webhook/{provider}": "called by a Git provider with its own signature, never by a gateway client",
}

// documentedRoutes reads the routes of docs/api/openapi.json as
// "METHOD /api/path/{param}". internal/api keeps that document identical to
// its route table (TestOpenAPIDocumentIsCurrent), and apiclient may not import
// internal/api, so the committed document is the route table this test sees.
func documentedRoutes(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../docs/api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	routes := []string{}
	for path, operations := range doc.Paths {
		for method := range operations {
			routes = append(routes, strings.ToUpper(method)+" "+path)
		}
	}
	slices.Sort(routes)
	if len(routes) == 0 {
		t.Fatal("docs/api/openapi.json documents no routes")
	}
	return routes
}

// matchRoute returns the documented route a request belongs to, preferring
// the one with the most literal segments ("/events/query" over "/events/{id}").
func matchRoute(routes []string, method, path string) string {
	segments := strings.Split(path, "/")
	best, bestLiterals := "", -1
	for _, route := range routes {
		routeMethod, template, _ := strings.Cut(route, " ")
		parts := strings.Split(template, "/")
		if routeMethod != method || len(parts) != len(segments) {
			continue
		}
		literals, matches := 0, true
		for i, part := range parts {
			switch {
			case strings.HasPrefix(part, "{"):
			case part == segments[i]:
				literals++
			default:
				matches = false
			}
		}
		if matches && literals > bestLiterals {
			best, bestLiterals = route, literals
		}
	}
	return best
}

// TestClientCoversEveryDocumentedRoute calls every exported Client method
// against a recording server and fails when
//   - a documented route has no method that reaches it and is not listed in
//     clientExclusions, or
//   - a method sends a request no documented route matches.
//
// So a route added to the gateway without a client method, and a client
// method whose path drifted from the gateway, both fail here.
func TestClientCoversEveryDocumentedRoute(t *testing.T) {
	routes := documentedRoutes(t)
	var (
		mu       sync.Mutex
		requests []string // routes reached by the method being called, or "?METHOD path"
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := matchRoute(routes, r.Method, r.URL.EscapedPath())
		if route == "" {
			route = "?" + r.Method + " " + r.URL.EscapedPath()
		}
		mu.Lock()
		requests = append(requests, route)
		mu.Unlock()
		// null decodes into any response type, so every method returns cleanly.
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("null"))
	}))
	defer srv.Close()

	client := reflect.ValueOf(New(srv.URL))
	contextType := reflect.TypeFor[context.Context]()
	reached := map[string][]string{}
	for i := range client.NumMethod() {
		method := client.Type().Method(i)
		args := []reflect.Value{}
		for p := 1; p < method.Type.NumIn(); p++ {
			param := method.Type.In(p)
			switch {
			case method.Type.IsVariadic() && p == method.Type.NumIn()-1:
			case param == contextType:
				args = append(args, reflect.ValueOf(context.Background()))
			case param.Kind() == reflect.String:
				args = append(args, reflect.ValueOf("x").Convert(param))
			default:
				args = append(args, reflect.Zero(param))
			}
		}
		mu.Lock()
		requests = nil
		mu.Unlock()
		client.Method(i).Call(args)
		mu.Lock()
		made := slices.Clone(requests)
		mu.Unlock()
		if len(made) == 0 {
			t.Errorf("Client.%s sent no request", method.Name)
		}
		for _, route := range made {
			if strings.HasPrefix(route, "?") {
				t.Errorf("Client.%s requested %s, which docs/api/openapi.json does not document", method.Name, route[1:])
				continue
			}
			reached[route] = append(reached[route], method.Name)
		}
	}

	for _, route := range routes {
		reason, excluded := clientExclusions[route]
		switch {
		case excluded && len(reached[route]) > 0:
			t.Errorf("%s is excluded (%s) but Client.%s calls it; drop the exclusion", route, reason, strings.Join(reached[route], ", Client."))
		case !excluded && len(reached[route]) == 0:
			t.Errorf("%s has no Client method; add one or list the route in clientExclusions with a reason", route)
		}
	}
	for route := range clientExclusions {
		if !slices.Contains(routes, route) {
			t.Errorf("clientExclusions lists %s, which is no longer documented", route)
		}
	}
}

func TestMatchRoutePrefersLiteralSegments(t *testing.T) {
	routes := []string{"GET /api/events/query", "GET /api/events/{id}", "GET /api/servers/{id}/tools", "POST /api/servers/{id}/tools", "DELETE /api/servers/{id}"}
	for request, want := range map[string]string{
		"GET /api/events/query":        "GET /api/events/query",
		"GET /api/events/abc":          "GET /api/events/{id}",
		"GET /api/servers/a%2Fb/tools": "GET /api/servers/{id}/tools",
		"POST /api/servers/x/tools":    "POST /api/servers/{id}/tools",
		"DELETE /api/servers/x":        "DELETE /api/servers/{id}",
		"PUT /api/servers/x":           "",
		"GET /api/servers/x/y/tools":   "",
		"GET /api/events":              "",
	} {
		method, path, _ := strings.Cut(request, " ")
		if got := matchRoute(routes, method, path); got != want {
			t.Errorf("matchRoute(%s) = %q, want %q", request, got, want)
		}
	}
}
