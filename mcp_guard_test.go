package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuardLocal(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := guardLocal(MCPPort, ok)

	cases := []struct {
		name, host, origin string
		want               int
		wantACAO           string
	}{
		{"cli client, no origin", "127.0.0.1:37421", "", 200, ""},
		{"localhost host", "localhost:37421", "", 200, ""},
		{"ipv6 loopback", "[::1]:37421", "", 200, ""},
		{"app webview macOS", "localhost:37421", "wails://localhost", 200, "wails://localhost"},
		{"app webview Windows", "127.0.0.1:37421", "http://wails.localhost", 200, "http://wails.localhost"},
		{"malicious site", "127.0.0.1:37421", "https://evil.example", 403, ""},
		{"null origin (sandboxed iframe, file://)", "127.0.0.1:37421", "null", 403, ""},
		{"lookalike origin", "127.0.0.1:37421", "wails://localhost.evil.example", 403, ""},
		{"dns rebinding host", "evil.example:37421", "", 403, ""},
		{"wrong port", "127.0.0.1:80", "", 403, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
			req.Host = c.host
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d", rec.Code, c.want)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != c.wantACAO {
				t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, c.wantACAO)
			}
		})
	}
}
