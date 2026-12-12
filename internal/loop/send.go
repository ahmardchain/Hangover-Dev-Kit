package loop

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/fix"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

// Step is one stage of a deploy or call, for --json and MCP.
type Step struct {
	At     string `json:"at"`
	Stage  string `json:"stage"` // sized | confirm | sent | status | live
	Detail string `json:"detail"`
}

// Outcome of deploy or call.
type Outcome struct {
	// Stage reached: "sized" (not sent), "declined", "failed", "sent",
	// "parked" (deploy: sent, not yet enabled), "live".
	Stage   string          `json:"stage"`
	Sized   *fix.Result     `json:"sized,omitempty"`
	Command string          `json:"command,omitempty"`
	Sent    string          `json:"sent,omitempty"` // gnokey's output
	TxHash  string          `json:"tx_hash,omitempty"`
	Height  int64           `json:"height,omitempty"`
	Steps   []Step          `json:"steps"`
	Failure *diag.Diagnosis `json:"diagnosis,omitempty"`
	// Live is the final package check (deploy).
	Live *diag.Diagnosis `json:"live,omitempty"`
}

// SendOptions control broadcasting.
type SendOptions struct {
	// Yes broadcasts without asking. Otherwise Confirm must say yes.
	Yes     bool
	Confirm Confirm
	// Progress, when set, receives each step as it happens.
	Progress io.Writer
	// Wait bounds how long deploy waits for the package to be enabled
	// (default 10 minutes; 0 with NoWait skips waiting).
	Wait   time.Duration
	NoWait bool
	Poll   time.Duration
}

func (e *Env) step(o *Outcome, so SendOptions, stage, format string, a ...any) {
	s := Step{At: stamp(e.Now()), Stage: stage, Detail: fmt.Sprintf(format, a...)}
	o.Steps = append(o.Steps, s)
	if so.Progress != nil {
		fmt.Fprintf(so.Progress, "%s  %-7s %s\n", s.At, s.Stage, s.Detail)
	}
}

// DeployOptions for `hangover deploy`.
type DeployOptions struct {
	Target
	PkgDir, PkgPath string
}

// Deploy sizes an addpkg with a simulation, asks, broadcasts it once, waits
// for the package to be enabled (inert policy) and confirms it is live. On
// any failure the outcome carries Hangover's diagnosis.
func (e *Env) Deploy(ctx context.Context, o DeployOptions, so SendOptions) (*Outcome, error) {
	e.Defaults()
	if o.PkgDir == "" || o.PkgPath == "" || o.Key == "" {
		return nil, fmt.Errorf("deploy needs -pkgdir, -pkgpath and a key name")
	}
	t := e.target(o.Target)
	argv := append([]string{t.Gnokey, "maketx", "addpkg", "-pkgpath", o.PkgPath, "-pkgdir", o.PkgDir,
		"-gas-fee", "10000ugnot", "-gas-wanted", "10000000"}, t.maketxTail()...)
	out, err := e.sizeConfirmSend(ctx, argv, t, so, "addpkg "+Short(o.PkgPath))
	if err != nil || out.Stage != "sent" {
		return out, err
	}
	if so.NoWait {
		out.Stage = "parked"
		return out, nil
	}
	w, err := e.Watch(ctx, WatchOptions{Target: t, PkgPath: o.PkgPath, Timeout: orDur(so.Wait, 10*time.Minute), Interval: orDur(so.Poll, 15*time.Second)}, so.Progress)
	if err != nil {
		return out, err
	}
	for _, s := range w.Steps {
		out.Steps = append(out.Steps, Step{At: s.At, Stage: "status", Detail: s.Status})
	}
	switch w.Final {
	case "live":
		d, err := PkgStatus(ctx, e.engineFor(t), o.PkgPath)
		if err == nil {
			out.Live = &d
		}
		out.Stage = "live"
		e.step(out, so, "live", "✔ %s is live", Short(o.PkgPath))
	default:
		out.Stage = "parked"
		e.step(out, so, "parked", "%s is still %s after %s: on %s an approver enables new packages; keep waiting with `hangover watch %s`", Short(o.PkgPath), w.Final, orDur(so.Wait, 10*time.Minute), t.ChainID, o.PkgPath)
	}
	return out, nil
}

// CallOptions for `hangover call`.
type CallOptions struct {
	Target
	PkgPath, Func string
	Args          []string
	Send          string // -send coins, optional
}

var reAddrIn = regexp.MustCompile(`g1[0-9a-z]{38}`)

// Short abbreviates addresses in a package path for progress lines
// (g1ktg9s…zgzr → g1ktg…zgzr); JSON output keeps the full path.
func Short(s string) string {
	return reAddrIn.ReplaceAllStringFunc(s, func(a string) string { return a[:5] + "…" + a[len(a)-4:] })
}

// SplitTarget splits "gno.land/r/x/y.Func" into path and function.
func SplitTarget(s string) (string, string, error) {
	i := strings.LastIndex(s, ".")
	if i <= 0 || i == len(s)-1 || !strings.Contains(s[:i], "/") {
		return "", "", fmt.Errorf("want PKGPATH.Func, e.g. gno.land/r/demo/counter.Increment; got %q", s)
	}
	return s[:i], s[i+1:], nil
}

// Call sizes a MsgCall with a simulation, asks, broadcasts it once, and on
// failure returns the diagnosis (whyfail decoded, casebook consulted).
func (e *Env) Call(ctx context.Context, o CallOptions, so SendOptions) (*Outcome, error) {
	e.Defaults()
	if o.PkgPath == "" || o.Func == "" || o.Key == "" {
		return nil, fmt.Errorf("call needs PKGPATH.Func and a key name")
	}
	t := e.target(o.Target)
	argv := []string{t.Gnokey, "maketx", "call", "-pkgpath", o.PkgPath, "-func", o.Func}
	for _, a := range o.Args {
		argv = append(argv, "-args", a)
	}
	if o.Send != "" {
		argv = append(argv, "-send", o.Send)
	}
	argv = append(argv, "-gas-fee", "10000ugnot", "-gas-wanted", "10000000")
	argv = append(argv, t.maketxTail()...)
	return e.sizeConfirmSend(ctx, argv, t, so, "call "+Short(o.PkgPath)+"."+o.Func)
}

func (e *Env) sizeConfirmSend(ctx context.Context, argv []string, t Target, so SendOptions, what string) (*Outcome, error) {
	out := &Outcome{}
	eng := e.engineFor(t)
	saved := e.Engine
	e.Engine = eng
	defer func() { e.Engine = saved }()

	res, err := e.sized(ctx, argv, t)
	if err != nil {
		return out, err
	}
	out.Sized = res
	if res.Diagnosis != nil {
		out.Stage = "failed"
		out.Failure = res.Diagnosis
		e.step(out, so, "sized", "✗ the simulation failed, so nothing was broadcast")
		return out, nil
	}
	out.Command = res.Command
	e.step(out, so, "sized", "%d gas measured → -gas-wanted %d -gas-fee %dugnot%s", res.GasUsed, res.GasWanted, res.GasFee, depositNote(res))
	if !so.Yes {
		if so.Confirm == nil || !so.Confirm(fmt.Sprintf("Broadcast %s to %s with key %s?", what, t.ChainID, t.Key)) {
			out.Stage = "declined"
			e.step(out, so, "confirm", "not confirmed: nothing was broadcast")
			return out, nil
		}
	}
	sent, p, d := e.send(ctx, res.Argv, t)
	out.Sent = sent
	out.TxHash, out.Height = p.TxHash, p.Height
	if d != nil {
		out.Stage = "failed"
		out.Failure = d
		e.step(out, so, "sent", "✗ %s failed on chain%s", what, hashNote(p))
		return out, nil
	}
	out.Stage = "sent"
	e.step(out, so, "sent", "✔ OK at height %d, %d gas used, tx %s", p.Height, p.GasUsed, p.TxHash)
	return out, nil
}

// engineFor points the diagnosis engine at the node the target talks to.
func (e *Env) engineFor(t Target) *diag.Engine {
	eng := *e.Engine
	if eng.Chain != nil {
		eng.Chain = e.client(t)
	}
	return &eng
}

func depositNote(r *fix.Result) string {
	if r.MaxDeposit > 0 {
		return fmt.Sprintf(" -max-deposit %dugnot", r.MaxDeposit)
	}
	return ""
}

func hashNote(p gnokey.Output) string {
	if p.TxHash != "" {
		return fmt.Sprintf(" (tx %s, height %d)", p.TxHash, p.Height)
	}
	return " (rejected before a block)"
}

func orDur(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// WatchOptions for `hangover watch`.
type WatchOptions struct {
	Target
	PkgPath  string
	Interval time.Duration
	Timeout  time.Duration // 0: no limit
}

// WatchStep is one observed status.
type WatchStep struct {
	At     string `json:"at"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// WatchResult: Final is live, absent, or the status when the time ran out.
type WatchResult struct {
	PkgPath  string       `json:"pkg_path"`
	Final    string       `json:"final"`
	TimedOut bool         `json:"timed_out,omitempty"`
	Steps    []WatchStep  `json:"steps"`
	Proof    *chain.Proof `json:"proof,omitempty"`
}

// maxWatchFailures is how many chain queries in a row Watch tolerates
// failing before it gives up.
const maxWatchFailures = 5

// Watch polls vm/qpkgmeta_json until the package is live or absent (or the
// timeout passes), recording each status change with its time.
func (e *Env) Watch(ctx context.Context, o WatchOptions, progress io.Writer) (*WatchResult, error) {
	e.Defaults()
	t := e.target(o.Target)
	cl := e.client(t)
	interval := orDur(o.Interval, 15*time.Second)
	start := e.Now()
	r := &WatchResult{PkgPath: o.PkgPath}
	last := ""
	failures := 0
	for {
		meta, proof, err := cl.PkgMeta(ctx, o.PkgPath)
		if err != nil {
			// A slow or dropped RPC reply says nothing about the package:
			// report it and poll again, unless the context is done or the
			// node keeps failing.
			failures++
			if ctx.Err() != nil || failures >= maxWatchFailures {
				return r, err
			}
			if progress != nil {
				fmt.Fprintf(progress, "%s  %-7s query failed (%v), retrying\n", stamp(e.Now()), "watch", err)
			}
			if o.Timeout > 0 && e.Now().Sub(start)+interval > o.Timeout {
				r.TimedOut = true
				return r, nil
			}
			if err := e.Sleep(ctx, interval); err != nil {
				return r, err
			}
			continue
		}
		failures = 0
		r.Proof = &proof
		r.Final = meta.Status
		if meta.Status != last {
			s := WatchStep{At: stamp(e.Now()), Status: meta.Status, Reason: meta.Reason}
			r.Steps = append(r.Steps, s)
			if progress != nil {
				line := fmt.Sprintf("%s  %-7s %s", s.At, "watch", Short(o.PkgPath)+" is "+s.Status)
				if s.Reason != "" {
					line += " (" + s.Reason + ")"
				}
				fmt.Fprintln(progress, line)
			}
			last = meta.Status
		}
		if meta.Status == "live" || meta.Status == "absent" {
			return r, nil
		}
		if o.Timeout > 0 && e.Now().Sub(start)+interval > o.Timeout {
			r.TimedOut = true
			return r, nil
		}
		if err := e.Sleep(ctx, interval); err != nil {
			return r, err
		}
	}
}
