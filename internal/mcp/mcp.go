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
	"github.com/ahmardchain/hangover/internal/loop"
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
	// Loop runs doctor, deploy and call; nil means a default Env on the
	// engine's network.
	Loop *loop.Env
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
	{
		"name":        "doctor",
		"description": "Check the local setup before a deploy or call, against the live node: gnokey release vs the network's (tx decode risk), the node's chain id vs the one you sign for, that the key exists and is funded (faucet link if not), that it may deploy under the namespace (r/sys/names), that the package path is free, and the live gas and storage prices. Read-only: never signs or broadcasts.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"key":     map[string]any{"type": "string", "description": "gnokey key name (optional)"},
				"pkgpath": map[string]any{"type": "string", "description": "the package path you mean to deploy to (optional)"},
				"home":    map[string]any{"type": "string", "description": "gnokey -home (optional)"},
				"chainid": map[string]any{"type": "string", "description": "chain id (default onyx-1)"},
				"remote":  map[string]any{"type": "string", "description": "gnokey -remote (default the Onyx RPC)"},
			},
		},
	},
	{
		"name":        "deploy",
		"description": "Deploy a package: simulate the addpkg with the user's gnokey, size -gas-wanted, -gas-fee and -max-deposit, and return the sized command. It broadcasts ONLY when confirm is \"yes\", which you may set only after showing the user the sized command and getting their explicit approval in this conversation. After sending it waits for the package to be enabled (inert policy) and confirms it is live. On any failure it returns Hangover's diagnosis. The key must unlock without a typed password; otherwise run `hangover deploy` in a terminal.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pkgdir":  map[string]any{"type": "string", "description": "directory of the package"},
				"pkgpath": map[string]any{"type": "string", "description": "package path to deploy to"},
				"key":     map[string]any{"type": "string", "description": "gnokey key name"},
				"confirm": map[string]any{"type": "string", "enum": []string{"no", "yes"}, "description": "\"yes\" only after the user approved this exact deploy; anything else returns the sized command without broadcasting"},
				"home":    map[string]any{"type": "string", "description": "gnokey -home (optional)"},
				"chainid": map[string]any{"type": "string", "description": "chain id (default onyx-1)"},
				"remote":  map[string]any{"type": "string", "description": "gnokey -remote (default the Onyx RPC)"},
			},
			"required": []string{"pkgdir", "pkgpath", "key"},
		},
	},
	{
		"name":        "call",
		"description": "Call a realm function: simulate the MsgCall with the user's gnokey and size it. If the simulation fails (a realm panic, a bad argument), return the diagnosis, with whyfail codes decoded and the casebook consulted, and broadcast nothing. Otherwise it broadcasts ONLY when confirm is \"yes\", which you may set only after the user explicitly approved this call. The key must unlock without a typed password.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"target":  map[string]any{"type": "string", "description": "PKGPATH.Func, e.g. gno.land/r/demo/counter.Increment"},
				"args":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "the function's arguments, one string each"},
				"key":     map[string]any{"type": "string", "description": "gnokey key name"},
				"confirm": map[string]any{"type": "string", "enum": []string{"no", "yes"}, "description": "\"yes\" only after the user approved this exact call"},
				"send":    map[string]any{"type": "string", "description": "coins to send, e.g. 1000ugnot (optional)"},
				"home":    map[string]any{"type": "string", "description": "gnokey -home (optional)"},
				"chainid": map[string]any{"type": "string", "description": "chain id (default onyx-1)"},
				"remote":  map[string]any{"type": "string", "description": "gnokey -remote (default the Onyx RPC)"},
			},
			"required": []string{"target", "key"},
		},
	},
}

// localOnly are the tools that need the user's own gnokey and keys.
var localOnly = map[string]bool{"fix_command": true, "doctor": true, "deploy": true, "call": true}

// AgentPrompt is the instruction text for coding agents. The web playground,
// llms.txt and the README are generated from it (scripts/webexamples), and
// the MCP server offers it as the debug_gnokey_failure prompt.
const AgentPrompt = `When a gnokey command or a Gno.land transaction fails:
1. Do not guess or bump -gas-wanted, -gas-fee or -max-deposit by hand.
2. Call hangover explain_output with the full gnokey output (and the command), or explain_tx with the tx hash.
3. Read the cause. If it is labelled "verified", trust it. If it is "inferred", say so to the user.
4. For out of gas, insufficient fee or deposit-cap failures, call fix_command and use the command it returns.
5. For namespace, compile, panic or signature failures, apply the fix it describes. Do not retry the same command unchanged.
6. Before a first deploy, call doctor. To deploy or call, use the deploy and call tools: show the user the sized command and pass confirm "yes" only after they approve it.
7. Never broadcast without the user's approval.`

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
	{"doctor", "Is my setup ready to deploy?", "optional `key`, `pkgpath`, `home`, `chainid`, `remote`",
		"✔/✗ per check (gnokey release, chain id, key, funds, namespace, path free, gas and storage price) with the query behind each. Read-only"},
	{"deploy", "Deploy a package with sized flags.", "`pkgdir`, `pkgpath`, `key`, `confirm`",
		"the sized addpkg; with `confirm: \"yes\"` (only after the user approves) it sends, waits for the enable and checks the package is live; the diagnosis on failure"},
	{"call", "Call a realm function with sized flags.", "`target` (PKGPATH.Func), `args`, `key`, `confirm`",
		"the diagnosis if the simulation fails (nothing sent); otherwise the sized call, sent only with `confirm: \"yes\"` after the user approves"},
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

func (s *Server) loop() *loop.Env {
	if s.Loop != nil {
		return s.Loop
	}
	e := &loop.Env{Engine: s.Engine, Headroom: s.Headroom, Exec: s.FixExec}
	if s.Engine != nil && s.Engine.Chain != nil {
		e.Net, e.RPCOverride = s.Engine.Chain.Net, s.Engine.Chain.RPCOverride
	}
	e.Defaults()
	return e
}

// target builds the gnokey target. MCP owns stdin, so gnokey always gets an
// empty password line on its own stdin, never the protocol stream.
func target(a map[string]string) loop.Target {
	empty := ""
	return loop.Target{Key: a["key"], Home: a["home"], ChainID: a["chainid"], Remote: a["remote"], Password: &empty}
}

// sendOptions: a broadcast happens only for confirm == "yes". There is no
// prompt over MCP: the agent must have asked the user.
func sendOptions(a map[string]string) loop.SendOptions {
	yes := strings.EqualFold(strings.TrimSpace(a["confirm"]), "yes")
	return loop.SendOptions{Yes: yes, Confirm: func(string) bool { return false }}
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
		return "Use explain_output whenever a gnokey command fails, or explain_tx with a tx hash, instead of guessing -gas-wanted, -gas-fee or -max-deposit. This hosted endpoint has no fix_command, doctor, deploy or call (they need your gnokey and keys): run `hangover mcp` locally for those."
	}
	return "Use doctor before a first deploy, deploy and call (or fix_command) to size addpkg and call instead of guessing -gas-wanted, -gas-fee or -max-deposit, and explain_output whenever a gnokey command fails. deploy and call broadcast only with confirm: \"yes\", which you may set only after the user approved the exact command."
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
		if !localOnly[x["name"].(string)] {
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
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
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

func (s *Server) call(ctx context.Context, name string, raw map[string]any) (any, error) {
	args := map[string]string{}
	var list []string
	for k, v := range raw {
		switch x := v.(type) {
		case string:
			args[k] = x
		case []any:
			for _, e := range x {
				list = append(list, fmt.Sprint(e))
			}
		case nil:
		default:
			args[k] = fmt.Sprint(x)
		}
	}
	if localOnly[name] && s.Remote {
		return nil, fmt.Errorf("%s needs gnokey and your keys on your machine and is not offered by the hosted endpoint; install hangover and run `hangover mcp` locally", name)
	}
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
	case "doctor":
		return s.loop().Doctor(ctx, loop.DoctorOptions{Target: target(args), PkgPath: args["pkgpath"]}), nil
	case "deploy":
		if args["pkgdir"] == "" || args["pkgpath"] == "" || args["key"] == "" {
			return nil, fmt.Errorf("pkgdir, pkgpath and key are required")
		}
		return s.loop().Deploy(ctx, loop.DeployOptions{Target: target(args), PkgDir: args["pkgdir"], PkgPath: args["pkgpath"]}, sendOptions(args))
	case "call":
		path, fn, err := loop.SplitTarget(args["target"])
		if err != nil {
			return nil, err
		}
		if args["key"] == "" {
			return nil, fmt.Errorf("key is required")
		}
		return s.loop().Call(ctx, loop.CallOptions{Target: target(args), PkgPath: path, Func: fn, Args: list, Send: args["send"]}, sendOptions(args))
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}
