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
	} else if isTerminal(stdout) {
		writeDemoPanels(stdout, res, apply, wantColor(stdout, c))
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

// writeDemoPanels is the TTY form of writeDemoText: the same facts, in a
// bordered panel. Piped output stays with writeDemoText.
func writeDemoPanels(w io.Writer, res *demo.Result, apply, color bool) {
	o := render.Options{Color: color}
	happened := res.ChainError
	if res.FailedTx != "" {
		happened += "\ntx " + res.FailedTx
	}
	blocks := []render.Block{{Heading: "What happened", Body: happened}}
	if res.Fix != "" {
		blocks = append(blocks, render.Block{Heading: "How to fix", Body: res.Fix})
	}
	if res.Command != "" {
		heading := ""
		if res.Fix == "" {
			heading = "How to fix"
		}
		blocks = append(blocks, render.Block{Heading: heading, Body: res.Command, Command: true})
	}
	render.Show(w, render.Box{
		Title:  "✗ " + res.Class,
		Tone:   "fail",
		Label:  res.Label,
		Blocks: blocks,
	}, o)
	if apply {
		render.Show(w, render.Box{
			Title: "✔ OK",
			Tone:  "ok",
			Blocks: []render.Block{{
				Body: fmt.Sprintf("resending with -max-deposit %s\nTX HASH: %s\nGAS USED: %d", res.ResendDeposit, res.OKTx, res.GasUsed),
			}},
		}, o)
	}
	fmt.Fprintln(w, res.Summary)
}
