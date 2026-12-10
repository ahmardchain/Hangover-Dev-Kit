package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// HTTP limits for the hosted endpoint, stated on the playground.
const (
	MaxBody        = 256 << 10 // bytes per request
	PerIPPerMinute = 20        // requests per client IP per minute, per server instance
	AllPerMinute   = 300       // requests per minute across all clients, per server instance
	RequestTimeout = 25 * time.Second
)

// Limiter is a fixed-window rate limiter kept in memory. On a serverless
// platform each instance has its own, so the limits are per instance.
type Limiter struct {
	mu     sync.Mutex
	window time.Time
	perIP  map[string]int
	all    int
	Now    func() time.Time
}

// Allow reports whether ip may make one more request in this minute.
func (l *Limiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now
	if l.Now != nil {
		now = l.Now
	}
	w := now().Truncate(time.Minute)
	if !w.Equal(l.window) || l.perIP == nil {
		l.window, l.perIP, l.all = w, map[string]int{}, 0
	}
	if l.all >= AllPerMinute || l.perIP[ip] >= PerIPPerMinute {
		return false
	}
	l.all++
	l.perIP[ip]++
	return true
}

func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(strings.Split(f, ",")[0])
	}
	if ip := r.Header.Get("X-Real-Ip"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// HTTPHandler serves s over MCP Streamable HTTP in stateless mode: each POST
// carries one JSON-RPC message and gets a single JSON response (no SSE
// stream, no sessions). GET and DELETE are not supported (405).
func HTTPHandler(s *Server, l *Limiter) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Mcp-Protocol-Version, Mcp-Session-Id")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusNoContent)
			return
		case http.MethodPost:
		default:
			w.Header().Set("Allow", "POST, OPTIONS")
			http.Error(w, "this endpoint takes MCP JSON-RPC messages by POST (stateless Streamable HTTP; no SSE stream)", http.StatusMethodNotAllowed)
			return
		}
		if !l.Allow(clientIP(r)) {
			w.Header().Set("Retry-After", "60")
			writeErr(w, http.StatusTooManyRequests, -32000, "rate limit: at most 20 requests per minute per IP; for unlimited use run `hangover mcp` locally")
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
		if err != nil || len(body) > MaxBody {
			writeErr(w, http.StatusRequestEntityTooLarge, -32600, "request too large (limit 256 KiB)")
			return
		}
		if t := strings.TrimSpace(string(body)); strings.HasPrefix(t, "[") {
			writeErr(w, http.StatusBadRequest, -32600, "batches are not supported; send one message per request")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
		defer cancel()
		out, ok := s.HandleMessage(ctx, body)
		if !ok { // notification or response from the client
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(out)
	})
}

func writeErr(w http.ResponseWriter, status, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{code, msg}})
}
