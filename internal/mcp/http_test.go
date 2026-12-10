package mcp

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ahmardchain/hangover/internal/diag"
)

func post(t *testing.T, h http.Handler, ip, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", ip)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHTTPRemote(t *testing.T) {
	h := HTTPHandler(&Server{Engine: &diag.Engine{}, Version: "test", Remote: true}, &Limiter{})
	w := post(t, h, "1.1.1.1", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("tools/list: %d %s", w.Code, w.Body)
	}
	if b := w.Body.String(); !strings.Contains(b, "explain_tx") || !strings.Contains(b, "explain_output") || strings.Contains(b, `"fix_command"`) {
		t.Errorf("remote tools/list: %s", b)
	}
	w = post(t, h, "1.1.1.1", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"fix_command","arguments":{"command":"gnokey maketx call k"}}}`)
	if !strings.Contains(w.Body.String(), `"isError":true`) {
		t.Errorf("remote fix_command was not refused: %s", w.Body)
	}
	out := capture(t, "local-addpkg-fee.txt")
	w = post(t, h, "1.1.1.1", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"explain_output","arguments":{"output":`+jsonString(out)+`}}}`)
	if !strings.Contains(w.Body.String(), "insufficient_fee") {
		t.Errorf("explain_output over HTTP: %s", w.Body)
	}
	if w = post(t, h, "1.1.1.1", `{"jsonrpc":"2.0","method":"notifications/initialized"}`); w.Code != http.StatusAccepted {
		t.Errorf("notification: %d", w.Code)
	}
	if w = post(t, h, "1.1.1.1", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`); w.Code != http.StatusBadRequest {
		t.Errorf("batch: %d", w.Code)
	}
	if w = post(t, h, "1.1.1.1", `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"`+strings.Repeat("a", MaxBody)+`"}}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("large body: %d", w.Code)
	}
	r := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", rw.Code)
	}
}

func TestHTTPRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC)
	l := &Limiter{Now: func() time.Time { return now }}
	h := HTTPHandler(&Server{Engine: &diag.Engine{}, Remote: true}, l)
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	for i := 0; i < PerIPPerMinute; i++ {
		if w := post(t, h, "2.2.2.2", ping); w.Code != 200 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	w := post(t, h, "2.2.2.2", ping)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Errorf("over the limit: %d", w.Code)
	}
	if w := post(t, h, "3.3.3.3", ping); w.Code != 200 {
		t.Errorf("other IP limited: %d", w.Code)
	}
	now = now.Add(time.Minute)
	if w := post(t, h, "2.2.2.2", ping); w.Code != 200 {
		t.Errorf("next minute still limited: %d", w.Code)
	}
	_ = io.Discard
}

func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
