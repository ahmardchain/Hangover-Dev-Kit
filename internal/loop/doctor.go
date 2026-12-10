package loop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"

	"github.com/ahmardchain/hangover/internal/chain"
)

// Status of one doctor check.
type Status string

const (
	OK   Status = "ok"   // ✔
	Fail Status = "fail" // ✗
	Warn Status = "warn" // !
	Skip Status = "skip" // -
)

// Check is one line of `hangover doctor`.
type Check struct {
	Name   string       `json:"name"`
	Status Status       `json:"status"`
	Text   string       `json:"text"`
	Fix    string       `json:"fix,omitempty"`
	Proof  *chain.Proof `json:"proof,omitempty"`
}

// Report is the whole doctor run.
type Report struct {
	ChainID string  `json:"chain_id"`
	Remote  string  `json:"remote"`
	Key     string  `json:"key,omitempty"`
	Address string  `json:"address,omitempty"`
	Checks  []Check `json:"checks"`
}

// OK is true when no check failed.
func (r Report) OK() bool {
	for _, c := range r.Checks {
		if c.Status == Fail {
			return false
		}
	}
	return true
}

// DoctorOptions: PkgPath, when set, is the path you mean to deploy to.
type DoctorOptions struct {
	Target
	PkgPath string
}

const namesRealm = "gno.land/r/sys/names"

var reNS = regexp.MustCompile(`^gno\.land/[rp]/([^/]+)(/|$)`)

// Doctor checks the setup a deploy or call needs, each against the live node.
func (e *Env) Doctor(ctx context.Context, o DoctorOptions) Report {
	e.Defaults()
	t := e.target(o.Target)
	cl := e.client(t)
	r := Report{ChainID: t.ChainID, Remote: t.Remote, Key: t.Key}
	add := func(c Check) { r.Checks = append(r.Checks, c) }

	// 1. gnokey release vs the network's.
	add(e.checkGnokey(t))

	// 2. chain id: the node's own vs the one you sign for.
	if id, proof, err := chain.NodeChainID(ctx, cl.HTTP, t.Remote); err != nil {
		add(Check{Name: "chain id", Status: Fail, Text: "could not reach " + t.Remote + ": " + err.Error(), Proof: &proof,
			Fix: "check -remote (Onyx: " + e.Net.GnokeyRemote + ")"})
	} else if id != t.ChainID {
		add(Check{Name: "chain id", Status: Fail, Text: fmt.Sprintf("the node at %s is %s, but -chainid is %s: every signature would fail", t.Remote, id, t.ChainID), Proof: &proof,
			Fix: "use -chainid " + id})
	} else {
		add(Check{Name: "chain id", Status: OK, Text: "the node is " + id + ", the same as -chainid", Proof: &proof})
	}

	// 3. key exists, 4. funded, 5. namespace.
	if t.Key == "" {
		add(Check{Name: "key", Status: Skip, Text: "no key name given: pass one to check it exists, is funded and may deploy"})
	} else {
		addr, argv, err := e.keyAddress(ctx, t)
		listProof := &chain.Proof{What: "keys in the gnokey keybase", Curl: strings.Join(argv, " ")}
		switch {
		case err != nil:
			add(Check{Name: "key", Status: Fail, Text: "gnokey list failed: " + err.Error(), Proof: listProof})
		case addr == "":
			add(Check{Name: "key", Status: Fail, Text: fmt.Sprintf("no key named %q in the keybase", t.Key), Proof: listProof,
				Fix: "create one with `gnokey add " + t.Key + "` (add -home if you use one)"})
		default:
			r.Address = addr
			add(Check{Name: "key", Status: OK, Text: t.Key + " is " + addr, Proof: listProof})
			add(e.checkFunds(ctx, cl, addr))
			add(e.checkNamespace(ctx, cl, addr, o.PkgPath))
		}
	}
	if o.PkgPath != "" {
		add(e.checkPathFree(ctx, cl, o.PkgPath))
	}

	// 6. gas price and storage price.
	if gp, proof, err := cl.GasPrice(ctx); err != nil {
		add(Check{Name: "gas price", Status: Fail, Text: "auth/gasprice failed: " + err.Error(), Proof: &proof})
	} else {
		add(Check{Name: "gas price", Status: OK, Text: fmt.Sprintf("%s: -gas-wanted 10,000,000 needs -gas-fee of at least %dugnot", gp, gp.MinFee(10_000_000)), Proof: &proof})
	}
	if s, proof, err := cl.ParamString(ctx, "vm:p:storage_price"); err != nil {
		add(Check{Name: "storage price", Status: Fail, Text: "vm:p:storage_price failed: " + err.Error(), Proof: &proof})
	} else {
		text := s + " per byte stored"
		if c, err := chain.ParseCoin(s); err == nil {
			text += fmt.Sprintf(": a 10 KB package locks about %dugnot as its storage deposit", c.Amount*10_000)
		}
		add(Check{Name: "storage price", Status: OK, Text: text, Proof: &proof})
	}
	return r
}

func (e *Env) checkGnokey(t Target) Check {
	want := e.Net.Version
	install := "go install github.com/gnolang/gno/gno.land/cmd/gnokey@" + want
	path, err := e.LookPath(t.Gnokey)
	if err != nil || path == "" {
		text := t.Gnokey + " is not installed or not on PATH"
		if err != nil && !errors.Is(err, exec.ErrNotFound) {
			text = t.Gnokey + ": " + err.Error()
		}
		return Check{Name: "gnokey", Status: Fail, Text: text, Fix: install}
	}
	proof := &chain.Proof{What: "the release gnokey was built from", Curl: "go version -m " + path + " | grep -w mod"}
	v, err := e.BuildVersion(path)
	switch {
	case err != nil || v == "" || v == "(devel)":
		return Check{Name: "gnokey", Status: Warn, Proof: proof,
			Text: fmt.Sprintf("%s was built from a source checkout, so its release is unknown; %s runs %s", path, t.ChainID, want),
			Fix:  "if transactions fail with `tx decode error`, install the matching release: " + install}
	case v != want:
		return Check{Name: "gnokey", Status: Fail, Proof: proof,
			Text: fmt.Sprintf("gnokey is %s but %s runs %s: transactions may fail with `tx decode error` (class tx_decode)", v, t.ChainID, want),
			Fix:  install}
	}
	return Check{Name: "gnokey", Status: OK, Proof: proof, Text: fmt.Sprintf("gnokey %s, the release %s runs", v, t.ChainID)}
}

func (e *Env) checkFunds(ctx context.Context, cl *chain.Client, addr string) Check {
	bal, proof, err := cl.Balance(ctx, addr)
	if err != nil {
		return Check{Name: "funds", Status: Fail, Text: "bank/balances failed: " + err.Error(), Proof: &proof}
	}
	faucet := e.Net.Faucet
	switch {
	case bal == 0:
		c := Check{Name: "funds", Status: Fail, Text: addr + " has no ugnot: it cannot pay any fee", Proof: &proof}
		if faucet != "" {
			c.Fix = "get test GNOT from " + faucet
		}
		return c
	case bal < 1_000_000:
		c := Check{Name: "funds", Status: Warn, Text: fmt.Sprintf("%s has %dugnot (%s GNOT): enough for small calls, not for most deploys", addr, bal, gnot(bal)), Proof: &proof}
		if faucet != "" {
			c.Fix = "top up from " + faucet
		}
		return c
	}
	return Check{Name: "funds", Status: OK, Text: fmt.Sprintf("%s GNOT (%dugnot)", gnot(bal), bal), Proof: &proof}
}

func (e *Env) checkNamespace(ctx context.Context, cl *chain.Client, addr, pkgPath string) Check {
	ns := addr
	if m := reNS.FindStringSubmatch(pkgPath); m != nil {
		ns = m[1]
	}
	expr := fmt.Sprintf("IsAuthorizedAddressForNamespace(%q,%q)", addr, ns)
	out, proof, err := cl.Eval(ctx, namesRealm, expr)
	if err != nil {
		return Check{Name: "namespace", Status: Fail, Text: "r/sys/names check failed: " + err.Error(), Proof: &proof}
	}
	where := "gno.land/{r,p}/" + ns + "/…"
	if strings.Contains(out, "true") {
		return Check{Name: "namespace", Status: OK, Text: "may deploy under " + where, Proof: &proof}
	}
	return Check{Name: "namespace", Status: Fail, Text: "may not deploy under " + where + ": the name " + ns + " belongs to someone else", Proof: &proof,
		Fix: "deploy under your address namespace, gno.land/r/" + addr + "/<name>"}
}

func (e *Env) checkPathFree(ctx context.Context, cl *chain.Client, path string) Check {
	meta, proof, err := cl.PkgMeta(ctx, path)
	if err != nil {
		return Check{Name: "package path", Status: Fail, Text: "vm/qpkgmeta_json failed: " + err.Error(), Proof: &proof}
	}
	switch meta.Status {
	case "absent":
		return Check{Name: "package path", Status: OK, Text: path + " is free", Proof: &proof}
	case "inert":
		return Check{Name: "package path", Status: Fail, Text: path + " is already taken: parked (inert), waiting for an approver", Proof: &proof,
			Fix: "pick another path, e.g. " + path + "/v2, or wait with `hangover watch " + path + "`"}
	}
	return Check{Name: "package path", Status: Fail, Text: path + " is already taken: " + meta.Status, Proof: &proof,
		Fix: "pick another path, e.g. " + path + "/v2"}
}

func gnot(ugnot int64) string {
	s := fmt.Sprintf("%d.%06d", ugnot/1_000_000, ugnot%1_000_000)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// WriteReport prints a doctor report: ✔/✗ per check, and with proof the query
// behind each.
func WriteReport(w io.Writer, r Report, proof bool) {
	fmt.Fprintf(w, "hangover doctor: %s via %s\n\n", r.ChainID, r.Remote)
	for _, c := range r.Checks {
		fmt.Fprintf(w, "%s %-13s %s\n", mark(c.Status), c.Name, c.Text)
		if c.Fix != "" {
			fmt.Fprintf(w, "  %-13s → %s\n", "", c.Fix)
		}
		if proof && c.Proof != nil && c.Proof.Curl != "" {
			fmt.Fprintf(w, "  %-13s $ %s\n", "", c.Proof.Curl)
		}
	}
	fmt.Fprintln(w)
	fails, warns := 0, 0
	for _, c := range r.Checks {
		switch c.Status {
		case Fail:
			fails++
		case Warn:
			warns++
		}
	}
	switch {
	case fails > 0:
		fmt.Fprintf(w, "%d check(s) failed: fix them before you deploy.\n", fails)
	case warns > 0:
		fmt.Fprintf(w, "Ready, with %d warning(s).\n", warns)
	default:
		fmt.Fprintln(w, "Ready to deploy.")
	}
}

func mark(s Status) string {
	switch s {
	case OK:
		return "✔"
	case Fail:
		return "✗"
	case Warn:
		return "!"
	}
	return "-"
}
