// Package render prints a diagnosis for a terminal.
package render

import (
	"fmt"
	"github.com/ahmardchain/hangover/internal/casebook"
	"github.com/ahmardchain/hangover/internal/gnokey"
	"io"
	"strings"

	"github.com/ahmardchain/hangover/internal/diag"
)

// Options control text output.
type Options struct {
	Proof bool // print the curl behind each fact
	Color bool
}

func (o Options) c(code, s string) string {
	if !o.Color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// Text writes a human-readable diagnosis.
func Text(w io.Writer, d diag.Diagnosis, o Options) {
	label := o.c("32", "✔ verified")
	if d.Label == diag.Inferred {
		label = o.c("33", "~ inferred ("+d.Confidence+" confidence)")
	}
	if d.Class == diag.Success {
		label = o.c("32", "✔ verified")
	}
	fmt.Fprintf(w, "%s  %s\n", o.c("1", "cause: "+string(d.Class)), label)
	fmt.Fprintf(w, "       %s\n", d.Title)
	in := d.Input
	var ctx []string
	if in.TxHash != "" {
		ctx = append(ctx, "tx "+in.TxHash)
	}
	if in.Height > 0 {
		ctx = append(ctx, fmt.Sprintf("height %d", in.Height))
	}
	if in.MsgType != "" {
		ctx = append(ctx, in.MsgType)
	}
	if in.PkgPath != "" {
		p := in.PkgPath
		if in.Func != "" {
			p += "." + in.Func
		}
		ctx = append(ctx, p)
	}
	if len(ctx) > 0 {
		fmt.Fprintf(w, "       %s\n", o.c("2", strings.Join(ctx, " · ")))
	}
	fmt.Fprintln(w)
	section(w, o, "why", d.Explanation)
	if d.Panic != nil && len(d.Panic.Frames) > 0 {
		var b strings.Builder
		for i, f := range d.Panic.Frames {
			if i >= 4 {
				break
			}
			fmt.Fprintf(&b, "%s at %s/%s:%d\n", f.Func, f.Pkg, f.File, f.Line)
		}
		section(w, o, "stack", strings.TrimRight(b.String(), "\n"))
	}
	if d.Source != nil && len(d.Source.Lines) > 0 {
		var b strings.Builder
		for i, l := range d.Source.Lines {
			n := d.Source.First + i
			mark := "  "
			if n == d.Source.Line {
				mark = "> "
			}
			fmt.Fprintf(&b, "%s%4d | %s\n", mark, n, l)
		}
		if d.Source.URL != "" {
			b.WriteString(d.Source.URL)
		}
		section(w, o, "source", strings.TrimRight(b.String(), "\n"))
	}
	if len(d.Compile) > 0 {
		var b strings.Builder
		for _, c := range d.Compile {
			fmt.Fprintf(&b, "%s:%d:%d: %s\n", c.File, c.Line, c.Col, c.Msg)
		}
		section(w, o, "compile errors", strings.TrimRight(b.String(), "\n"))
	}
	section(w, o, "fix", d.Fix)
	if d.Command != "" {
		cmd := d.Command
		if d.CommandNote != "" {
			cmd += "\n" + o.c("2", "# "+d.CommandNote)
		}
		section(w, o, "command", cmd)
	}
	if d.Casebook != nil {
		section(w, o, "casebook", fmt.Sprintf("#%d, %d votes, community-written (not verified by Hangover)\n%s\nfix: %s",
			d.Casebook.ID, d.Casebook.Votes, d.Casebook.Explanation, d.Casebook.Fix))
	} else if d.Class == diag.Panic || d.Class == diag.Unknown {
		section(w, o, "casebook", "no entry yet for this failure; once you know the cause, share it:\n"+
			"gnokey maketx call -pkgpath "+casebook.DefaultPath+" -func Add \\\n"+
			"  -args "+gnokey.Quote(d.Signature)+" \\\n"+
			"  -args '<what it means>' -args '<how to fix it>' \\\n"+
			"  -gas-fee 10000ugnot -gas-wanted 10000000 -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 <your-key>")
	}
	if len(d.Facts) > 0 {
		var b strings.Builder
		for _, f := range d.Facts {
			fmt.Fprintf(&b, "• %s\n", f.Text)
			if o.Proof && f.Proof != nil {
				fmt.Fprintf(&b, "  %s\n", o.c("2", "$ "+f.Proof.Curl))
			}
		}
		section(w, o, "facts", strings.TrimRight(b.String(), "\n"))
	}
	if d.Class == diag.Unknown && d.RawError != "" {
		section(w, o, "chain said", d.RawError)
	}
}

func section(w io.Writer, o Options, name, body string) {
	if strings.TrimSpace(body) == "" {
		return
	}
	fmt.Fprintf(w, "%s\n", o.c("1;36", name))
	for _, l := range strings.Split(body, "\n") {
		fmt.Fprintf(w, "  %s\n", l)
	}
	fmt.Fprintln(w)
}
