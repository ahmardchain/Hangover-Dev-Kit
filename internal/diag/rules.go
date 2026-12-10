package diag

import (
	"context"
	"fmt"
	"github.com/ahmardchain/hangover/internal/gnokey"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/kb"
)

// Error strings below are quoted from gno v1.8.1-rc.1; docs/VERIFIED.md gives
// each one's source file and line and the capture or Onyx tx that shows it.
var (
	// tm2/pkg/sdk/auth/ante.go:569 (and 608, 616 for node minimums)
	reInsufficientFee = regexp.MustCompile(`insufficient fees; got: \{Gas-Wanted: (\d+), Gas-Fee (\d+)([a-z/]+)\}`)
	reBlockPrice      = regexp.MustCompile(`(\d+)([a-z]+)/(\d+)gas`)
	reNodeRequired    = regexp.MustCompile(`fee required: (\d+) with`)
	// tm2/pkg/store/types/gas.go:141,146
	reOOG = regexp.MustCompile(`gas used \((\d+)\) exceeds tx's gas wanted \((\d+)\) during operation: ([^;\n]+)`)
	// gno.land/pkg/sdk/vm/keeper.go:2530
	reDeposit = regexp.MustCompile(`not enough deposit to cover the storage usage: requires (\d+)([a-z]+) for (\d+) bytes`)
	// gno.land/pkg/sdk/vm/keeper.go (lockStorageDeposit)
	reLockDeposit = regexp.MustCompile(`lockStorageDeposit failed for realm (\S+): unable to transfer deposit`)
	// tm2/pkg/sdk/auth/ante.go:528
	reFeeFunds = regexp.MustCompile(`insufficient funds to pay for fees; (\d+)([a-z]+) < (\d+)([a-z]+)`)
	// gno.land/pkg/sdk/vm/keeper.go:881 / tm2 ante.go:391
	reNoAccount = regexp.MustCompile(`account (g1[0-9a-z]{38}) does not exist`)
	// gno.land/pkg/sdk/vm/keeper.go:614
	reNamespace = regexp.MustCompile("(g1[0-9a-z]{38}) is not authorized to deploy packages to namespace `([^`]+)`")
	// keeper.go:902, keeper_inert.go:197, keeper.go:1066
	rePkgExists   = regexp.MustCompile(`package already exists: (\S+)`)
	rePkgAwaiting = regexp.MustCompile(`package already awaiting approval at (\S+), submitted by (g1[0-9a-z]{38})`)
	// gnovm/pkg/gnolang/store.go:947
	reUnexpectedNode = regexp.MustCompile(`unexpected node with location (gno\.land/\S+?):0:0`)
	// gno.land/pkg/gnoland/app.go:1631
	reRunRestricted = regexp.MustCompile(`(g1[0-9a-z]{38}) is not authorized to send MsgRun; see the vm run_submitters param`)
	// keeper_inert.go:77
	reStaleApproval = regexp.MustCompile(`the parked (?:package|source) at (\S+) is not (?:the submission that was approved|what was approved) \((approved [^)]*)\)`)
	reNotApprover   = regexp.MustCompile(`address (g1[0-9a-z]{38}) is not a pkg approver`)
	// gnovm lint / type check output: path/file.gno:L:C: msg
	reCompileLine = regexp.MustCompile(`(?m)(?:^|\s|- )((?:[\w.~-]+/)*[\w.~-]+\.gno):(\d+):(\d+): ([^\n]+?)(?: \(code=\w+\))?$`)
	reUpgradeHint = regexp.MustCompile(`upgrade your client to gno (v[\d.]+\+?)`)
)

func ruleTxDecode(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	if !strings.Contains(f.Text, "tx decode error") && !strings.Contains(f.Text, "non-canonical encoding") {
		return nil
	}
	d := &Diagnosis{Class: TxDecode, Label: Verified}
	need := "the version the network runs"
	version := "v1.8.1-rc.1"
	if e.Chain != nil && e.Chain.Net.Version != "" {
		version = e.Chain.Net.Version
	}
	if m := reUpgradeHint.FindStringSubmatch(f.Text); m != nil {
		need = "gno " + m[1]
		d.Facts = append(d.Facts, Fact{Text: "the node said: \"upgrade your client to gno " + m[1] + "\""})
	}
	if strings.Contains(f.Text, "non-canonical encoding") {
		d.Facts = append(d.Facts, Fact{Text: "the node refused a non-canonical amino encoding of std.Tx (" + firstNonEmpty(f.Detail) + ")"})
	}
	d.Explanation = "The node could not decode the transaction bytes your client sent. Since v1.8.0, nodes refuse transactions in a non-canonical encoding, which older gnokey builds (and builds from the chain/onyx or chain/mainnet tags) produce. Nothing about your package or call is wrong."
	d.Fix = fmt.Sprintf("Rebuild gnokey from %s or newer. The network runs %s:\n  go install github.com/gnolang/gno/gno.land/cmd/gnokey@%s\nThen re-run the same command.", need, version, version)
	d.Facts = append(d.Facts, Fact{Text: "the network's current release is listed in misc/deployments/onyx.gno.land/UPGRADES.md: " + version})
	return d
}

func ruleSignature(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	if !strings.Contains(f.Text, "signature verification failed") && !strings.Contains(f.Text, "invalid sequence") {
		return nil
	}
	d := &Diagnosis{Class: SigFailure, Label: Inferred, Confidence: "medium"}
	d.Explanation = "The chain recomputed the bytes you signed and the signature did not match. A gnokey signature covers the chain-id, the account number and the account sequence, so one of those differs from what the chain expects."
	causes := []string{}
	// Mechanical check: ask the node in -remote for its chain-id.
	if f.Cmd != nil && e.Chain != nil {
		remote, rok := f.Cmd.Get("remote")
		cid, cok := f.Cmd.Get("chainid")
		if rok && cok && remote != "" {
			if nodeID, proof, err := chain.NodeChainID(ctx, e.Chain.HTTP, e.remoteForQuery(remote)); err == nil && nodeID != "" {
				proof.Curl = strings.Replace(proof.Curl, e.remoteForQuery(remote), strings.TrimRight(remote, "/"), 1)
				if nodeID != cid {
					d.Label, d.Confidence = Verified, ""
					d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the node at %s is chain %q; your command signs for %q", remote, nodeID, cid), Proof: &proof})
					d.Explanation += fmt.Sprintf(" Here it is the chain-id: you signed for %q and sent it to a node of chain %q.", cid, nodeID)
					d.Fix = "Sign for the chain you send to: -chainid " + nodeID + "."
					d.Command = e.command(f, map[string]string{"chainid": nodeID})
					return d
				}
				d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("-chainid %q matches the node at %s, so the chain-id is not the cause", cid, remote), Proof: &proof})
			}
		}
	}
	if f.Cmd != nil && e.Chain != nil {
		if cid, ok := f.Cmd.Get("chainid"); ok && cid != e.Chain.Net.ChainID {
			d.Label, d.Confidence = Verified, ""
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("your command signs for chain-id %q but %s is %q", cid, e.Chain.Net.Name, e.Chain.Net.ChainID)})
			d.Explanation += fmt.Sprintf(" Here it is the chain-id: you signed for %q, and the network you sent to is %q.", cid, e.Chain.Net.ChainID)
			d.Command = e.command(f, map[string]string{"chainid": e.Chain.Net.ChainID})
			d.Fix = "Sign for the right chain-id: -chainid " + e.Chain.Net.ChainID + "."
			return d
		}
	}
	if f.Cmd != nil && e.Chain == nil {
		if cid, ok := f.Cmd.Get("chainid"); ok {
			causes = append(causes, fmt.Sprintf("-chainid %q must equal the chain-id of the node in -remote (Onyx is onyx-1; a local gnodev is dev)", cid))
		}
	}
	if e.Chain != nil && f.Msg != nil && f.Msg.Caller != "" {
		if acc, proof, err := e.Chain.Account(ctx, f.Msg.Caller); err == nil && acc.Exists {
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s has account number %d and sequence %d now", acc.Address, acc.AccountNumber, acc.Sequence), Proof: &proof})
			causes = append(causes, fmt.Sprintf("if you sign offline, pass -account-number %d -account-sequence %d", acc.AccountNumber, acc.Sequence))
		}
	}
	if len(causes) == 0 {
		causes = append(causes, "chain-id: -chainid must match the node in -remote (onyx-1 for Onyx)")
	}
	causes = append(causes,
		"stale sequence: another tx from the same key landed between reading the sequence and broadcasting (common in scripts that send in parallel, or after a gnodev reload); re-run so gnokey reads the sequence again",
		"wrong key: the key name or -home points at a different key than the account you expect")
	d.Fix = "Check, in this order:\n  - " + strings.Join(dedupe(causes), "\n  - ")
	if e.Chain != nil {
		d.Command = e.command(f, map[string]string{"chainid": e.Chain.Net.ChainID})
	}
	return d
}

func ruleInsufficientFee(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reInsufficientFee.FindStringSubmatch(f.Text)
	if m == nil && !strings.Contains(f.Text, "insufficient fee") {
		return nil
	}
	if m == nil {
		// "insufficient fee error" with no detail: still the class, less precise.
		if strings.Contains(f.Text, "insufficient funds") {
			return nil
		}
	}
	d := &Diagnosis{Class: InsufficientFee, Label: Verified}
	gw := f.GasWanted
	var paid chain.Coin
	if m != nil {
		gw, _ = strconv.ParseInt(m[1], 10, 64)
		amt, _ := strconv.ParseInt(m[2], 10, 64)
		paid = chain.Coin{Amount: amt, Denom: m[3]}
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the chain said: got gas-wanted %s with gas-fee %s", fmtInt(gw), paid)})
	} else if f.GasFee.Amount > 0 {
		paid = f.GasFee
	}
	gp := e.gasPrice(ctx, f, &d.Facts)
	min := gp.MinFee(gw)
	if n := reNodeRequired.FindStringSubmatch(f.Text); n != nil {
		req, _ := strconv.ParseInt(n[1], 10, 64)
		if req > min {
			min = req
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the node you broadcast to requires at least %dugnot (its own min_gas_prices)", req)})
		}
	}
	d.Explanation = fmt.Sprintf("The fee is checked as a rate: gas-fee ÷ gas-wanted must be at least the chain's gas price, %s. For -gas-wanted %s that is at least %sugnot; you offered %s. The transaction was refused before execution, so nothing was charged.",
		gp, fmtInt(gw), fmtInt(min), paidString(paid))
	d.Fix = fmt.Sprintf("Raise -gas-fee to at least %dugnot (ceil(%d × %d ÷ %d)). Raising -gas-wanted raises the minimum fee with it.", min, gw, gp.Price.Amount, gp.Gas)
	d.Command = e.command(f, map[string]string{"gas-fee": fmt.Sprintf("%dugnot", min), "gas-wanted": strconv.FormatInt(gw, 10)})
	d.CommandNote = "fee = the exact minimum at the current gas price; the price can rise under load, so re-run hangover if it is refused again"
	return d
}

func paidString(c chain.Coin) string {
	if c.Amount == 0 && c.Denom == "" {
		return "less"
	}
	return c.String()
}

func ruleRunRestricted(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reRunRestricted.FindStringSubmatch(f.Text)
	if m == nil {
		return nil
	}
	d := &Diagnosis{Class: RunRestricted, Label: Verified}
	d.Facts = append(d.Facts, Fact{Text: m[1] + " is not in the vm run_submitters param"})
	if e.Chain != nil {
		if list, proof, err := e.Chain.ParamStrings(ctx, "vm:p:run_submitters"); err == nil {
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("run_submitters on %s: %v", e.Chain.Net.ChainID, list), Proof: &proof})
		}
	}
	d.Explanation = "This chain only accepts `gnokey maketx run` (MsgRun) from an allowlist in the vm run_submitters param. On Onyx it holds one address, as on mainnet. A MsgRun from any other key is refused whatever the script does."
	d.Fix = "Do the same work with `gnokey maketx call` against an exported function of a realm, or deploy a small realm that wraps it and call that. To query state without a transaction, use `gnokey query vm/qeval`."
	return d
}

func ruleInsufficientFunds(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	d := &Diagnosis{Class: InsufficientFunds, Label: Verified}
	faucet := "https://faucet.gno.land"
	caller := ""
	if f.Msg != nil {
		caller = f.Msg.Caller
	}
	switch {
	case reFeeFunds.MatchString(f.Text):
		m := reFeeFunds.FindStringSubmatch(f.Text)
		have, _ := strconv.ParseInt(m[1], 10, 64)
		need, _ := strconv.ParseInt(m[3], 10, 64)
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the chain said: balance %s%s < fee %s%s", fmtInt(have), m[2], fmtInt(need), m[4])})
		d.Explanation = fmt.Sprintf("The account cannot pay the gas fee: it holds %s%s and the fee is %s%s. The fee is paid before anything runs.", fmtInt(have), m[2], fmtInt(need), m[4])
		short := need - have
		d.Fix = fmt.Sprintf("Either lower -gas-fee (the minimum is gas-wanted × the gas price; run `hangover fix` to size it) or add at least %s%s to the account (%s for Onyx).", fmtInt(short), m[2], faucet)
		if f.GasWanted > 0 {
			gp := e.gasPrice(ctx, f, &d.Facts)
			min := gp.MinFee(f.GasWanted)
			if min < have {
				d.Fix = fmt.Sprintf("Your fee is far above the minimum. For -gas-wanted %s the chain needs only %dugnot at %s, which this account can pay.", fmtInt(f.GasWanted), min, gp)
				d.Command = e.command(f, map[string]string{"gas-fee": fmt.Sprintf("%dugnot", min)})
			}
		}
	case reNoAccount.MatchString(f.Text):
		m := reNoAccount.FindStringSubmatch(f.Text)
		caller = m[1]
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the chain said: account %s does not exist", m[1])})
		if e.Chain != nil {
			if bal, proof, err := e.Chain.Balance(ctx, m[1]); err == nil {
				d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("balance of %s on %s now: %sugnot", m[1], e.Chain.Net.ChainID, fmtInt(bal)), Proof: &proof})
			}
		}
		d.Explanation = "An account exists on chain only once it has received coins. This key has never been funded on this network, so it cannot pay any fee."
		d.Fix = fmt.Sprintf("Fund %s first: on Onyx use %s (choose Onyx, paste the address). Then re-run the same command.", m[1], faucet)
	case reLockDeposit.MatchString(f.Text):
		m := reLockDeposit.FindStringSubmatch(f.Text)
		d.Facts = append(d.Facts, Fact{Text: "the chain said: lockStorageDeposit failed for realm " + m[1] + " (insufficient coins)"})
		d.Explanation = fmt.Sprintf("The call stored new data in %s, and every stored byte locks a storage deposit paid by the caller. The caller's balance could not cover that deposit after the fee, so the call was rolled back.", m[1])
		d.Fix = "Add funds to the calling account (" + faucet + " on Onyx), or call with less data. Run `hangover fix -- <your command>` to see the deposit the call needs (STORAGE FEE in the simulation)."
		e.addBalance(ctx, caller, d)
	case strings.Contains(f.Text, "insufficient coins") || strings.Contains(f.Text, "insufficient funds"):
		d.Explanation = "The account does not hold enough coins for what the transaction moves: the -send amount (or a transfer the realm makes on your behalf) plus the fee."
		if f.Msg != nil && f.Msg.Send != "" {
			d.Facts = append(d.Facts, Fact{Text: "the transaction sends " + f.Msg.Send})
		}
		d.Fix = "Send less, or fund the account (" + faucet + " on Onyx)."
		e.addBalance(ctx, caller, d)
	default:
		return nil
	}
	return d
}

func (e *Engine) addBalance(ctx context.Context, addr string, d *Diagnosis) {
	if e.Chain == nil || addr == "" {
		return
	}
	if bal, proof, err := e.Chain.Balance(ctx, addr); err == nil {
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("balance of %s on %s now: %sugnot", addr, e.Chain.Net.ChainID, fmtInt(bal)), Proof: &proof})
	}
}

func ruleOutOfGas(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reOOG.FindStringSubmatch(f.Text)
	if m == nil && !strings.Contains(f.Text, "out of gas") {
		return nil
	}
	d := &Diagnosis{Class: OutOfGas, Label: Verified}
	used, wanted := f.GasUsed, f.GasWanted
	op := ""
	if m != nil {
		used, _ = strconv.ParseInt(m[1], 10, 64)
		wanted, _ = strconv.ParseInt(m[2], 10, 64)
		op = strings.TrimSpace(m[3])
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the chain said: gas used %s exceeds gas wanted %s during operation %s", fmtInt(used), fmtInt(wanted), op)})
	}
	// A simulation runs at the consensus maximum, so its gas used is the whole
	// requirement. A failure in a block stops at gas wanted, so its gas used is
	// only how far it got.
	fullMeasure := op == "simulation" || (f.Out != nil && f.Out.Simulated && f.Out.Suggested > 0 && used > wanted)
	if fullMeasure && used > 0 {
		need := e.withHeadroom(used, 10000)
		gp := e.gasPrice(ctx, f, &d.Facts)
		fee := gp.MinFee(need)
		d.Explanation = fmt.Sprintf("The transaction needs %s gas and you allowed %s. gnokey's simulation ran it at the consensus maximum and measured the whole requirement, so this number is exact for the current chain state. Nothing was broadcast or charged.", fmtInt(used), fmtInt(wanted))
		d.Fix = fmt.Sprintf("Set -gas-wanted to %s (%s measured + %d%% headroom) and -gas-fee to %dugnot (the minimum for that gas at %s).", fmtInt(need), fmtInt(used), int(e.headroom()*100), fee, gp)
		d.Command = e.command(f, map[string]string{"gas-wanted": strconv.FormatInt(need, 10), "gas-fee": fmt.Sprintf("%dugnot", fee)})
		d.CommandNote = fmt.Sprintf("gas-wanted = simulated %s × %.2f, rounded up to 10,000; gas-fee = ceil(gas-wanted × %s)", fmtInt(used), 1+e.headroom(), gp)
		return d
	}
	where := ""
	if op != "" {
		where = " (it stopped in " + op + ")"
	}
	d.Explanation = fmt.Sprintf("The transaction ran out of gas in a block%s. It stopped at %s gas because that is what -gas-wanted allowed, so %s is only how far it got, not what it needs: raising -gas-wanted a little above it usually fails again. The fee was charged and every state change was rolled back.", where, fmtInt(wanted), fmtInt(used))
	if op == "AddInertPackagePreprocess" || op == "AddPackagePreprocess" {
		d.Explanation += " It ran out while pre-processing the package source: addpkg gas grows with source size."
	}
	d.Fix = "Measure the real requirement with a simulation, which runs at the consensus maximum and costs nothing:\n  hangover fix -- <your gnokey command>\nIt prints the command with -gas-wanted and -gas-fee sized from the measurement."
	if f.Cmd != nil || f.Msg != nil {
		cmd := e.command(f, map[string]string{})
		if cmd != "" {
			d.Command = "hangover fix -- " + cmd
			d.CommandNote = "a failed tx does not reveal the real gas need; this command simulates and sizes it"
		}
	}
	return d
}

func ruleStorageDeposit(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reDeposit.FindStringSubmatch(f.Text)
	if m == nil {
		return nil
	}
	req, _ := strconv.ParseInt(m[1], 10, 64)
	bytes, _ := strconv.ParseInt(m[3], 10, 64)
	d := &Diagnosis{Class: StorageDeposit, Label: Verified}
	d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the chain said: requires %s%s for %s bytes", fmtInt(req), m[2], fmtInt(bytes))})
	price := int64(0)
	if e.Chain != nil {
		if s, proof, err := e.Chain.ParamString(ctx, "vm:p:storage_price"); err == nil {
			if c, err := chain.ParseCoin(s); err == nil {
				price = c.Amount
				d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("storage price on %s: %s per byte", e.Chain.Net.ChainID, s), Proof: &proof})
			}
		}
	}
	if price == 0 && bytes > 0 {
		price = req / bytes
	}
	newCap := e.withHeadroom(req, 1000)
	capWas := ""
	if f.Msg != nil && f.Msg.MaxDeposit != "" {
		capWas = f.Msg.MaxDeposit
	}
	d.Explanation = fmt.Sprintf("Every byte a transaction adds to state locks a storage deposit of %dugnot. This one adds %s bytes, so it must lock %sugnot, and the deposit cap", price, fmtInt(bytes), fmtInt(req))
	if capWas != "" {
		d.Explanation += " (-max-deposit " + capWas + ")"
	}
	d.Explanation += " is lower. The deposit is locked, not spent: deleting the data later releases it."
	d.Fix = fmt.Sprintf("Set -max-deposit to %dugnot (%s × %d%% headroom), or store less.", newCap, fmtInt(req), 100+int(e.headroom()*100))
	if f.Msg != nil && f.Msg.Type == "MsgAddPackage" {
		d.Fix += " On Onyx a parked addpkg carries its cap to the enable step, so re-submit the addpkg with the new -max-deposit."
	}
	d.Command = e.command(f, map[string]string{"max-deposit": fmt.Sprintf("%dugnot", newCap)})
	d.CommandNote = fmt.Sprintf("max-deposit = %s bytes × %dugnot × %.2f, rounded up to 1,000", fmtInt(bytes), price, 1+e.headroom())
	return d
}

func ruleNamespace(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reNamespace.FindStringSubmatch(f.Text)
	if m == nil {
		return nil
	}
	addr, ns := m[1], m[2]
	d := &Diagnosis{Class: Namespace, Label: Verified}
	d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the chain said: %s is not authorized to deploy to namespace %q", addr, ns)})
	path := ""
	if f.Msg != nil {
		path = f.Msg.PkgPath
	}
	newPath := ""
	if path != "" {
		newPath = replaceNamespace(path, addr)
	}
	d.Explanation = fmt.Sprintf("Name-based deploy authorization is on: a package under gno.land/{p,r}/%s/… can only be added by the owner of the registered name %q. Every address owns its own namespace, gno.land/{p,r}/<address>/…, with no registration.", ns, ns)
	if e.Chain != nil && newPath != "" {
		if meta, proof, err := e.Chain.PkgMeta(ctx, newPath); err == nil {
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s is %s on %s", newPath, meta.Status, e.Chain.Net.ChainID), Proof: &proof})
		}
	}
	if newPath != "" {
		d.Fix = fmt.Sprintf("Deploy under your address namespace instead: -pkgpath %s (and set module = %q in gnomod.toml). To use %q you must own that registered name.", newPath, newPath, ns)
		d.Command = e.command(f, map[string]string{"pkgpath": newPath})
	} else {
		d.Fix = fmt.Sprintf("Deploy under gno.land/r/%s/<name> (your address namespace), or own the registered name %q.", addr, ns)
	}
	return d
}

var reNSPath = regexp.MustCompile(`^(gno\.land/[rp]/)([^/]+)(/.*)?$`)

func replaceNamespace(path, addr string) string {
	m := reNSPath.FindStringSubmatch(path)
	if m == nil {
		return ""
	}
	return m[1] + addr + m[3]
}

func rulePkgExists(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	d := &Diagnosis{Class: PkgExists, Label: Verified}
	path := ""
	if m := rePkgAwaiting.FindStringSubmatch(f.Text); m != nil {
		path = m[1]
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the chain said: %s is already awaiting approval, submitted by %s", m[1], m[2])})
		d.Explanation = fmt.Sprintf("Another key (%s) already parked a package at this path and it is waiting for an approver. Only that submitter may replace it.", m[2])
	} else if m := rePkgExists.FindStringSubmatch(f.Text); m != nil {
		path = m[1]
		d.Facts = append(d.Facts, Fact{Text: "the chain said: package already exists: " + m[1]})
		d.Explanation = "A public package path is written once: a deployed package cannot be replaced or upgraded in place."
	} else if strings.Contains(f.Text, "package already exists") {
		if f.Msg != nil {
			path = f.Msg.PkgPath
		}
		d.Explanation = "A public package path is written once: a deployed package cannot be replaced or upgraded in place."
	} else {
		return nil
	}
	if e.Chain != nil && path != "" {
		if meta, proof, err := e.Chain.PkgMeta(ctx, path); err == nil {
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s is %s (creator %s, height %d)", path, meta.Status, meta.Creator, meta.Height), Proof: &proof})
		}
	}
	next := ""
	if path != "" {
		next = nextVersion(path)
		if e.Chain != nil {
			for i := 0; i < 8; i++ {
				meta, proof, err := e.Chain.PkgMeta(ctx, next)
				if err != nil {
					break
				}
				if meta.Status == "absent" {
					d.Facts = append(d.Facts, Fact{Text: next + " is free", Proof: &proof})
					break
				}
				next = nextVersion(next)
			}
		}
	}
	if next != "" {
		d.Fix = fmt.Sprintf("Deploy the new code at a new path: -pkgpath %s (a version suffix keeps the package name; update module in gnomod.toml). Callers then import the new path.", next)
		d.Command = e.command(f, map[string]string{"pkgpath": next})
	} else {
		d.Fix = "Deploy at a new path, such as the same path with a /v2 suffix."
	}
	return d
}

var reVersion = regexp.MustCompile(`^(.*)/v(\d+)$`)

// nextVersion: foo -> foo/v2, foo/v2 -> foo/v3.
func nextVersion(path string) string {
	if m := reVersion.FindStringSubmatch(path); m != nil {
		n, _ := strconv.Atoi(m[2])
		return fmt.Sprintf("%s/v%d", m[1], n+1)
	}
	return path + "/v2"
}

func ruleUnspendableSend(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	if !strings.Contains(f.Text, "coins cannot be sent to a pure package") && !strings.Contains(f.Text, "cannot carry a payment") {
		return nil
	}
	d := &Diagnosis{Class: UnspendableSend, Label: Verified}
	if strings.Contains(f.Text, "cannot carry a payment") {
		d.Explanation = "Under the inert code policy (Onyx) an addpkg only parks the package; its init() runs later, in the approver's enable transaction, which sends nothing. So the chain refuses an addpkg that carries -send: nothing could ever receive the coins. (The chain reports this with the generic text \"coins cannot be sent to a pure package\".)"
		d.Fix = "Remove -send from the addpkg. Once the package is live, fund it with a separate `gnokey maketx send` to its address."
	} else {
		d.Explanation = "A pure package (gno.land/p/…) has no state and no banker, so coins sent to it could never be spent. The chain refuses the -send."
		d.Fix = "Remove -send, or deploy the code as a realm (gno.land/r/…) if it must hold coins."
	}
	if detail := f.Detail; detail != "" {
		d.Facts = append(d.Facts, Fact{Text: "the chain said: " + detail})
	}
	d.Command = e.command(f, map[string]string{}, "send")
	return d
}

func ruleNotApprover(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reNotApprover.FindStringSubmatch(f.Text)
	if m == nil {
		return nil
	}
	d := &Diagnosis{Class: NotApprover, Label: Verified}
	d.Facts = append(d.Facts, Fact{Text: m[1] + " is not in the vm pkg_approvers param"})
	if e.Chain != nil {
		if list, proof, err := e.Chain.ParamStrings(ctx, "vm:p:pkg_approvers"); err == nil {
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("pkg_approvers on %s: %d addresses", e.Chain.Net.ChainID, len(list)), Proof: &proof})
		}
	}
	d.Explanation = "MsgEnablePackage (gnokey maketx enablepkg) is the approver's half of a deploy under the inert policy. Only addresses in pkg_approvers may send it; the creator cannot enable their own package."
	d.Fix = "Wait for an approver to enable it: on Onyx the gpao oracle enables a package that type-checks within seconds to minutes. Check it with `hangover pkg <path>`."
	return d
}

// ruleStaleApproval: an approver's MsgEnablePackage names the source hash
// (and, newer, the addpkg height) it reviewed. A re-submitted addpkg changes
// what is parked, so the old approval no longer applies
// (gno.land/pkg/sdk/vm/keeper_inert.go:131-148).
func ruleStaleApproval(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reStaleApproval.FindStringSubmatch(f.Text)
	if m == nil {
		return nil
	}
	d := &Diagnosis{Class: StaleApproval, Label: Verified}
	d.Facts = append(d.Facts, Fact{Text: "the enable was refused for " + m[1] + ": " + m[2]})
	if e.Chain != nil {
		if meta, proof, err := e.Chain.PkgMeta(ctx, m[1]); err == nil {
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s is %s now (parked at height %d)", m[1], meta.Status, meta.Height), Proof: &proof})
		}
	}
	d.Explanation = "The approver reviewed one submission of " + m[1] + ", but the package was re-submitted (a new addpkg to the same parked path) before the approval landed. An approval covers exactly the source and submission it reviewed, so the VM refused to enable the newer one."
	d.Fix = "Nothing is wrong with your key. Stop re-submitting and let the approver review the latest submission; each new addpkg restarts the review. Watch it with `hangover pkg " + m[1] + "`."
	return d
}

var (
	reWrongArgs   = regexp.MustCompile(`wrong number of arguments in call to (\w+): want (\d+) got (\d+)`)
	reNotDeclared = regexp.MustCompile(`name (\w+) not declared`)
	reNonCrossing = regexp.MustCompile(`function (\w+) is non-crossing and cannot be called with MsgCall`)
	reParseArg    = regexp.MustCompile(`error parsing (\w+) ("[^"]*")`)
)

// ruleBadCall: a MsgCall that does not match the function it names. The VM
// reports these as recovered panics from Call (gno.land/pkg/sdk/vm/keeper.go:1355,
// 1441, convert.go) or the name lookup (gnovm/pkg/gnolang/nodes.go:1856).
func ruleBadCall(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	isCall := (f.Msg != nil && f.Msg.Type == "MsgCall") || (f.Cmd != nil && f.Cmd.Kind() == "call")
	if !isCall {
		return nil
	}
	pkg, fn := "", ""
	if f.Msg != nil {
		pkg, fn = f.Msg.PkgPath, f.Msg.Func
	} else if f.Cmd != nil {
		pkg, _ = f.Cmd.Get("pkgpath")
		fn, _ = f.Cmd.Get("func")
	}
	help := "the realm's function list: " + strings.TrimSuffix(e.gnowebOr("https://onyx.testnets.gno.land"), "/") + "/" + strings.TrimPrefix(pkg, "gno.land/") + "$help"
	d := &Diagnosis{Class: BadCall, Label: Verified}
	switch {
	case reWrongArgs.MatchString(f.Text):
		m := reWrongArgs.FindStringSubmatch(f.Text)
		want, _ := strconv.Atoi(m[2])
		got, _ := strconv.Atoi(m[3])
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s takes %d parameters counting `cur realm`; the call supplied %d", m[1], want, got)})
		d.Explanation = fmt.Sprintf("%s.%s takes %d arguments after `cur realm`, but the call passed %d. Every -args flag is one argument, in order; `cur realm` is filled in by the chain and must not be passed.", pkg, m[1], want-1, got-1)
		d.Fix = fmt.Sprintf("Pass exactly %d -args, in the order of the function's parameters; see %s.", want-1, help)
		if f.Msg != nil && got < want {
			for _, a := range f.Msg.Args {
				if strings.ContainsAny(a, " \t") && (strings.Contains(a, `"`) || len(f.Msg.Args) < want-1) {
					d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("one argument was %q: several values packed into a single -args", a)})
					d.Fix = fmt.Sprintf("Give each value its own flag: -args %s. The shell quotes inside one -args are passed literally. ", strings.Join(splitPacked(a), " -args ")) + d.Fix
					break
				}
			}
		}
	case reNonCrossing.MatchString(f.Text):
		m := reNonCrossing.FindStringSubmatch(f.Text)
		d.Explanation = fmt.Sprintf("%s does not take `cur realm` as its first parameter, so it is a read-only (non-crossing) function. MsgCall can only call crossing functions.", m[1])
		d.Fix = fmt.Sprintf("Read it without a transaction: `gnokey query vm/qeval -data \"%s.%s(...)\" -remote https://rpc.onyx.testnets.gno.land:443`, or open %s. If it should change state, make it `func %s(cur realm, ...)`.", pkg, m[1], strings.TrimSuffix(help, "$help"), m[1])
	case reParseArg.MatchString(f.Text):
		m := reParseArg.FindStringSubmatch(f.Text)
		d.Explanation = fmt.Sprintf("One of the -args could not be converted to the parameter's type: %s %s. Arguments are strings on the command line, parsed by the VM into the declared types.", m[1], m[2])
		d.Fix = fmt.Sprintf("Give a valid %s for that parameter (an empty -args \"\" is not a number); see %s.", m[1], help)
	case reNotDeclared.MatchString(f.Text):
		m := reNotDeclared.FindStringSubmatch(f.Text)
		if fn != "" && m[1] != fn {
			return nil
		}
		d.Explanation = fmt.Sprintf("%s has no function named %s. Names are case-sensitive, and only exported (capitalised) functions can be called.", firstNonEmpty(pkg, "The package"), m[1])
		d.Fix = "Check the name against " + help + "."
	default:
		return nil
	}
	return d
}

// splitPacked splits `"Season 2" 7` into shell-quoted words for display.
func splitPacked(a string) []string {
	var out []string
	for _, w := range gnokey.SplitShell(a) {
		out = append(out, gnokey.Quote(w))
	}
	return out
}

func (e *Engine) gnowebOr(def string) string {
	if e.Chain != nil && e.Chain.Net.Gnoweb != "" {
		return e.Chain.Net.Gnoweb
	}
	return def
}

func ruleCompile(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	isTC := strings.Contains(f.Text, "type check failed") || strings.Contains(f.Text, "gnoTypeCheckError")
	errs := parseCompileErrors(f.Text)
	migs := kb.MatchError(f.Text)
	if !isTC && len(errs) == 0 && len(migs) == 0 {
		return nil
	}
	d := &Diagnosis{Class: Compile, Label: Verified, Compile: errs, Migrations: migs}
	if len(errs) > 0 {
		first := errs[0]
		d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s:%d:%d: %s", first.File, first.Line, first.Col, first.Msg)})
	}
	d.Explanation = "The package does not type-check against the chain's Gno version, so the VM refused it."
	if f.Msg != nil && f.Msg.Type == "MsgEnablePackage" {
		d.Explanation += " This failed at enable time: on Onyx type-checking runs when an approver enables the parked package, not when you addpkg."
	}
	if len(migs) > 0 {
		var parts []string
		for _, mg := range migs {
			parts = append(parts, fmt.Sprintf("%s: replace `%s` with `%s`. %s", mg.Title, mg.Old, mg.New, mg.Hint))
		}
		d.Explanation += " The error matches a known API change: code written for an older Gno release."
		d.Fix = strings.Join(parts, "\n")
	} else {
		d.Fix = "Fix the errors listed, then check locally with `gno lint ./<pkgdir>` (from a gno build matching the network) before deploying again."
	}
	return d
}

func parseCompileErrors(text string) []CompileError {
	var out []CompileError
	seen := map[string]bool{}
	for _, m := range reCompileLine.FindAllStringSubmatch(text, -1) {
		line, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		file := m[1]
		key := fmt.Sprintf("%s:%d:%d", file, line, col)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, CompileError{File: file, Line: line, Col: col, Msg: strings.TrimSpace(m[4])})
	}
	return out
}

func ruleInvalidPath(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	if !strings.Contains(f.Text, "invalid package path") && !strings.Contains(f.Text, "does not match path element") &&
		!strings.Contains(f.Text, "invalid domain:") && !strings.Contains(f.Text, "must be valid realm or p package path") &&
		!strings.Contains(f.Text, "invalid gnomod.toml") && !strings.Contains(f.Text, "gnomod.toml not in mem package") {
		return nil
	}
	d := &Diagnosis{Class: InvalidPath, Label: Verified}
	detail := f.Detail
	d.Facts = append(d.Facts, Fact{Text: "the chain said: " + firstNonEmpty(detail, "invalid package path")})
	switch {
	case strings.Contains(f.Text, "does not match path element"):
		re := regexp.MustCompile(`package name "([^"]+)" does not match path element "([^"]+)"`)
		if m := re.FindStringSubmatch(f.Text); m != nil {
			d.Explanation = fmt.Sprintf("The last element of -pkgpath must equal the package name declared in the .gno files (a /vN suffix is skipped). The files say `package %s` but the path ends in %q.", m[1], m[2])
			path := ""
			if f.Msg != nil {
				path = f.Msg.PkgPath
			}
			if path != "" && strings.HasSuffix(path, "/"+m[2]) {
				fixed := strings.TrimSuffix(path, m[2]) + m[1]
				d.Fix = fmt.Sprintf("Either rename the package to `package %s`, or deploy at -pkgpath %s.", m[2], fixed)
				d.Command = e.command(f, map[string]string{"pkgpath": fixed})
			} else {
				d.Fix = fmt.Sprintf("Make them agree: `package %s` at a path ending in /%s, or rename one of them.", m[2], m[2])
			}
		}
	case strings.Contains(f.Text, "unsorted files"):
		d.Explanation = "The package's files must be sorted by name inside the message. gnokey does this for you; this tx was built by another client that did not."
		d.Fix = "Sort the files by name before signing, or deploy with gnokey maketx addpkg."
	case strings.Contains(f.Text, "gnomod.toml not in mem package"):
		d.Explanation = "Every package needs a gnomod.toml among its files, and this addpkg carried none (gnovm/pkg/gnomod/parse.go:134)."
		d.Fix = "Add gnomod.toml to the package directory (module = \"<the -pkgpath>\" and gno = \"0.9\"), then deploy again; `gno mod init <path>` writes it."
	case strings.Contains(f.Text, "invalid gnomod.toml"):
		d.Explanation = "The package's gnomod.toml is not valid: " + firstNonEmpty(detail, "see the chain's message") + " (gnovm/pkg/gnomod/file.go)."
		d.Fix = "Set module = \"<the -pkgpath>\" (and gno = \"0.9\") in gnomod.toml, then deploy again."
	case strings.Contains(f.Text, "invalid domain"):
		d.Explanation = "Package paths must start with the chain domain, gno.land/."
		d.Fix = "Use -pkgpath gno.land/r/<your-address>/<name> or gno.land/p/<your-address>/<name>."
	default:
		d.Explanation = "The package path is not a valid realm (gno.land/r/…) or pure package (gno.land/p/…) path for this chain."
		d.Fix = "Use -pkgpath gno.land/r/<your-address>/<name> (or /p/ for a stateless package), with lower-case letters, digits and underscores."
	}
	return d
}

// rulePkgNotLive explains "unexpected node with location <pkg>:0:0", which
// is what a call to a package that is not live produces: either nothing was
// ever deployed there, or the package is parked by the inert policy.
func rulePkgNotLive(e *Engine, ctx context.Context, f *Failure) *Diagnosis {
	m := reUnexpectedNode.FindStringSubmatch(f.Text)
	if m == nil {
		return nil
	}
	path := m[1]
	d := &Diagnosis{Class: PkgNotLive, Label: Inferred, Confidence: "high"}
	d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the node failed with \"unexpected node with location %s:0:0\": the VM found no code for that package", path)})
	d.Explanation = fmt.Sprintf("You called %s, but there is no live code at that path, so the VM crashed looking it up (the chain reports a raw internal error).", path)
	d.Fix = "Check the path, and that the package is live: hangover pkg " + path
	if f.Tx != nil {
		// Deploy-and-call in one tx: under the inert policy the addpkg only
		// parks the code, so the call that follows finds nothing. The whole
		// tx reverted, so pkgmeta now says "absent", which would mislead.
		for i, msg := range f.Tx.Messages {
			if msg.Type == "MsgAddPackage" && msg.PkgPath == path && f.Msg != nil && f.Msg.Type == "MsgCall" {
				d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("this tx deploys %s in message %d and calls %s.%s after it", path, i+1, path, f.Msg.Func)})
				d.Explanation = fmt.Sprintf("This transaction adds %s and then calls it. Under the inert code policy an addpkg only parks the code; it runs after an approver enables it in a later transaction. So the call found no live code, and because one message failed, the whole transaction (the addpkg too) was reverted.", path)
				d.Fix = "Split it: send the addpkg on its own, wait until `hangover pkg " + path + "` says live, then send the call."
				if e.Chain != nil {
					if pol, proof, err := e.Chain.ParamString(ctx, "vm:p:code_submission_policy"); err == nil {
						d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("code_submission_policy on %s is %q", e.Chain.Net.ChainID, pol), Proof: &proof})
						if pol == "inert" {
							d.Label, d.Confidence = Verified, ""
						}
					}
				}
				return d
			}
		}
	}
	if e.Chain == nil {
		return d
	}
	meta, proof, err := e.Chain.PkgMeta(ctx, path)
	if err != nil {
		return d
	}
	d.Label, d.Confidence = Verified, ""
	d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s is %q on %s now", path, meta.Status, e.Chain.Net.ChainID), Proof: &proof})
	switch meta.Status {
	case "absent":
		d.Explanation = fmt.Sprintf("You called %s, and nothing has ever been deployed at that path: check it for a typo, or deploy the package first.", path)
		d.Fix = "Fix -pkgpath, or deploy the package before calling it."
	case "inert":
		d.Explanation = fmt.Sprintf("You called %s, but that package is parked: on this chain an addpkg only stores the code (the inert policy), and an approver must enable it before it can run. It was submitted at height %d and is still %q (%s).", path, meta.Height, meta.Status, meta.Reason)
		d.Fix = "Wait until `hangover pkg " + path + "` says live, then call again."
		e.explainParked(ctx, path, meta, d)
	case "live":
		d.Label, d.Confidence = Inferred, "medium"
		d.Explanation = fmt.Sprintf("%s is live now, but was not when this call ran: it was enabled after the call (the inert policy deploys in two steps).", path)
		d.Fix = "Call it again now."
	}
	return d
}

// explainParked looks for why a parked package was never enabled: it reads
// the original addpkg from the indexer and checks the source for removed
// imports (static, always) and with a linter (CLI only).
func (e *Engine) explainParked(ctx context.Context, path string, meta chain.PkgMeta, d *Diagnosis) {
	if meta.Height == 0 {
		return
	}
	txs, proof, err := e.Chain.TxsAtHeight(ctx, meta.Height)
	if err != nil {
		return
	}
	var files map[string]string
	for _, tx := range txs {
		for _, msg := range tx.Messages {
			if msg.Type == "MsgAddPackage" && msg.PkgPath == path {
				files = map[string]string{}
				for _, fl := range msg.Files {
					files[fl.Name] = fl.Body
				}
			}
		}
	}
	if files == nil {
		return
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("the parked source (from the addpkg tx at height %d): %s", meta.Height, strings.Join(names, ", ")), Proof: &proof})
	found := kb.ScanImports(files)
	if len(found) > 0 {
		ids := make([]string, 0, len(found))
		for id := range found {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		var fixes []string
		for _, id := range ids {
			mg, _ := kb.ByID(id)
			d.Migrations = append(d.Migrations, mg)
			d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("%s imports %q, which does not exist in the network's Gno release", strings.Join(found[id], ", "), mg.Import)})
			fixes = append(fixes, fmt.Sprintf("%s: %s", mg.Title, mg.Hint))
		}
		d.Explanation += " It will never be enabled as it is: the approver type-checks the source, and this source cannot compile on the chain's Gno version."
		d.Fix = "Fix the source, then re-submit the addpkg at the same path from the same key (a parked package can be replaced by its submitter):\n  " + strings.Join(fixes, "\n  ")
	}
	if e.Lint != nil {
		if out, err := e.Lint(ctx, path, files); err == nil && strings.TrimSpace(out) != "" {
			errs := parseCompileErrors(out)
			if len(errs) > 0 {
				d.Compile = errs
				d.Facts = append(d.Facts, Fact{Text: fmt.Sprintf("gno lint on the parked source: %s:%d: %s", errs[0].File, errs[0].Line, errs[0].Msg)})
				if len(found) == 0 {
					d.Explanation += " It will never be enabled as it is: it does not type-check."
					d.Fix = "Fix the compile errors, then re-submit the addpkg at the same path from the same key."
				}
			}
		}
	}
}

func dedupe(ss []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
