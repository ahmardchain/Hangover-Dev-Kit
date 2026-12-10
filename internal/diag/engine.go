package diag

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/gnokey"
)

// Linter type-checks a package's files and returns the compiler's output. The
// CLI implements it with `gno lint`; the browser build has none.
type Linter func(ctx context.Context, pkgPath string, files map[string]string) (string, error)

// CasebookReader looks a failure signature up in the on-chain casebook.
type CasebookReader func(ctx context.Context, signature string) (*CaseEntry, error)

// Engine diagnoses failures.
type Engine struct {
	// Chain, when set, is used to read live params, accounts and source.
	// Nil means offline: only what the error text itself says.
	Chain *chain.Client
	// Headroom is added on top of measured usage when sizing flags (0.20).
	Headroom float64
	Lint     Linter
	Casebook CasebookReader
}

// Failure is the normalized input of a diagnosis.
type Failure struct {
	Origin    string // tx | output
	Tx        *chain.Tx
	Msg       *chain.Msg
	Out       *gnokey.Output
	Cmd       *gnokey.Command
	GasWanted int64
	GasUsed   int64
	GasFee    chain.Coin
	Error     string // short error
	Text      string // everything the chain said
	Detail    string // the chain's most specific message
	Simulated bool
}

func (e *Engine) headroom() float64 {
	if e.Headroom <= 0 {
		return 0.20
	}
	return e.Headroom
}

// DiagnoseTx explains a transaction by hash.
func (e *Engine) DiagnoseTx(ctx context.Context, hash string) (Diagnosis, error) {
	if e.Chain == nil {
		return Diagnosis{}, fmt.Errorf("looking up a tx needs network access")
	}
	tx, proof, err := e.Chain.TxByHash(ctx, hash)
	if err != nil {
		if err == chain.ErrNotFound {
			return Diagnosis{}, fmt.Errorf("no transaction %s on %s (the indexer has no such hash; note that gnokey prints base64 hashes)", chain.NormalizeHash(hash), e.Chain.Net.Name)
		}
		return Diagnosis{}, err
	}
	f := FailureFromTx(tx)
	d := e.Diagnose(ctx, f)
	d.Facts = append([]Fact{{Text: fmt.Sprintf("tx %s at height %d: success=%v, gas wanted %d, gas used %d, fee %s", tx.Hash, tx.BlockHeight, tx.Success, tx.GasWanted, tx.GasUsed, tx.GasFee), Proof: &proof}}, d.Facts...)
	return d, nil
}

var reMsgIdx = regexp.MustCompile(`^msg:(\d+),success:false`)

// FailureFromTx normalizes an indexed transaction.
func FailureFromTx(tx chain.Tx) Failure {
	f := Failure{Origin: "tx", Tx: &tx, GasWanted: tx.GasWanted, GasUsed: tx.GasUsed, GasFee: tx.GasFee,
		Error: tx.Error, Text: tx.Error + "\n" + tx.Log}
	idx := 0
	if m := reMsgIdx.FindStringSubmatch(tx.Log); m != nil {
		idx, _ = strconv.Atoi(m[1])
	} else if m := reUnexpectedNode.FindStringSubmatch(tx.Log); m != nil {
		// A recovered VM crash carries no msg index; blame the call into
		// the package the crash names.
		for i, msg := range tx.Messages {
			if msg.Type == "MsgCall" && msg.PkgPath == m[1] {
				idx = i
				break
			}
		}
	}
	if idx < len(tx.Messages) {
		f.Msg = &tx.Messages[idx]
	}
	f.Detail = detailOf(tx.Log)
	if f.Detail == "" {
		f.Detail = tx.Error
	}
	return f
}

// FailureFromOutput normalizes gnokey output, with the command if known.
func FailureFromOutput(out string, argv []string) Failure {
	o := gnokey.ParseOutput(out)
	f := Failure{Origin: "output", Out: &o, GasWanted: o.GasWanted, GasUsed: o.GasUsed, Error: o.Error,
		Text: out, Detail: o.Detail, Simulated: o.Simulated}
	if f.Detail == "" {
		f.Detail = o.Error
	}
	if len(argv) > 0 {
		c := gnokey.ParseCommand(argv)
		f.Cmd = &c
		if v, ok := c.Get("gas-wanted"); ok && f.GasWanted == 0 {
			f.GasWanted, _ = strconv.ParseInt(v, 10, 64)
		}
		if v, ok := c.Get("gas-fee"); ok {
			f.GasFee, _ = chain.ParseCoin(v)
		}
		m := &chain.Msg{Type: msgTypeOf(c.Kind())}
		m.PkgPath, _ = c.Get("pkgpath")
		m.Func, _ = c.Get("func")
		m.Send, _ = c.Get("send")
		m.MaxDeposit, _ = c.Get("max-deposit")
		f.Msg = m
	}
	if f.Msg == nil && o.PkgPath != "" {
		f.Msg = &chain.Msg{Type: "MsgAddPackage", PkgPath: o.PkgPath}
	}
	return f
}

func msgTypeOf(kind string) string {
	switch kind {
	case "addpkg":
		return "MsgAddPackage"
	case "call":
		return "MsgCall"
	case "run":
		return "MsgRun"
	case "send":
		return "BankMsgSend"
	case "enablepkg":
		return "MsgEnablePackage"
	}
	return ""
}

var reTraceLine = regexp.MustCompile(`(?m)^\s*\d+\s+\S+:\d+ - (.*)$`)

func detailOf(log string) string {
	if d := gnokey.Detail(log); d != "" {
		return d
	}
	return ""
}

// rule tries to explain a failure. It returns nil when it does not apply.
type rule func(e *Engine, ctx context.Context, f *Failure) *Diagnosis

// rules in priority order: client/transport problems first, then ante-handler
// refusals, then VM results.
var rules = []rule{
	ruleTxDecode,
	ruleSignature,
	ruleInsufficientFee,
	ruleRunRestricted,
	ruleInsufficientFunds,
	ruleOutOfGas,
	ruleStorageDeposit,
	ruleNamespace,
	rulePkgExists,
	ruleUnspendableSend,
	ruleNotApprover,
	ruleStaleApproval,
	ruleBadCall,
	ruleCompile,
	ruleInvalidPath,
	rulePkgNotLive,
	rulePanic,
}

// Diagnose runs the rules.
func (e *Engine) Diagnose(ctx context.Context, f Failure) Diagnosis {
	e = e.forCommand(f)
	var d *Diagnosis
	if f.Tx != nil && f.Tx.Success {
		d = &Diagnosis{Class: Success, Title: "the transaction succeeded", Label: Verified,
			Explanation: "This transaction did not fail: the chain recorded success=true.",
			Fix:         "Nothing to fix."}
	} else if f.Out != nil && f.Out.OK && f.Out.Error == "" {
		d = &Diagnosis{Class: Success, Title: "gnokey reported OK!", Label: Verified,
			Explanation: "gnokey printed OK!: the transaction was accepted.", Fix: "Nothing to fix."}
		if f.Msg != nil && f.Msg.Type == "MsgAddPackage" {
			d.Fix = "Nothing to fix. On a chain with the inert code policy (Onyx), an addpkg that printed OK! is parked until an approver enables it: run `hangover pkg " + f.Msg.PkgPath + "` to see whether it went live."
		}
	} else {
		for _, r := range rules {
			if d = r(e, ctx, &f); d != nil {
				break
			}
		}
	}
	if d == nil {
		d = e.unknown(ctx, &f)
	}
	d.Input = summarize(e, f)
	if d.RawError == "" {
		d.RawError = firstNonEmpty(f.Detail, f.Error)
	}
	if d.Signature == "" {
		d.Signature = Signature(*d, f)
	}
	if d.Title == "" {
		for _, c := range Classes {
			if c.Class == d.Class {
				d.Title = c.Title
			}
		}
	}
	// Community knowledge base: consulted for panics and unknown failures,
	// where the chain's text alone cannot say why.
	if e.Casebook != nil && (d.Class == Unknown || d.Class == Panic) && d.Class != Success {
		if c, err := e.Casebook(ctx, d.Signature); err == nil && c != nil {
			d.Casebook = c
			if d.Class == Unknown {
				d.Explanation = c.Explanation
				d.Fix = c.Fix
				d.Label = Inferred
				d.Confidence = "medium"
				d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("matched casebook entry #%d (%d votes) by signature %q", c.ID, c.Votes, c.Signature), Proof: c.Proof})
			}
		}
	}
	return *d
}

func summarize(e *Engine, f Failure) InputSummary {
	s := InputSummary{Origin: f.Origin, GasWanted: f.GasWanted, GasUsed: f.GasUsed, Simulated: f.Simulated}
	if f.GasFee.Amount > 0 {
		s.GasFee = f.GasFee.String()
	}
	if e.Chain != nil {
		s.Network = e.Chain.Net.ChainID
	}
	if f.Tx != nil {
		s.TxHash, s.Height = f.Tx.Hash, f.Tx.BlockHeight
	} else if f.Out != nil && f.Out.TxHash != "" {
		s.TxHash, s.Height = f.Out.TxHash, f.Out.Height
	}
	if f.Msg != nil {
		s.MsgType, s.PkgPath, s.Func, s.Caller = f.Msg.Type, f.Msg.PkgPath, f.Msg.Func, f.Msg.Caller
	}
	return s
}

// ---- sizing ----

// roundUp rounds n up to a multiple of step.
func roundUp(n, step int64) int64 {
	if step <= 1 {
		return n
	}
	if r := n % step; r != 0 {
		return n + step - r
	}
	return n
}

// withHeadroom returns ceil(n*(1+h)) rounded up to a readable step.
func (e *Engine) withHeadroom(n int64, step int64) int64 {
	return roundUp(int64(math.Ceil(float64(n)*(1+e.headroom()))), step)
}

// gasPrice returns the live gas price, or the price quoted in the error text,
// or the chain default (labelled so).
func (e *Engine) gasPrice(ctx context.Context, f *Failure, facts *[]Fact) chain.GasPrice {
	if e.Chain != nil {
		if gp, proof, err := e.Chain.GasPrice(ctx); err == nil {
			*facts = append(*facts, Fact{Text: fmt.Sprintf("current minimum gas price on %s: %s", e.Chain.Net.ChainID, gp), Proof: &proof})
			return gp
		}
	}
	if m := reBlockPrice.FindStringSubmatch(f.Text); m != nil {
		amt, _ := strconv.ParseInt(m[1], 10, 64)
		gas, _ := strconv.ParseInt(m[3], 10, 64)
		gp := chain.GasPrice{Gas: gas, Price: chain.Coin{Amount: amt, Denom: m[2]}}
		*facts = append(*facts, Fact{Text: "gas price quoted by the chain in the error: " + gp.String()})
		return gp
	}
	if f.Out != nil && f.Out.GasPrice != "" {
		if m := reBlockPrice.FindStringSubmatch(f.Out.GasPrice); m != nil {
			amt, _ := strconv.ParseInt(m[1], 10, 64)
			gas, _ := strconv.ParseInt(m[3], 10, 64)
			return chain.GasPrice{Gas: gas, Price: chain.Coin{Amount: amt, Denom: m[2]}}
		}
	}
	gp := chain.GasPrice{Gas: 1000, Price: chain.Coin{Amount: 1, Denom: "ugnot"}}
	*facts = append(*facts, Fact{Text: "offline: assumed the floor gas price " + gp.String() + " (the chain never goes below it; docs/resources/gas-fees.md)"})
	return gp
}

// command returns the corrected command: the user's own when known, else a
// template built from the transaction.
func (e *Engine) command(f *Failure, set map[string]string, del ...string) string {
	var c gnokey.Command
	if f.Cmd != nil {
		c = *f.Cmd
		c.Args = append([]gnokey.Arg(nil), f.Cmd.Args...)
		c.Del("simulate")
		if filepath.Base(c.Bin) == "gnokey" {
			c.Bin = "gnokey" // show the command, not where this machine keeps the binary
		}
	} else if f.Msg != nil {
		c = templateCommand(e, f)
	} else {
		return ""
	}
	for _, k := range del {
		c.Del(k)
	}
	for _, k := range []string{"pkgpath", "gas-wanted", "gas-fee", "max-deposit", "send", "chainid", "remote"} {
		if v, ok := set[k]; ok {
			c.Set(k, v)
		}
	}
	return c.String()
}

func templateCommand(e *Engine, f *Failure) gnokey.Command {
	m := f.Msg
	c := gnokey.Command{Bin: "gnokey"}
	switch m.Type {
	case "MsgAddPackage":
		c.Sub = []string{"maketx", "addpkg"}
		c.Set("pkgpath", m.PkgPath)
		c.Set("pkgdir", "<your-package-dir>")
	case "MsgCall":
		c.Sub = []string{"maketx", "call"}
		c.Set("pkgpath", m.PkgPath)
		c.Set("func", m.Func)
		for _, a := range m.Args {
			c.Args = append(c.Args, gnokey.Arg{Name: "args", Value: a, Dash: "-"})
		}
	case "MsgRun":
		c.Sub = []string{"maketx", "run"}
	case "BankMsgSend":
		c.Sub = []string{"maketx", "send"}
		c.Set("to", "<recipient>")
	default:
		c.Sub = []string{"maketx", "<subcommand>"}
	}
	if m.Send != "" {
		c.Set("send", m.Send)
	}
	if m.MaxDeposit != "" {
		c.Set("max-deposit", m.MaxDeposit)
	}
	if f.GasWanted > 0 {
		c.Set("gas-wanted", strconv.FormatInt(f.GasWanted, 10))
	}
	if f.GasFee.Amount > 0 {
		c.Set("gas-fee", f.GasFee.String())
	}
	if e.Chain != nil {
		c.Set("chainid", e.Chain.Net.ChainID)
		c.Set("remote", e.Chain.Net.GnokeyRemote)
	}
	c.Pos = []string{"<your-key>"}
	if m.Type == "MsgRun" {
		c.Pos = append(c.Pos, "<script.gno>")
	}
	return c
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func fmtInt(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// forCommand points the engine's chain queries at the node the user's
// command talked to, when that is not the configured network: facts about a
// local node must come from that node, not from Onyx. Indexer lookups and
// gnoweb links are dropped there, since they would describe another chain.
func (e *Engine) forCommand(f Failure) *Engine {
	if e.Chain == nil || f.Cmd == nil {
		return e
	}
	remote, ok := f.Cmd.Get("remote")
	if !ok || remote == "" {
		return e
	}
	r := strings.TrimRight(remote, "/")
	if r == e.Chain.Net.GnokeyRemote || r == e.Chain.Net.RPC {
		return e
	}
	switch {
	case strings.HasPrefix(r, "tcp://"):
		r = "http://" + strings.TrimPrefix(r, "tcp://")
	case !strings.Contains(r, "://"):
		r = "http://" + r
	}
	cl := *e.Chain
	cl.RPCOverride = r
	cl.Net.Name = "custom"
	cl.Net.ChainID = "the node at " + remote
	if id, ok := f.Cmd.Get("chainid"); ok && id != "" {
		cl.Net.ChainID = id + " (" + remote + ")"
	}
	cl.Net.Indexer, cl.Net.Gnoweb = "", ""
	ce := *e
	ce.Chain = &cl
	return &ce
}

// remoteForQuery maps a gnokey -remote to the URL Hangover queries. When
// RPCOverride is set (tests, sandbox relays) and -remote is the network's own
// public RPC, the override is used.
func (e *Engine) remoteForQuery(remote string) string {
	r := strings.TrimRight(remote, "/")
	if e.Chain != nil && e.Chain.RPCOverride != "" && (r == e.Chain.Net.GnokeyRemote || r == e.Chain.Net.RPC) {
		return e.Chain.RPCOverride
	}
	return r
}
