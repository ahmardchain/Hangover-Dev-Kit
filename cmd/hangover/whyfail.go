package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/ahmardchain/hangover/internal/demo"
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
	} else {
		fmt.Fprintln(stdout, "---- chain ----")
		fmt.Fprintln(stdout, res.ChainError)
		if res.FailedTx != "" {
			fmt.Fprintln(stdout, "tx", res.FailedTx)
		}
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "---- whyfail ----")
		fmt.Fprintln(stdout, "class:", res.Class)
		fmt.Fprintln(stdout, "label:", res.Label)
		fmt.Fprintln(stdout, "fix:", res.Fix)
		if apply {
			fmt.Fprintln(stdout)
			fmt.Fprintln(stdout, "---- resend ----")
			fmt.Fprintln(stdout, "OK")
			fmt.Fprintln(stdout, "TX HASH:", res.OKTx)
			fmt.Fprintf(stdout, "GAS USED: %d\n", res.GasUsed)
		}
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, res.Summary)
	}
	if apply {
		return 0
	}
	return 1
}
