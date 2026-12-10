package mcp

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/ahmardchain/hangover/internal/diag"
)

// deploy and call broadcast only with confirm "yes"; anything else returns
// the sized command and sends nothing. gnokey never reads the MCP stream.
func TestDeployCallNeedConfirm(t *testing.T) {
	var sent []string
	var stdinNil bool
	s := &Server{Engine: &diag.Engine{}, Version: "test",
		FixExec: func(ctx context.Context, argv []string, stdin io.Reader) (string, error) {
			if stdin == nil {
				stdinNil = true
			}
			line := strings.Join(argv, " ")
			if strings.Contains(line, "-simulate only") {
				if strings.Contains(line, "-func Tip") {
					return capture(t, "onyx-whyfail-sim.txt"), nil
				}
				return capture(t, "local-simulate-only.txt"), nil
			}
			sent = append(sent, line)
			return capture(t, "fixed-onyx-call-claim.txt"), nil
		}}
	deploy := func(confirm string) map[string]any {
		return map[string]any{"method": "tools/call", "params": map[string]any{"name": "deploy", "arguments": map[string]any{
			"pkgdir": "./tipjar", "pkgpath": "gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/tipjar", "key": "hangover-test", "confirm": confirm}}}
	}
	call := func(fn string, args []string, confirm string) map[string]any {
		return map[string]any{"method": "tools/call", "params": map[string]any{"name": "call", "arguments": map[string]any{
			"target": "gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo." + fn, "args": args, "key": "hangover-test", "confirm": confirm}}}
	}
	resps := rpc(t, s, deploy(""), deploy("no"), call("Claim", nil, "true"), call("Tip", []string{"500"}, "yes"))
	for i, r := range resps {
		o := structured(t, r)
		want := []string{"declined", "declined", "declined", "failed"}[i]
		if o["stage"] != want {
			t.Errorf("response %d: stage %v, want %s", i+1, o["stage"], want)
		}
	}
	if len(sent) != 0 {
		t.Fatalf("broadcast without confirm \"yes\": %q", sent)
	}
	if d := structured(t, resps[3])["diagnosis"].(map[string]any); d["class"] != "realm_panic" {
		t.Errorf("Tip 500: %v", d["class"])
	}
	resps = rpc(t, s, call("Claim", nil, "yes"))
	if o := structured(t, resps[0]); o["stage"] != "sent" || len(sent) != 1 {
		t.Fatalf("confirmed call: %v, %d sent", o["stage"], len(sent))
	}
	if !strings.Contains(sent[0], "-insecure-password-stdin") || stdinNil {
		t.Errorf("gnokey must get its own stdin: %q", sent[0])
	}
}

func TestHostedRefusesLocalTools(t *testing.T) {
	s := &Server{Engine: &diag.Engine{}, Version: "test", Remote: true}
	for _, name := range []string{"doctor", "deploy", "call"} {
		r := rpc(t, s, map[string]any{"method": "tools/call", "params": map[string]any{"name": name, "arguments": map[string]any{"key": "k"}}})
		res := r[0]["result"].(map[string]any)
		if res["isError"] != true {
			t.Errorf("hosted %s not refused: %v", name, res)
		}
	}
}
