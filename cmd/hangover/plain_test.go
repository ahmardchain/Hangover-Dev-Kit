package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/render"
)

// TestPipedOutputUnchanged locks the human-readable bytes a pipe or a
// redirect sees. The GitHub Action and the existing tests depend on this
// staying free of panels and ANSI color.
func TestPipedOutputUnchanged(t *testing.T) {
	text := captureOut(t, "onyx-call-parked.txt")
	var out, errb bytes.Buffer
	code := run([]string{"explain", "--offline", "--no-color"}, strings.NewReader(text), &out, &errb)
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, errb.String())
	}
	d := (&diag.Engine{}).Diagnose(t.Context(), diag.FailureFromOutput(text, nil))
	var want bytes.Buffer
	render.Text(&want, d, render.Options{})
	if out.String() != want.String() {
		t.Fatalf("piped explain changed\n--- got ---\n%s\n--- want ---\n%s", out.String(), want.String())
	}
	if strings.Contains(out.String(), "\x1b") || strings.Contains(out.String(), "╭") || strings.Contains(out.String(), "What happened") {
		t.Fatalf("piped explain picked up TTY framing:\n%s", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"classes"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("classes exit %d", code)
	}
	var classWant strings.Builder
	for _, k := range diag.Classes {
		fmt.Fprintf(&classWant, "%-24s %s\n", k.Class, k.Title)
	}
	if out.String() != classWant.String() {
		t.Fatalf("piped classes changed\n--- got ---\n%s\n--- want ---\n%s", out.String(), classWant.String())
	}
	if strings.Contains(out.String(), "╭") || strings.Contains(out.String(), "\x1b") {
		t.Fatalf("piped classes picked up TTY framing:\n%s", out.String())
	}

	// NO_COLOR must not leak into a pipe either. A pipe is not a TTY, so the
	// flag and the variable both leave the plain renderer in place.
	t.Setenv("NO_COLOR", "1")
	out.Reset()
	code = run([]string{"explain", "--offline"}, strings.NewReader(text), &out, &errb)
	if code != 1 || out.String() != want.String() {
		t.Fatalf("NO_COLOR pipe changed explain\n%s", out.String())
	}
}

func TestJSONStillMachineReadable(t *testing.T) {
	text := captureOut(t, "local-addpkg-fee.txt")
	var out, errb bytes.Buffer
	code := run([]string{"explain", "--offline", "--json"}, strings.NewReader(text), &out, &errb)
	if code != 1 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	if !strings.HasPrefix(out.String(), "{") || strings.Contains(out.String(), "What happened") {
		t.Fatalf("json output changed:\n%s", out.String())
	}
}
