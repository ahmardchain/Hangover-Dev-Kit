package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// TestWhyFailDemoE2E runs the demo against a real gnodev node. The default
// `go test` job skips it: that job does not install gnodev. The gno CI job
// installs gnokey and gnodev at the release Onyx runs and runs this test.
func TestWhyFailDemoE2E(t *testing.T) {
	if _, err := exec.LookPath("gnodev"); err != nil {
		t.Skip("gnodev not on PATH")
	}
	if _, err := exec.LookPath("gnokey"); err != nil {
		t.Skip("gnokey not on PATH")
	}
	var out, errb bytes.Buffer
	code := run([]string{"whyfail", "--demo", "--fix", "--json"}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d\nstderr:\n%s\nstdout:\n%s", code, errb.String(), out.String())
	}
	if strings.Contains(strings.ToLower(out.String()+errb.String()), "mnemonic") {
		t.Fatalf("output included a mnemonic:\n%s\n%s", out.String(), errb.String())
	}
	var res struct {
		Class      string `json:"class"`
		Label      string `json:"label"`
		Fix        string `json:"fix"`
		Command    string `json:"command"`
		ChainError string `json:"chain_error"`
		FailedTx   string `json:"failed_tx"`
		OKTx       string `json:"ok_tx"`
		Summary    string `json:"summary"`
		GasUsed    int64  `json:"gas_used"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if res.Class != "storage_deposit_cap" || res.Label != "verified" {
		t.Fatalf("class/label %s/%s", res.Class, res.Label)
	}
	if !strings.Contains(res.ChainError, "not enough deposit") {
		t.Fatalf("chain error %q", res.ChainError)
	}
	if !strings.Contains(res.Fix, "-max-deposit") {
		t.Fatalf("fix %q", res.Fix)
	}
	if !strings.Contains(res.Command, "-max-deposit") || strings.Contains(res.Command, "-max-deposit 1000ugnot") {
		t.Fatalf("command still has the failing cap or no cap:\n%s", res.Command)
	}
	if res.OKTx == "" || res.GasUsed <= 0 {
		t.Fatalf("success tx %q gas %d", res.OKTx, res.GasUsed)
	}
	if !strings.Contains(res.Summary, "after: OK tx "+res.OKTx) {
		t.Fatalf("summary %q", res.Summary)
	}

	out.Reset()
	errb.Reset()
	code = run([]string{"whyfail", "--demo", "--json"}, strings.NewReader(""), &out, &errb)
	if code != 1 {
		t.Fatalf("diagnose-only exit %d, want 1\n%s", code, errb.String())
	}
	var diagOnly struct {
		Class   string `json:"class"`
		OKTx    string `json:"ok_tx"`
		GasUsed int64  `json:"gas_used"`
	}
	if err := json.Unmarshal(out.Bytes(), &diagOnly); err != nil {
		t.Fatal(err)
	}
	if diagOnly.Class != "storage_deposit_cap" || diagOnly.OKTx != "" || diagOnly.GasUsed != 0 {
		t.Fatalf("diagnose-only sent a tx: %+v", diagOnly)
	}
}
