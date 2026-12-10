// Package handler is the hosted MCP endpoint, deployed as a Vercel Go
// function and routed from /mcp (vercel.json). It serves only explain_tx and
// explain_output: there is no gnokey here, so no fix_command. The logic is in
// ../hosted; this directory is its own Go module (api/go.mod) because Vercel
// builds functions under a different module path.
package handler

import (
	"net/http"

	"github.com/ahmardchain/hangover/hosted"
)

var h = hosted.Handler()

// Handler is the Vercel entry point.
func Handler(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }
