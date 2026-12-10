package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func captureOut(t *testing.T, name string) string {
	b, err := os.ReadFile("../../corpus/captures/" + name)
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ := strings.Cut(string(b), "# ---- output ----\n")
	return out
}

func TestExplainJSONAndExitCodes(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"explain", "--offline", "--json"}, strings.NewReader(captureOut(t, "local-addpkg-deposit.txt")), &out, &errb)
	if code != 1 {
		t.Errorf("exit = %d, want 1 for a diagnosed failure (stderr %s)", code, errb.String())
	}
	var d map[string]any
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatalf("--json output is not JSON: %v\n%s", err, out.String())
	}
	if d["class"] != "storage_deposit_cap" || d["label"] != "verified" {
		t.Errorf("class/label = %v/%v", d["class"], d["label"])
	}

	out.Reset()
	if code := run([]string{"explain", "--offline", "--json"}, strings.NewReader(captureOut(t, "local-addpkg-ok.txt")), &out, &errb); code != 0 {
		t.Errorf("exit = %d for a successful run, want 0", code)
	}
	if code := run([]string{"nosuchcmd"}, strings.NewReader(""), &out, &errb); code != 2 {
		t.Errorf("exit = %d for a bad subcommand, want 2", code)
	}
}

func TestTxRefusesOffline(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"tx", "--offline", "abc"}, strings.NewReader(""), &out, &errb); code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
}

func TestLoopUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"deploy", "hangover-test"},                 // no -pkgdir/-pkgpath
		{"deploy", "-pkgdir", "d", "-pkgpath", "p"}, // no key
		{"call", "gno.land/r/x/y.F"},                // no key
		{"call", "NotAPath", "k"},                   // bad target
		{"watch"},                                   // no path
		{"doctor", "a", "b"},                        // two keys
	} {
		var out, errb bytes.Buffer
		if code := run(args, strings.NewReader(""), &out, &errb); code != 2 {
			t.Errorf("%q: exit %d, want 2 (%s)", args, code, errb.String())
		}
	}
}
