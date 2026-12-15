package main

import (
	"fmt"
	"log"
	"net/http"
)

// Browser-facing protection for the local MCP server.
//
// The server listens on 127.0.0.1, but any web page open in a browser on the
// same machine can still send requests to it. Without these checks a page
// could call tools/call → run_query and execute arbitrary DuckDB SQL (read
// local files, query attached connections).
//
//   - Host must be a loopback name with our port. This blocks DNS rebinding,
//     where an attacker's domain resolves to 127.0.0.1.
//   - Origin, when present, must be the app's own webview. Browsers send
//     Origin on every cross-origin fetch, EventSource and form POST; MCP
//     clients such as Claude Code, the stdio bridge and cmd/mcp-test are not
//     browsers and send none, so they are unaffected.
//
// The MCP spec requires servers to validate Origin for exactly this reason.

// allowedOrigins are the origins the sql.garden webview itself uses.
var allowedOrigins = map[string]bool{
	"wails://localhost":       true, // macOS, Linux
	"http://wails.localhost":  true, // Windows (WebView2)
	"https://wails.localhost": true, // Windows, secure-scheme variant
}

func allowedHosts(port int) map[string]bool {
	return map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", port): true,
		fmt.Sprintf("localhost:%d", port): true,
		fmt.Sprintf("[::1]:%d", port):     true,
	}
}

// guardLocal wraps the MCP mux. Allowed origins get CORS headers scoped to
// that origin (never "*"); anything else is rejected with 403 before a
// handler runs.
func guardLocal(port int, next http.Handler) http.Handler {
	hosts := allowedHosts(port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts[r.Host] {
			log.Printf("sql.garden MCP: rejected request with Host %q", r.Host)
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			if !allowedOrigins[origin] {
				log.Printf("sql.garden MCP: rejected request from Origin %q", origin)
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		next.ServeHTTP(w, r)
	})
}
