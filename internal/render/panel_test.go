package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ahmardchain/hangover/internal/diag"
)

func sample() diag.Diagnosis {
	return diag.Diagnosis{
		Class:       diag.StorageDeposit,
		Label:       diag.Verified,
		Title:       "the storage deposit needed is above -max-deposit",
		Explanation: "The package needs 2893 bytes of storage, which costs 289300ugnot, but -max-deposit allowed only 1000ugnot.",
		Fix:         "Set -max-deposit to 348000ugnot (289,300 × 120% headroom), or store less.",
		Input:       diag.InputSummary{TxHash: "lr/h4+XI6vHhWuZDPlT6YrYDYBx3oZf4qOMHXNcOTJ0="},
	}
}

func TestTextPlainHasNoPanel(t *testing.T) {
	var b bytes.Buffer
	Text(&b, sample(), Options{})
	s := b.String()
	if strings.ContainsAny(s, "╭│╰\x1b") {
		t.Fatalf("plain output must stay free of borders and colour codes:\n%s", s)
	}
	if !strings.HasPrefix(s, "cause: storage_deposit_cap  ✔ verified\n") {
		t.Fatalf("plain header changed:\n%s", s)
	}
}

func TestTextColorPanelIsClosedAndAligned(t *testing.T) {
	var b bytes.Buffer
	Text(&b, sample(), Options{Color: true})
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if !strings.Contains(lines[0], "╭") || !strings.Contains(lines[0], "Hangover — tx lr/h4+XI6vHhWuZD…") {
		t.Fatalf("top edge = %q", lines[0])
	}
	if !strings.Contains(lines[len(lines)-1], "╰") {
		t.Fatalf("bottom edge = %q", lines[len(lines)-1])
	}
	for _, l := range lines {
		if n := visibleLen(l); n != width {
			t.Errorf("line is %d cells, want %d: %q", n, width, l)
		}
	}
	for _, want := range []string{"✗ storage_deposit_cap", "✔ verified", "fix", "348000ugnot"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("panel lacks %q", want)
		}
	}
}

func TestBoxKeepsLongLinesWhole(t *testing.T) {
	var b bytes.Buffer
	long := strings.Repeat("x", 120)
	Box(&b, "t", "31", []string{"short", long}, 40)
	if !strings.Contains(b.String(), long) {
		t.Fatal("a long line was cut; commands must stay copyable")
	}
}

func TestClassesTableAndPlain(t *testing.T) {
	var plain, fancy bytes.Buffer
	Classes(&plain, Options{})
	Classes(&fancy, Options{Color: true})
	if got := strings.Count(plain.String(), "\n"); got != len(diag.Classes) {
		t.Errorf("plain classes has %d lines, want %d", got, len(diag.Classes))
	}
	f := fancy.String()
	for _, k := range diag.Classes {
		if !strings.Contains(f, string(k.Class)) || !strings.Contains(f, k.Title) {
			t.Errorf("table lacks %s", k.Class)
		}
	}
	var widths []int
	for _, l := range strings.Split(f, "\n") {
		if strings.HasPrefix(l, "┏") || strings.HasPrefix(l, "│") || strings.HasPrefix(l, "└") {
			widths = append(widths, visibleLen(l))
		}
	}
	for _, n := range widths {
		if n != widths[0] {
			t.Fatalf("table rows are not aligned: %v", widths)
		}
	}
}

func TestTextSuccessPanelIsGreen(t *testing.T) {
	d := sample()
	d.Class = diag.Success
	var b bytes.Buffer
	Text(&b, d, Options{Color: true})
	s := b.String()
	if !strings.HasPrefix(s, "\x1b[32m╭") || strings.Contains(s, "\x1b[31m╭") {
		t.Fatalf("a success must be drawn in a green panel:\n%q", s[:40])
	}
}
