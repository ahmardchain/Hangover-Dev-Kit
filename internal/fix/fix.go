// Package fix implements `hangover fix -- gnokey maketx ...`: it simulates the
// user's own command with gnokey (so keys never leave gnokey), measures gas and
// storage, and prints the command with right-sized flags.
package fix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

// Result of a fix run.
type Result struct {
	// Simulation is gnokey's raw output for the measuring run.
	Simulation string   `json:"simulation"`
	SimArgv    []string `json:"sim_argv"`
	// Measured values.
	GasUsed      int64 `json:"gas_used"`
	StorageBytes int64 `json:"storage_bytes"`
	StorageFee   int64 `json:"storage_fee"`
	// Sized values.
	GasWanted  int64    `json:"gas_wanted"`
	GasFee     int64    `json:"gas_fee"`
	MaxDeposit int64    `json:"max_deposit"`
	GasPrice   string   `json:"gas_price"`
	Headroom   float64  `json:"headroom"`
	Command    string   `json:"command"`
	Argv       []string `json:"argv"`
	Notes      []string `json:"notes,omitempty"`
	// Diagnosis is set when the simulation failed for a reason sizing cannot
	// fix (namespace, compile error, ...).
	Diagnosis *diag.Diagnosis `json:"diagnosis,omitempty"`
	// Sent is gnokey's output when --send was given.
	Sent          string          `json:"sent,omitempty"`
	SentDiagnosis *diag.Diagnosis `json:"sent_diagnosis,omitempty"`
	OK            bool            `json:"ok"`
}

// Options for Run.
type Options struct {
	Headroom float64
	Engine   *diag.Engine
	Stdin    io.Reader // forwarded to gnokey (password prompts)
	Stderr   io.Writer // progress
	Send     bool
	// Exec runs a command and returns combined output; tests replace it.
	Exec func(ctx context.Context, argv []string, stdin io.Reader) (string, error)
}

var supported = map[string]bool{"addpkg": true, "call": true, "run": true, "send": true}

// Run measures and sizes argv (a gnokey command line).
func Run(ctx context.Context, argv []string, o Options) (*Result, error) {
	if o.Headroom <= 0 {
		o.Headroom = 0.20
	}
	if o.Exec == nil {
		o.Exec = execCombined
	}
	cmd := gnokey.ParseCommand(argv)
	if !supported[cmd.Kind()] {
		return nil, fmt.Errorf("hangover fix needs a `gnokey maketx {addpkg,call,run,send}` command, got %q", strings.Join(argv, " "))
	}
	if len(cmd.Pos) == 0 {
		return nil, fmt.Errorf("the command has no key name (the last argument to gnokey maketx)")
	}
	res := &Result{Headroom: o.Headroom}

	// Measuring run: gnokey -simulate only raises gas-wanted to the consensus
	// maximum itself, so GAS USED is the full requirement. -max-deposit is
	// dropped so the chain's default cap applies and the real deposit shows.
	sim := cmd
	sim.Args = append([]gnokey.Arg(nil), cmd.Args...)
	sim.Del("max-deposit")
	sim.Del("broadcast")
	sim.Set("simulate", "only")
	if _, ok := sim.Get("gas-wanted"); !ok {
		sim.Set("gas-wanted", "10000000")
	}
	if _, ok := sim.Get("gas-fee"); !ok {
		sim.Set("gas-fee", "10000ugnot")
	}
	res.SimArgv = sim.Argv()
	stdin := o.Stdin
	var stdinCopy []byte
	if stdin != nil && o.Send {
		// gnokey may prompt for a password twice (simulate, then send).
		stdinCopy, _ = io.ReadAll(stdin)
		stdin = bytes.NewReader(stdinCopy)
	}
	out, execErr := o.Exec(ctx, res.SimArgv, stdin)
	if errors.Is(execErr, exec.ErrNotFound) {
		return nil, fmt.Errorf("%s is not installed or not on PATH: fix needs gnokey to simulate. Install the release the network runs (Onyx: v1.8.1-rc.1) with `go install github.com/gnolang/gno/gno.land/cmd/gnokey@v1.8.1-rc.1`, or put its full path in the command", res.SimArgv[0])
	}
	res.Simulation = out
	parsed := gnokey.ParseOutput(out)

	simFailed := parsed.Error != "" && !parsed.OK
	oogSim := strings.Contains(out, "during operation: simulation")
	if simFailed && !oogSim {
		d := o.Engine.Diagnose(ctx, diag.FailureFromOutput(out, argv))
		res.Diagnosis = &d
		return res, nil
	}
	if parsed.GasUsed <= 0 {
		if execErr != nil {
			return nil, fmt.Errorf("gnokey failed (%v) and printed no GAS USED; its output was:\n%s", execErr, out)
		}
		return nil, fmt.Errorf("gnokey printed no GAS USED; its output was:\n%s", out)
	}
	res.GasUsed = parsed.GasUsed
	res.StorageBytes = parsed.StorageDelta
	res.StorageFee = parsed.StorageFee

	// Price: live from the chain, else what gnokey printed, else the floor.
	gp := chain.GasPrice{Gas: 1000, Price: chain.Coin{Amount: 1, Denom: "ugnot"}}
	priceFrom := "floor (offline)"
	remote, _ := cmd.Get("remote")
	if o.Engine != nil && o.Engine.Chain != nil && remote != "" {
		// Ask the node the command talks to, whatever network it is.
		q := chain.New(chain.Network{Name: remote, RPC: strings.TrimRight(remote, "/")})
		q.HTTP = o.Engine.Chain.HTTP
		if sameChain(cmd, o.Engine.Chain.Net) && o.Engine.Chain.RPCOverride != "" {
			q.RPCOverride = o.Engine.Chain.RPCOverride
		}
		if live, _, err := q.GasPrice(ctx); err == nil {
			gp, priceFrom = live, "auth/gasprice at "+remote
		}
	}
	if priceFrom == "floor (offline)" {
		if m := regexp.MustCompile(`(\d+)([a-z]+)/(\d+)gas`).FindStringSubmatch(parsed.GasPrice); m != nil {
			a, _ := strconv.ParseInt(m[1], 10, 64)
			g, _ := strconv.ParseInt(m[3], 10, 64)
			gp, priceFrom = chain.GasPrice{Gas: g, Price: chain.Coin{Amount: a, Denom: m[2]}}, "gnokey's simulation"
		}
	}
	res.GasPrice = gp.String()
	res.GasWanted = roundUp(int64(math.Ceil(float64(res.GasUsed)*(1+o.Headroom))), 10000)
	res.GasFee = gp.MinFee(res.GasWanted)

	fixed := cmd
	fixed.Args = append([]gnokey.Arg(nil), cmd.Args...)
	fixed.Del("simulate")
	fixed.Set("gas-wanted", strconv.FormatInt(res.GasWanted, 10))
	fixed.Set("gas-fee", fmt.Sprintf("%dugnot", res.GasFee))
	res.Notes = append(res.Notes, fmt.Sprintf("gas-wanted = %d simulated × %.2f, rounded up to 10,000", res.GasUsed, 1+o.Headroom))
	res.Notes = append(res.Notes, fmt.Sprintf("gas-fee = ceil(gas-wanted × %s), price from %s", gp, priceFrom))
	if res.StorageFee > 0 {
		res.MaxDeposit = roundUp(int64(math.Ceil(float64(res.StorageFee)*(1+o.Headroom))), 1000)
		fixed.Set("max-deposit", fmt.Sprintf("%dugnot", res.MaxDeposit))
		res.Notes = append(res.Notes, fmt.Sprintf("max-deposit = %d bytes → %dugnot locked × %.2f, rounded up to 1,000", res.StorageBytes, res.StorageFee, 1+o.Headroom))
	} else if cmd.Kind() == "addpkg" && strings.Contains(out, "STORAGE") == false {
		res.Notes = append(res.Notes, "the simulation reported no storage deposit: under the inert policy (Onyx) the deposit is charged when the package is enabled, capped by -max-deposit, or the chain default (vm:p:default_deposit) if you pass none")
	}
	res.Argv = fixed.Argv()
	res.Command = fixed.String()
	res.OK = true

	if o.Send {
		var in io.Reader
		if stdinCopy != nil {
			in = bytes.NewReader(stdinCopy)
		}
		sent, _ := o.Exec(ctx, res.Argv, in)
		res.Sent = sent
		p := gnokey.ParseOutput(sent)
		if !(p.OK && p.Error == "") {
			d := o.Engine.Diagnose(ctx, diag.FailureFromOutput(sent, res.Argv))
			res.SentDiagnosis = &d
			res.OK = false
		}
	}
	return res, nil
}

func sameChain(c gnokey.Command, n chain.Network) bool {
	id, ok := c.Get("chainid")
	return !ok || id == n.ChainID
}

func roundUp(n, step int64) int64 {
	if r := n % step; r != 0 {
		return n + step - r
	}
	return n
}

func execCombined(ctx context.Context, argv []string, stdin io.Reader) (string, error) {
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var b bytes.Buffer
	c.Stdout, c.Stderr = &b, &b
	if stdin != nil {
		c.Stdin = stdin
	} else {
		c.Stdin = os.Stdin
	}
	err := c.Run()
	return b.String(), err
}
