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
	// Remote serves only the explain tools (no local gnokey, so no
	// fix_command), for the hosted HTTP endpoint.
	Remote bool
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

// AgentPrompt is the instruction text for coding agents. The web playground,
// llms.txt and the README are generated from it (scripts/webexamples), and
// the MCP server offers it as the debug_gnokey_failure prompt.
const AgentPrompt = `When a gnokey command or a Gno.land transaction fails:
1. Do not guess or bump -gas-wanted, -gas-fee or -max-deposit by hand.
2. Call hangover explain_output with the full gnokey output (and the command), or explain_tx with the tx hash.
3. Read the cause. If it is labelled "verified", trust it. If it is "inferred", say so to the user.
4. For out of gas, insufficient fee or deposit-cap failures, call fix_command and use the command it returns.
5. For namespace, compile, panic or signature failures, apply the fix it describes. Do not retry the same command unchanged.
6. Never broadcast without the user's approval.`

// ToolDoc is the human summary of a tool for the docs tables.
type ToolDoc struct {
	Name, Summary, Inputs, Returns string
}

// ToolDocs describes Tools for people; TestToolDocsMatch keeps them in step.
var ToolDocs = []ToolDoc{
	{"explain_tx", "Why did this Onyx transaction fail?", "`hash` (base64 as gnokey prints it, or hex)",
		"class, cause labelled verified or inferred, fix, corrected command when one applies, facts with the query behind each"},
	{"explain_output", "Why did this gnokey run fail?", "`output` (everything gnokey printed), optional `command`",
		"the same diagnosis; with `command`, the corrected command sized from chain numbers"},
	{"fix_command", "Size a gnokey maketx command before broadcasting.", "`command` (a full `gnokey maketx ...` line)",
		"the command with `-gas-wanted`, `-gas-fee` and `-max-deposit` from a simulation plus 20% headroom, or the diagnosis if the simulation fails. Needs gnokey installed locally; runs `-simulate only` and never broadcasts"},
}

// Prompts is the prompt list served by prompts/list.
var Prompts = []map[string]any{
	{
		"name":        "debug_gnokey_failure",
		"title":       "Debug a failed gnokey command",
		"description": "How to handle a failed gnokey command or Gno.land transaction with Hangover's tools instead of guessing flags.",
		"arguments": []map[string]any{
			{"name": "output", "description": "the failed gnokey output, if you have it", "required": false},
			{"name": "command", "description": "the gnokey command that failed, if you have it", "required": false},
		},
	},
}

func promptText(args map[string]string) string {
	t := AgentPrompt
	if c := args["command"]; c != "" {
		t += "\n\nThe command that failed:\n" + c
	}
	if o := args["output"]; o != "" {
		t += "\n\nWhat gnokey printed:\n" + o
	}
	return t
}

// Serve reads requests from r and writes responses to w until EOF.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 32<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		out, ok := s.HandleMessage(ctx, []byte(line))
		if !ok {
			continue
		}
		if _, err := w.Write(append(out, '\n')); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (s *Server) instructions() string {
	if s.Remote {
		return "Use explain_output whenever a gnokey command fails, or explain_tx with a tx hash, instead of guessing -gas-wanted, -gas-fee or -max-deposit. This hosted endpoint has no fix_command: for simulation-sized commands, run `hangover mcp` locally."
	}
	return "Use explain_output whenever a gnokey command fails, and fix_command before broadcasting an addpkg or call, instead of guessing -gas-wanted, -gas-fee or -max-deposit."
}

// HandleMessage answers one JSON-RPC message. ok is false for a notification,
// which gets no response.
func (s *Server) HandleMessage(ctx context.Context, msg []byte) (out []byte, ok bool) {
	var req request
	if err := json.Unmarshal(msg, &req); err != nil {
		b, _ := json.Marshal(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return b, true
	}
	if len(req.ID) == 0 { // notification
		return nil, false
	}
	res, rerr := s.handle(ctx, req)
	r := response{JSONRPC: "2.0", ID: req.ID}
	if rerr != nil {
		r.Error = rerr
	} else {
		r.Result = res
	}
	b, err := json.Marshal(r)
	if err != nil {
		b, _ = json.Marshal(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{-32603, "internal error"}})
	}
	return b, true
}

func (s *Server) tools() []map[string]any {
	if !s.Remote {
		return Tools
	}
	var t []map[string]any
	for _, x := range Tools {
		if x["name"] != "fix_command" {
			t = append(t, x)
		}
	}
	return t
}

func (s *Server) handle(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}, "prompts": map[string]any{}},
			"serverInfo":      map[string]any{"name": "hangover", "version": s.Version},
			"instructions":    s.instructions(),
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "prompts/list":
		return map[string]any{"prompts": Prompts}, nil
	case "prompts/get":
		var p struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		if p.Name != "debug_gnokey_failure" {
			return nil, &rpcError{-32602, "unknown prompt: " + p.Name}
		}
		return map[string]any{
			"description": Prompts[0]["description"],
			"messages": []map[string]any{{
				"role":    "user",
				"content": map[string]any{"type": "text", "text": promptText(p.Arguments)},
			}},
		}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools()}, nil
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
		if s.Remote {
			return nil, fmt.Errorf("fix_command needs gnokey on your machine and is not offered by the hosted endpoint; install hangover and run `hangover mcp` locally")
		}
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
