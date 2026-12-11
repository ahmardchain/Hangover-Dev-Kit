package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ahmardchain/hangover/internal/demo"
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
		Class         string `json:"class"`
		Label         string `json:"label"`
		Fix           string `json:"fix"`
		Command       string `json:"command"`
		ChainError    string `json:"chain_error"`
		FailedTx      string `json:"failed_tx"`
		OKTx          string `json:"ok_tx"`
		Summary       string `json:"summary"`
		GasUsed       int64  `json:"gas_used"`
		ResendDeposit string `json:"resend_deposit"`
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
	if res.ResendDeposit == "" || res.ResendDeposit == "1000ugnot" || !strings.Contains(res.Command, res.ResendDeposit) {
		t.Fatalf("resend deposit %q is not WhyFail's command:\n%s", res.ResendDeposit, res.Command)
	}
	if strings.Contains(errb.String(), "resending") {
		t.Fatalf("resend line was printed before the diagnosis:\n%s", errb.String())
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

func TestWhyFailTextOrder(t *testing.T) {
	var b bytes.Buffer
	writeDemoText(&b, &demo.Result{
		Class:         "storage_deposit_cap",
		Label:         "verified",
		Fix:           "Set -max-deposit to 348000ugnot",
		ChainError:    "not enough deposit to cover the storage usage: requires 289300ugnot for 2893 bytes",
		FailedTx:      "failedhash",
		OKTx:          "okhash",
		GasUsed:       4251143,
		ResendDeposit: "348000ugnot",
		Summary:       "before: rejected storage_deposit_cap  after: OK tx okhash gas 4251143",
	}, true)
	s := b.String()
	order := []string{
		"---- chain ----",
		"not enough deposit",
		"---- whyfail ----",
		"class: storage_deposit_cap",
		"label: verified",
		"fix: Set -max-deposit to 348000ugnot",
		"---- resend ----",
		"resending with -max-deposit 348000ugnot",
		"OK",
		"TX HASH: okhash",
		"GAS USED: 4251143",
		"before: rejected storage_deposit_cap  after: OK tx okhash gas 4251143",
	}
	at := 0
	for _, part := range order {
		i := strings.Index(s[at:], part)
		if i < 0 {
			t.Fatalf("missing %q after %d:\n%s", part, at, s)
		}
		at += i + len(part)
	}
}

func TestWhyFailPanelKeepsTheFacts(t *testing.T) {
	var b bytes.Buffer
	writeDemoPanel(&b, &demo.Result{
		Class:         "storage_deposit_cap",
		Label:         "verified",
		Fix:           "Set -max-deposit to 348000ugnot",
		ChainError:    "not enough deposit to cover the storage usage: requires 289300ugnot for 2893 bytes",
		FailedTx:      "failedhash",
		OKTx:          "okhash",
		GasUsed:       4251143,
		ResendDeposit: "348000ugnot",
		Summary:       "before: rejected storage_deposit_cap  after: OK tx okhash gas 4251143",
	}, true)
	s := b.String()
	order := []string{"chain rejected", "not enough deposit", "failedhash", "╭", "WhyFail — storage_deposit_cap",
		"✔ verified", "How to fix", "Set -max-deposit to 348000ugnot", "╰",
		"\x1b[32m╭", "Fixed — storage_deposit_cap", "✓ fixed", "348000ugnot", "okhash", "gas used:", "4251143", "\x1b[32m╰", "before: rejected storage_deposit_cap  after: OK tx okhash gas 4251143"}
	at := 0
	for _, part := range order {
		i := strings.Index(s[at:], part)
		if i < 0 {
			t.Fatalf("missing %q after %d:\n%s", part, at, s)
		}
		at += i + len(part)
	}
}

func TestColorOffWithoutTerminalOrWithNoColor(t *testing.T) {
	var b bytes.Buffer
	if colorOn(&b, common{}) {
		t.Error("colour on for a buffer")
	}
	t.Setenv("NO_COLOR", "1")
	if colorOn(os.Stdout, common{}) {
		t.Error("colour on with NO_COLOR set")
	}
}

func TestWhyFailPanelDiagnoseOnlyHasNoGreenPanel(t *testing.T) {
	var b bytes.Buffer
	writeDemoPanel(&b, &demo.Result{Class: "storage_deposit_cap", Label: "verified", Fix: "f",
		ChainError: "e", Summary: "before: rejected storage_deposit_cap  after: not sent (diagnose only)"}, false)
	if strings.Contains(b.String(), "Fixed —") || strings.Contains(b.String(), "\x1b[32m╭") {
		t.Fatalf("nothing was fixed, so no green panel:\n%s", b.String())
	}
}
