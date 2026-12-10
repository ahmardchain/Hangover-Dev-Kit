package hosted

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestHostedOnline drives the deployed handler code against live Onyx.
// Run with HANGOVER_ONLINE=1.
func TestHostedOnline(t *testing.T) {
	if os.Getenv("HANGOVER_ONLINE") == "" {
		t.Skip("set HANGOVER_ONLINE=1")
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"explain_tx","arguments":{"hash":"wyZVXcUrxwAOjNa+z93gJ/F+CR5j+EB39iuSNPtMh04="}}}`
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	r.Header.Set("X-Forwarded-For", "9.9.9.9")
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "storage_deposit_cap") || !strings.Contains(w.Body.String(), `\"label\":\"verified\"`) && !strings.Contains(w.Body.String(), `"label":"verified"`) {
		t.Fatalf("%d %.600s", w.Code, w.Body)
	}
}
