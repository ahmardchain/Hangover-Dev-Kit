package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ahmardchain/hangover/internal/diag"
)

func TestPanelNoColorHasNoANSI(t *testing.T) {
	var b bytes.Buffer
	Panel(&b, diag.Diagnosis{
		Class:       diag.StorageDeposit,
		Title:       "the storage deposit needed is above -max-deposit",
		Label:       diag.Verified,
		Explanation: "not enough deposit to cover the storage usage",
		Fix:         "Set -max-deposit to 348000ugnot",
		Command:     "gnokey maketx call -max-deposit 348000ugnot",
	}, Options{Width: 72})
	s := b.String()
	if strings.Contains(s, "\x1b") {
		t.Fatalf("NO_COLOR panel contains ANSI:\n%s", s)
	}
	for _, want := range []string{"✗ storage_deposit_cap", "What happened", "How to fix", "348000ugnot", "╭", "╯"} {
		if !strings.Contains(s, want) {
			t.Errorf("panel lacks %q:\n%s", want, s)
		}
	}
}

func TestPanelColorUsesRedAndGreen(t *testing.T) {
	var b bytes.Buffer
	Panel(&b, diag.Diagnosis{
		Class:       diag.StorageDeposit,
		Label:       diag.Verified,
		Explanation: "rejected",
		Fix:         "raise the cap",
		Command:     "gnokey maketx call",
	}, Options{Color: true, Width: 72})
	s := b.String()
	if !strings.Contains(s, "\x1b[") {
		t.Fatalf("color panel has no ANSI color:\n%s", s)
	}
	if strings.Contains(s, "\x1b[38;2;") {
		t.Fatalf("color panel used truecolor, which a terminal theme cannot remap:\n%s", s)
	}
	if !strings.Contains(s, "What happened") || !strings.Contains(s, "How to fix") || !strings.Contains(s, "gnokey maketx call") {
		t.Fatalf("color panel dropped the diagnosis:\n%s", s)
	}
}

func TestOKPanelIsDistinct(t *testing.T) {
	var b bytes.Buffer
	Show(&b, Box{Title: "✔ OK", Tone: "ok", Blocks: []Block{{Body: "TX HASH: abc\nGAS USED: 12"}}}, Options{Color: true, Width: 60})
	if !strings.Contains(b.String(), "✔ OK") || !strings.Contains(b.String(), "TX HASH: abc") {
		t.Fatalf("%s", b.String())
	}
}

func TestClassesAndChecksNoColor(t *testing.T) {
	var b bytes.Buffer
	Classes(&b, [][2]string{{"out_of_gas", "the transaction ran out of gas"}, {"unknown", "no rule matched"}}, Options{Width: 72})
	Checks(&b, "hangover doctor: dev via http://127.0.0.1:1", "1 check(s) failed: fix them before you deploy.", []Check{
		{Mark: "ok", Name: "chain id", Text: "the node is dev"},
		{Mark: "fail", Name: "key", Text: "no key named missing"},
	}, Options{Width: 72})
	s := b.String()
	if strings.Contains(s, "\x1b") {
		t.Fatalf("plain tables contain ANSI:\n%s", s)
	}
	for _, want := range []string{"out_of_gas", "✔", "✗", "no key named missing", "1 check(s) failed"} {
		if !strings.Contains(s, want) {
			t.Errorf("tables lack %q:\n%s", want, s)
		}
	}
}
