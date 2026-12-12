package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/ahmardchain/hangover/internal/demo"
	"github.com/ahmardchain/hangover/internal/render"
)

func runWhyFail(ctx context.Context, args []string, stdout, stderr io.Writer, c common) int {
	fs := flag.NewFlagSet("whyfail", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c.register(fs)
	var (
		demoMode bool
		apply    bool
		gnokey   string
		gnodev   string
	)
	fs.BoolVar(&demoMode, "demo", false, "run the local gnodev FillDummies demo")
	fs.BoolVar(&apply, "fix", false, "with --demo, resend the call using WhyFail's computed -max-deposit")
	fs.StringVar(&gnokey, "gnokey", "", "gnokey binary (default PATH or $HANGOVER_GNOKEY)")
	fs.StringVar(&gnodev, "gnodev", "", "gnodev binary (default PATH or $HANGOVER_GNODEV)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !demoMode || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: hangover whyfail --demo [--fix]")
		return 2
	}
	res, err := demo.Run(ctx, demo.Options{
		Apply:  apply,
		Gnokey: gnokey,
		Gnodev: gnodev,
		Stderr: stderr,
	})
	if err != nil {
		fmt.Fprintln(stderr, "hangover:", err)
		return 2
	}
	if c.json {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
	} else if colorOn(stdout, c) {
		writeDemoPanel(stdout, res, apply)
	} else {
		writeDemoText(stdout, res, apply)
	}
	if apply {
		return 0
	}
	return 1
}

// writeDemoText prints the demo in the order a person reads it: the chain
// rejection, the WhyFail diagnosis, then the resend. Progress on stderr
// (gnodev ready, the low-deposit send) is already on screen by then.
func writeDemoText(w io.Writer, res *demo.Result, apply bool) {
	fmt.Fprintln(w, "---- chain ----")
	fmt.Fprintln(w, res.ChainError)
	if res.FailedTx != "" {
		fmt.Fprintln(w, "tx", res.FailedTx)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "---- whyfail ----")
	fmt.Fprintln(w, "class:", res.Class)
	fmt.Fprintln(w, "label:", res.Label)
	fmt.Fprintln(w, "fix:", res.Fix)
	if apply {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "---- resend ----")
		fmt.Fprintf(w, "resending with -max-deposit %s\n", res.ResendDeposit)
		fmt.Fprintln(w, "OK")
		fmt.Fprintln(w, "TX HASH:", res.OKTx)
		fmt.Fprintf(w, "GAS USED: %d\n", res.GasUsed)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, res.Summary)
}

// writeDemoPanel is writeDemoText for a colour terminal: the same facts, with
// the WhyFail diagnosis in a red panel and, once the resend works, a green
// "Fixed" panel.
func writeDemoPanel(w io.Writer, res *demo.Result, apply bool) {
	red, green, dim := "\x1b[31m", "\x1b[32m", "\x1b[2m"
	bold, reset := "\x1b[1m", "\x1b[0m"
	fmt.Fprintf(w, "%s✗ chain rejected the call%s\n", red, reset)
	fmt.Fprintln(w, res.ChainError)
	if res.FailedTx != "" {
		fmt.Fprintf(w, "%stx: %s%s\n", dim, res.FailedTx, reset)
	}
	lines := []string{
		fmt.Sprintf("%s%s✗ %s%s  %s", bold, red, res.Class, reset, labelText(res.Label)),
		"",
		bold + "How to fix" + reset,
		res.Fix,
	}
	render.Box(w, "WhyFail — "+res.Class, "31", lines, 100)
	if apply {
		// The resend worked: the fixed result gets a green panel.
		fixed := []string{
			fmt.Sprintf("%s%s✓ fixed%s  resent with -max-deposit %s%s%s", bold, green, reset, bold, res.ResendDeposit, reset),
			"",
			fmt.Sprintf("%stx:%s %s", dim, reset, res.OKTx),
			fmt.Sprintf("%sgas used:%s %d", dim, reset, res.GasUsed),
		}
		render.Box(w, "Fixed — "+res.Class, "32", fixed, 100)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, res.Summary)
}

func labelText(label string) string {
	if label == "verified" {
		return "\x1b[32m✔ verified\x1b[0m"
	}
	return "\x1b[33m~ " + label + "\x1b[0m"
}
