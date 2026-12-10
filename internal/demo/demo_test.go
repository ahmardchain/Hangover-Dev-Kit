package demo

import (
	"strings"
	"testing"
)

func TestCommandArgvUsesWhyFailDeposit(t *testing.T) {
	rendered := strings.Join([]string{
		"gnokey maketx call \\",
		"  -pkgpath gno.land/r/g1abc/bench \\",
		"  -func FillDummies \\",
		"  -max-deposit 608000ugnot \\",
		"  -simulate skip \\",
		"  whyfail-demo",
	}, "\n")
	// WhyFail's renderer drops -simulate; this fixture keeps a flag so the
	// parser is exercised. The deposit must be the one in the command.
	argv, err := commandArgv("/usr/bin/gnokey", rendered)
	if err != nil {
		t.Fatal(err)
	}
	if argv[0] != "/usr/bin/gnokey" {
		t.Fatalf("bin %q", argv[0])
	}
	got, ok := parseDeposit(argv)
	if !ok || got != "608000ugnot" {
		t.Fatalf("max-deposit %q, want the value WhyFail wrote", got)
	}
	if _, err := commandArgv("gnokey", "hangover fix -- gnokey maketx call"); err == nil {
		t.Fatal("a non-maketx command was accepted")
	}
}

func TestScrubDropsMnemonicLines(t *testing.T) {
	got := scrub("node ready\nmnemonic: alpha beta gamma\nlistening")
	if strings.Contains(strings.ToLower(got), "mnemonic") || strings.Contains(got, "alpha") {
		t.Fatalf("secret survived scrub: %q", got)
	}
	if !strings.Contains(got, "node ready") || !strings.Contains(got, "[redacted]") {
		t.Fatalf("scrub changed the rest: %q", got)
	}
}

func parseDeposit(argv []string) (string, bool) {
	for i := 0; i < len(argv)-1; i++ {
		if argv[i] == "-max-deposit" {
			return argv[i+1], true
		}
	}
	return "", false
}
