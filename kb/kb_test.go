package kb

import (
	"os"
	"testing"
)

// Every migration's error regexp must match the real error captured from
// its broken example, and its fixed example must exist.
func TestMigrationsMatchTheirCapturedErrors(t *testing.T) {
	if len(Migrations()) == 0 {
		t.Fatal("no migrations loaded")
	}
	for _, m := range Migrations() {
		if m.Error == "" {
			t.Errorf("%s: no captured error", m.ID)
			continue
		}
		got := MatchError(m.Error)
		found := false
		for _, g := range got {
			found = found || g.ID == m.ID
		}
		if !found {
			t.Errorf("%s: does not match its own captured error %q", m.ID, m.Error)
		}
		for _, dir := range []string{m.Broken, m.Fixed} {
			if dir == "" {
				continue
			}
			if _, err := os.Stat("../" + dir); err != nil {
				t.Errorf("%s: %v", m.ID, err)
			}
		}
	}
}

func TestScanImportsFindsStd(t *testing.T) {
	hits := ScanImports(map[string]string{"a.gno": "package a\n\nimport (\n\t\"std\"\n\t\"strings\"\n)\n"})
	if len(hits) == 0 {
		t.Fatal("removed import std not reported")
	}
}
