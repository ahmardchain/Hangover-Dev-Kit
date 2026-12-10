package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/ahmardchain/hangover/internal/diag"
)

func capture(t *testing.T, name string) string {
	b, err := os.ReadFile("../../corpus/captures/" + name)
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := strings.Cut(string(b), "# ---- output ----\n")
	return out
}

func rpc(t *testing.T, s *Server, reqs ...map[string]any) []map[string]any {
	t.Helper()
	var in strings.Builder
	for i, r := range reqs {
		r["jsonrpc"] = "2.0"
		if !strings.HasPrefix(r["method"].(string), "notifications/") {
			r["id"] = i + 1
		}
		b, _ := json.Marshal(r)
		in.WriteString(string(b) + "\n")
	}
	pr, pw := io.Pipe()
	go func() { s.Serve(context.Background(), strings.NewReader(in.String()), pw); pw.Close() }()
	var out []map[string]any
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("bad response line %q: %v", sc.Text(), err)
		}
		out = append(out, m)
	}
	return out
}

func structured(t *testing.T, resp map[string]any) map[string]any {
	t.Helper()
	res, _ := resp["result"].(map[string]any)
	if res == nil || res["isError"] == true {
		t.Fatalf("tool call failed: %v", resp)
	}
	sc, _ := res["structuredContent"].(map[string]any)
	return sc
}

func TestProtocolAndTools(t *testing.T) {
	sim := capture(t, "local-simulate-only.txt")
	broadcast := false
	s := &Server{Engine: &diag.Engine{}, Version: "test",
		FixExec: func(ctx context.Context, argv []string, stdin io.Reader) (string, error) {
			if !strings.Contains(strings.Join(argv, " "), "-simulate only") {
				broadcast = true
			}
			return sim, nil
		}}
	resps := rpc(t, s,
		map[string]any{"method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}},
		map[string]any{"method": "notifications/initialized"},
		map[string]any{"method": "tools/list"},
		map[string]any{"method": "tools/call", "params": map[string]any{"name": "explain_output", "arguments": map[string]string{"output": capture(t, "local-addpkg-fee.txt")}}},
		map[string]any{"method": "tools/call", "params": map[string]any{"name": "fix_command", "arguments": map[string]string{"command": "gnokey maketx addpkg -pkgpath gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/run5/counter -pkgdir testdata/pkgs/counter -gas-fee 1000ugnot -gas-wanted 1000000 -chainid hangover-local -remote http://127.0.0.1:26657 hangover-test"}}},
	)
	byID := map[float64]map[string]any{}
	for _, r := range resps {
		if id, ok := r["id"].(float64); ok {
			byID[id] = r
		}
	}
	if info := byID[1]["result"].(map[string]any)["serverInfo"].(map[string]any); info["name"] != "hangover" {
		t.Errorf("serverInfo = %v", info)
	}
	tools := byID[3]["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, tl := range tools {
		names[tl.(map[string]any)["name"].(string)] = true
	}
	for _, n := range []string{"explain_tx", "explain_output", "fix_command"} {
		if !names[n] {
			t.Errorf("tool %s not listed", n)
		}
	}
	if d := structured(t, byID[4]); d["class"] != "insufficient_fee" {
		t.Errorf("explain_output class = %v", d["class"])
	}
	if r := structured(t, byID[5]); r["gas_wanted"] != float64(4350000) || r["max_deposit"] != float64(608000) {
		t.Errorf("fix_command sized %v / %v", r["gas_wanted"], r["max_deposit"])
	}
	if broadcast {
		t.Error("fix_command ran gnokey without -simulate only")
	}
	if _, ok := byID[2]; ok {
		t.Error("a notification got a response")
	}
}

func TestPrompts(t *testing.T) {
	s := &Server{Engine: &diag.Engine{}, Version: "test"}
	resps := rpc(t, s,
		map[string]any{"method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}},
		map[string]any{"method": "prompts/list"},
		map[string]any{"method": "prompts/get", "params": map[string]any{"name": "debug_gnokey_failure", "arguments": map[string]string{"command": "gnokey maketx call -func Tip"}}},
		map[string]any{"method": "prompts/get", "params": map[string]any{"name": "nope"}},
	)
	caps := resps[0]["result"].(map[string]any)["capabilities"].(map[string]any)
	if _, ok := caps["prompts"]; !ok {
		t.Errorf("initialize does not declare prompts: %v", caps)
	}
	list := resps[1]["result"].(map[string]any)["prompts"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "debug_gnokey_failure" {
		t.Fatalf("prompts/list = %v", list)
	}
	msgs := resps[2]["result"].(map[string]any)["messages"].([]any)
	m := msgs[0].(map[string]any)
	text := m["content"].(map[string]any)["text"].(string)
	if m["role"] != "user" || !strings.HasPrefix(text, AgentPrompt) || !strings.Contains(text, "gnokey maketx call -func Tip") {
		t.Errorf("prompts/get message = %v", m)
	}
	if e, _ := resps[3]["error"].(map[string]any); e == nil || e["code"] != float64(-32602) {
		t.Errorf("unknown prompt: %v", resps[3])
	}
}

func TestToolDocsMatch(t *testing.T) {
	if len(ToolDocs) != len(Tools) {
		t.Fatalf("%d tool docs for %d tools", len(ToolDocs), len(Tools))
	}
	for i, d := range ToolDocs {
		tool := Tools[i]
		if d.Name != tool["name"] {
			t.Errorf("doc %d is %s, tool is %v", i, d.Name, tool["name"])
		}
		required, _ := tool["inputSchema"].(map[string]any)["required"].([]string)
		for _, req := range required {
			if !strings.Contains(d.Inputs, "`"+req+"`") {
				t.Errorf("%s doc inputs %q miss required %q", d.Name, d.Inputs, req)
			}
		}
	}
	if !strings.Contains(ToolDocs[2].Returns, "never broadcasts") || !strings.Contains(Tools[2]["description"].(string), "Never broadcasts") {
		t.Error("fix_command must say it never broadcasts")
	}
}
