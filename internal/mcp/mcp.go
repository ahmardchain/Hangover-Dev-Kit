// Package mcp serves Hangover as a Model Context Protocol server over stdio
// (newline-delimited JSON-RPC 2.0), so coding agents can ask why a gnokey
// command failed instead of guessing flags.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/fix"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

const protocolVersion = "2025-06-18"

// Server is the MCP server.
type Server struct {
	Engine   *diag.Engine
	Version  string
	Headroom float64
	// Fix lets tests replace the gnokey runner.
	FixExec func(ctx context.Context, argv []string, stdin io.Reader) (string, error)
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Tools is the tool list, also used by the README.
var Tools = []map[string]any{
	{
		"name":        "explain_tx",
		"description": "Explain why a gno.land transaction failed, from its hash (Onyx testnet). Returns the failure class, a plain-English cause labelled verified or inferred, the fix, a corrected gnokey command when one applies, and the queries that prove each fact.",
		"inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{"hash": map[string]any{"type": "string", "description": "tx hash as gnokey prints it (base64) or hex"}},
			"required":   []string{"hash"},
		},
	},
	{
		"name":        "explain_output",
		"description": "Explain a failed gnokey run from its printed output (stdout and stderr). Pass the gnokey command too, and the answer includes the corrected command with -gas-wanted, -gas-fee and -max-deposit sized from the chain's numbers.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"output":  map[string]any{"type": "string", "description": "everything gnokey printed (run it with 2>&1)"},
				"command": map[string]any{"type": "string", "description": "the gnokey command line that produced it (optional)"},
			},
			"required": []string{"output"},
		},
	},
	{
		"name":        "fix_command",
		"description": "Simulate a gnokey maketx command with the user's local gnokey (-simulate only: nothing is broadcast, no key leaves gnokey) and return the same command with -gas-wanted, -gas-fee and -max-deposit sized from the measurement plus 20% headroom. If the simulation fails for a reason sizing cannot fix, returns that diagnosis instead. Never broadcasts.",
		"inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{"command": map[string]any{"type": "string", "description": "a full `gnokey maketx {addpkg,call,run,send} ... <key>` command line"}},
			"required":   []string{"command"},
		},
	},
}

// Serve reads requests from r and writes responses to w until EOF.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 32<<20)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if len(req.ID) == 0 { // notification
			continue
		}
		res, rerr := s.handle(ctx, req)
		out := response{JSONRPC: "2.0", ID: req.ID}
		if rerr != nil {
			out.Error = rerr
		} else {
			out.Result = res
		}
		if err := enc.Encode(out); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (s *Server) handle(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "hangover", "version": s.Version},
			"instructions":    "Use explain_output whenever a gnokey command fails, and fix_command before broadcasting an addpkg or call, instead of guessing -gas-wanted, -gas-fee or -max-deposit.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": Tools}, nil
	case "tools/call":
		var p struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		v, err := s.call(ctx, p.Name, p.Arguments)
		if err != nil {
			return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}}, nil
		}
		b, _ := json.MarshalIndent(v, "", "  ")
		return map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}, "structuredContent": v}, nil
	}
	return nil, &rpcError{-32601, "method not found: " + req.Method}
}

func (s *Server) call(ctx context.Context, name string, args map[string]string) (any, error) {
	switch name {
	case "explain_tx":
		if args["hash"] == "" {
			return nil, fmt.Errorf("hash is required")
		}
		d, err := s.Engine.DiagnoseTx(ctx, args["hash"])
		if err != nil {
			return nil, err
		}
		return d, nil
	case "explain_output":
		if args["output"] == "" {
			return nil, fmt.Errorf("output is required")
		}
		var argv []string
		if c := args["command"]; c != "" {
			argv = gnokey.SplitShell(c)
		}
		return s.Engine.Diagnose(ctx, diag.FailureFromOutput(args["output"], argv)), nil
	case "fix_command":
		argv := gnokey.SplitShell(args["command"])
		if len(argv) == 0 {
			return nil, fmt.Errorf("command is required")
		}
		res, err := fix.Run(ctx, argv, fix.Options{Headroom: s.Headroom, Engine: s.Engine, Exec: s.FixExec, Stdin: strings.NewReader("\n")})
		if err != nil {
			return nil, err
		}
		return res, nil
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}
