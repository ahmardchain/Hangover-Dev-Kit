// Package hosted builds the hosted MCP endpoint's HTTP handler. It is public
// so the Vercel function (api/, a separate module) can use it without
// importing internal packages.
package hosted

import (
	"net/http"
	"time"

	"github.com/ahmardchain/hangover/internal/casebook"
	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/mcp"
)

// Handler serves explain_tx and explain_output over stateless Streamable
// HTTP against Onyx, with the limits in internal/mcp/http.go.
func Handler() http.Handler {
	c := chain.New(chain.Onyx)
	c.HTTP = &http.Client{Timeout: 20 * time.Second}
	e := &diag.Engine{Chain: c, Headroom: 0.20, Casebook: casebook.Reader(c, casebook.DefaultPath)}
	return mcp.HTTPHandler(&mcp.Server{Engine: e, Version: "hosted", Remote: true}, &mcp.Limiter{})
}
