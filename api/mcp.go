// Package handler is the hosted MCP endpoint, deployed as a Vercel Go
// function and routed from /mcp (vercel.json). It serves only explain_tx and
// explain_output: there is no gnokey here, so no fix_command. Limits are in
// internal/mcp/http.go and stated on the playground.
package handler

import (
	"net/http"
	"time"

	"github.com/ahmardchain/hangover/internal/casebook"
	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/mcp"
)

var h = func() http.Handler {
	c := chain.New(chain.Onyx)
	c.HTTP = &http.Client{Timeout: 20 * time.Second}
	e := &diag.Engine{Chain: c, Headroom: 0.20, Casebook: casebook.Reader(c, casebook.DefaultPath)}
	return mcp.HTTPHandler(&mcp.Server{Engine: e, Version: "hosted", Remote: true}, &mcp.Limiter{})
}()

// Handler is the Vercel entry point.
func Handler(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }
