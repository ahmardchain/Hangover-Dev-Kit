# Hangover Dev Kit

[![ci](https://github.com/ahmardchain/Hangover-Dev-Kit/actions/workflows/ci.yml/badge.svg)](https://github.com/ahmardchain/Hangover-Dev-Kit/actions/workflows/ci.yml)
![network](https://img.shields.io/badge/network-onyx--1%20(gno%20v1.8.1--rc.1)-2e6f8e)
![corpus](https://img.shields.io/badge/corpus-45%20real%20failures-e3120b)

**Hangover Dev Kit: the Gno.land dev loop that explains itself.** Check your setup, deploy, call and watch with right-sized flags, and when something fails, get why and the command that works.

**Failed Gno transaction? Know why. Get the fix.** Hangover Dev Kit tells Gno.land builders exactly why a transaction failed and hands back a gnokey command that works, so no more guessing gas, fees or deposits.

**[Live playground](https://hangover-pied.vercel.app)** · [Connect your AI agent](#use-it-from-your-ai-agent-mcp) · [Live on Onyx](#on-chain-components) · [Verify every claim](VERIFY.md)

![Hangover Dev Kit in a terminal: doctor passes, a guessed-gas gnokey deploy fails, hangover explain names out_of_gas, hangover deploy sizes the flags and the package goes live, hangover call decodes a realm panic](docs/img/demo.gif)

*Real recording against Onyx, cut to 25 s: deploy fails, Hangover explains it, the sized deploy succeeds.* [Full uncut recording (78 s)](docs/img/demo.mp4) · script: [docs/demo.tape](docs/demo.tape) · cut: [scripts/cut-demo.sh](scripts/cut-demo.sh)

<sub>Recorded with [vhs](https://github.com/charmbracelet/vhs) using the faucet-funded test key `hangover-test` (g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr). The guessed-gas deploy and the `Tip 500` call fail in simulation, so nothing is broadcast and they have no tx hash. The sized deploy of `tipjar/v5` is tx `JhM4rlLK1DNK9m2G+S2z9BJDUjHkDTdsbkSxqrx+myA=` at height 1,753,963. Onyx's approvers enabled it 45 s later (09:02:18Z → 09:03:03Z). The GIF replaces that wait with a title card; the full uncut recording (78 s) shows it in real time. `$ONYX` points at a local relay to rpc.onyx.testnets.gno.land, because the recording sandbox has no direct DNS.</sub>

Hangover is a failure doctor for [Gno.land](https://gno.land). It classifies all 945 failed transactions on Onyx (up to height 1,745,114). Give it a failed Onyx transaction hash, the error gnokey printed, or the gnokey command you are about to run. It tells you the cause class, explains it in plain English, marks each claim **✔ verified** (checked against the live chain, with the query shown) or **~ inferred** (from the error text alone), and prints the corrected gnokey command with right-sized `-gas-wanted`, `-gas-fee` and `-max-deposit`.

Around that engine sits the dev loop: `hangover doctor` checks your setup against the live chain, `hangover deploy` and `hangover call` size the flags by simulation and ask before they broadcast, and `hangover watch` follows a parked package until Onyx's approvers enable it.

It ships as a CLI, a no-wallet web playground (the same engine compiled to WebAssembly), an MCP server for coding agents, and two on-chain packages: `p/…/whyfail` for structured realm errors and `r/…/casebook` for community explanations.

Built for the [Gnome Tavern hackathon](https://dorahacks.io/hackathon/gnome-tavern/detail).

## For judges: try it in 30 seconds

Open the playground: **https://hangover-pied.vercel.app**. No install, no wallet. Each link below runs a real Onyx failure on load:

[![The Hangover playground: one click on a real Onyx failure gives the cause, marked verified, the fix and the corrected gnokey command](docs/img/playground.png)](https://hangover-pied.vercel.app/?ex=onyx-deposit-cap)

| Click | What you'll see |
|---|---|
| [Deposit cap too low](https://hangover-pied.vercel.app/?ex=onyx-deposit-cap) | `storage_deposit_cap` ✔ verified: the call adds 221,063 bytes, so it must lock 22,106,300ugnot at the live 100ugnot per byte, and `-max-deposit` was 20,000,000ugnot → the corrected command with `-max-deposit 26528000ugnot`, and the math behind it |
| [Raw "internal error"](https://hangover-pied.vercel.app/?ex=onyx-call-own-parked) | our own call made before Onyx's approvers enabled the package: the chain said only "internal error" (under *what the chain said, verbatim*); Hangover says `package_not_live`: the package was enabled after the call, so call it again (marked ~ inferred, because it is live now) |
| [Structured realm panic](https://hangover-pied.vercel.app/?ex=onyx-whyfail-onchain) | `realm_panic` ✔ verified: a whyfail panic decoded exactly (code `bad_amount`, "n must be 1..100, got 500"), the on-chain source at `hangoverdemo.gno:25`, and casebook entry #1 read from Onyx |

Then paste any failed Onyx tx hash, or gnokey output, into the box.

## Project overview

**Problem.** On Onyx a failed transaction often comes back as a raw string (a calling package that is not live reports only `internal error`), an out-of-gas number that is only a lower bound, or a bare panic, and the gnokey flags that would have worked are left to guesswork. Builders in this hackathon hand-tune `-gas-wanted`, `-gas-fee` and `-max-deposit` in their READMEs ([seven of them quoted below](#the-problem)), and the chain shows the cost: 945 failed transactions on Onyx up to height 1,745,114.

**Solution.** One engine, four ways in:
- **CLI:** the dev loop (`doctor`, `deploy`, `call`, `watch`) runs every step with sized flags and explains any failure on the spot, and `tx`, `explain` and `fix` diagnose a hash, an error or a command ([The dev loop](#the-dev-loop), [Usage](#usage)).
- **Playground:** the same engine in WebAssembly, so anyone can diagnose a failure with no install and no wallet ([try it](#for-judges-try-it-in-30-seconds)).
- **MCP:** coding agents call the same diagnosis, check the setup with `doctor`, and `deploy` or `call` only after the user confirms ([Use it from your AI agent](#use-it-from-your-ai-agent-mcp)).
- **On-chain:** realms panic with structured `whyfail` errors that Hangover decodes exactly, and anyone can add an explanation to the `casebook` ([On-chain components](#on-chain-components)).

**Why it's Gno-native.** `whyfail` and `casebook` are Gno packages live on Onyx. A realm panic is traced to its source line by reading the deployed code with `vm/qfile`. Onyx's inert-package policy (addpkg parks a package until an approver enables it) is read from `vm/qpkgmeta_json`, so the raw `internal error` it causes gets a real cause. Storage deposits are computed from the live chain's storage price, not a hard-coded constant ([How it works](#how-it-works)).

## The dev loop

Five steps, one tool. Every row is a real run against Onyx with our faucet-funded test key; the full output of each is in `corpus/captures/onyx-loop-*.txt`, and the tx hashes are on chain.

| Step | Command | What it printed (real output) |
|---|---|---|
| **1. doctor** | `hangover doctor -pkgpath gno.land/r/<addr>/tipjar/v3 hangover-test` | `✔ gnokey v1.8.1-rc.1, the release onyx-1 runs` · `✔ the node is onyx-1, the same as -chainid` · `✔ 96.17016 GNOT` · `✔ may deploy under gno.land/{r,p}/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/…` · `✔ gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/tipjar/v3 is free` · `✔ 1ugnot/1000gas` · `✔ 100ugnot per byte stored` → `Ready to deploy.` ([capture](corpus/captures/onyx-loop-doctor.txt)) |
| **2. deploy** | `hangover deploy -pkgdir ./tipjar -pkgpath gno.land/r/<addr>/tipjar/v2 hangover-test` | `sized 3073491 gas measured → -gas-wanted 3690000 -gas-fee 3690ugnot` · `sent OK at height 1750496` (tx `gVTYTUW75WtXYXtGuyNQ9sk+r1br+t4jNbFeCF3JvVk=`) · `05:22:37Z … is inert (waiting for a package approver to enable it)` · `05:23:22Z … is live` ([capture](corpus/captures/onyx-loop-deploy.txt)) |
| **3. call** | `hangover call gno.land/r/<addr>/tipjar/v2.Tip 5 hangover-test` | `sized 1688883 gas measured → -gas-wanted 2030000 -gas-fee 2030ugnot -max-deposit 2000ugnot` · `sent ✔ OK at height 1750520` (tx `TYmyMCyhh5Bv+rdoK1P7vUJkgJT6TX+n7ebU/SMEtyg=`) ([capture](corpus/captures/onyx-loop-call-ok.txt)) |
| **4. watch** | `hangover watch gno.land/r/<addr>/tipjar/v2` | `05:24:15Z watch gno.land/r/g1ktg…zgzr/tipjar/v2 is live`, exit 0 ([capture](corpus/captures/onyx-loop-watch.txt)) |
| **5. debug** | `hangover call gno.land/r/<addr>/hangoverdemo.Tip 500 hangover-test` | `✗ the simulation failed, so nothing was broadcast` → `cause: realm_panic ✔ verified`, the whyfail code `"bad_amount"`, the source line `hangoverdemo.gno:25`, and casebook entry #1 ([capture](corpus/captures/onyx-loop-call-panic.txt)). Any other failure: `hangover explain` or `hangover tx <hash>` |

Every broadcast asks `[y/N]` first unless you pass `--yes`, and signing stays in gnokey: Hangover asks for the key password once (no echo) and hands it to gnokey on stdin. `deploy` exits 0 when the package is live, 3 if it is still parked when `--wait` (default 10m) runs out, and 1 with a diagnosis on any failure.

## The problem

On Onyx, a failed transaction usually explains itself badly or not at all. Builders in this hackathon wrote the workarounds into their READMEs:

> "the gas wanted is too low (20M failed for `p/clockwork`). Use `-gas-wanted 120000000 -gas-fee 120000ugnot` for `p/`…"
> ([Clockwork](https://github.com/Tharun2075/clockwork-gno))

> "**gas-wanted 500M** (400M runs out of gas from the repo layout)."
> ([Pocha Tycoon](https://github.com/kyoungraekim/pocha-tycoon))

> "10,000 ugnot was rejected as "insufficient fee" for 16M wanted; 20,000 ugnot passed"
> ([GatherProof](https://github.com/aripintu/gatherproof))

> "the deploy had capped the storage deposit at 4,000,000ugnot while the 44,396-byte package needs ~4.44M ugnot"
> ([Dragonhearth](https://github.com/Velt89/dragonhearth))

> "`not enough arguments in call to banker.NewBanker / want (banker.BankerType, banker.realm)`"
> ([BugTavern](https://github.com/lusiana27/bugtavern))

> "plain `gno.land/r/tavernboard` is unauthorized on Onyx (needs a registered name)"
> ([Tavern Board](https://github.com/agusher21/tavern-board))

> "get `tx decode error` from current Onyx nodes" ([Realm Tap](https://github.com/VuBui6667/realm-tap)), "with `signature verification failed`" ([Xanpad](https://github.com/xenon231tech/xanpad))

Each of those took someone an evening. The chain agrees: of the **945 failed transactions** on Onyx up to height 1,745,114, 568 were realm panics, 210 ran out of gas, 73 could not pay, and 32 called a package that was not live, which the chain reports as a raw `internal error`. Hangover classifies all 945 offline ([docs/VERIFIED.md §4b](docs/VERIFIED.md#4b-coverage-of-every-failed-onyx-transaction)).

## Before and after

**Before.** Hangover's own test key deployed `hangoverdemo` to Onyx and called `Claim` right away (tx `uc4gvip1…`, height 1,748,569). This is everything the chain says:

```text
error: internal error
recovered: unexpected node with location gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo:0:0
stack:
goroutine 17232 [running]:
runtime/debug.Stack()
…
```

**After.** `hangover tx uc4gvip1OWMARREEKDEKNIhmpgGD9Gm8QaC9tKINm0U=`

```text
cause: package_not_live  ~ inferred (medium confidence)
       the package called is not live (absent, or parked by the inert policy)
       tx uc4gvip1OWMARREEKDEKNIhmpgGD9Gm8QaC9tKINm0U= · height 1748569 · MsgCall · gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo.Claim

why
  gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo is live now, but was not when this call ran: it was enabled after the call (the inert policy deploys in two steps).

fix
  Call it again now.

facts
  • tx uc4gvip1OWMARREEKDEKNIhmpgGD9Gm8QaC9tKINm0U= at height 1748569: success=false, gas wanted 5000000, gas used 741800, fee 5000ugnot
  • the node failed with "unexpected node with location gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo:0:0": the VM found no code for that package
  • gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo is "live" on onyx-1 now
```

On Onyx an addpkg only parks the code; a package approver enabled `hangoverdemo` at height 1,748,576. The same `Claim` then went through: **OK** at height 1,748,592, tx `3+iCbmSxyCTviDJzFFNmAU2Ajv5fcmBGoq4fS7fSrnQ=` ([capture](corpus/captures/fixed-onyx-call-claim.txt)). The cause reads "inferred" today because the package has been live since; for a package that is still parked, the same check reads ✔ verified with the package's status as the fact (try `hangover tx nITMISb5mOfsWQVtWmNAEUkhiq7mPBjdZcs/liJm0Cs=`, corpus case 6).

Add `--proof` and every fact carries the `curl` that shows it. For an under-sized deploy, `hangover fix` measures instead of guessing:

```text
$ hangover fix --send -- gnokey maketx addpkg -pkgpath gno.land/r/<addr>/run4/counter -pkgdir testdata/pkgs/counter \
    -gas-fee 1000ugnot -gas-wanted 1000000 -max-deposit 1000ugnot -chainid hangover-local -remote http://127.0.0.1:26657 hangover-test
simulating with gnokey -simulate only (nothing is broadcast)…
measured: 3623637 gas, 5063 bytes of storage (506300ugnot deposit) · gas price 1ugnot/1000gas
gnokey maketx addpkg … -gas-fee 4350ugnot -gas-wanted 4350000 -max-deposit 608000ugnot …
# gas-wanted = 3623637 simulated × 1.20, rounded up to 10,000
# gas-fee = ceil(gas-wanted × 1ugnot/1000gas), price from auth/gasprice at http://127.0.0.1:26657
# max-deposit = 5063 bytes → 506300ugnot locked × 1.20, rounded up to 1,000
---- gnokey ----
OK!
GAS USED:   3623757
HEIGHT:     306
```

(verbatim in [`corpus/captures/fixed-addpkg-oog.txt`](corpus/captures/fixed-addpkg-oog.txt); without `--send` it only prints the command.)

## How it works

```mermaid
flowchart LR
  A["tx hash"] --> I["Onyx indexer<br/>(RPC has tx_index off)"]
  B["gnokey output"] --> P["parse output + command"]
  C["gnokey command"] --> S["gnokey -simulate only"]
  I --> R
  P --> R
  S --> R
  R["rules<br/>(each keyed to a verified<br/>error string)"] --> Q["live checks on the RPC<br/>params · gas price · pkgmeta<br/>qfile · qeval · /status"]
  Q --> D["diagnosis<br/>class · ✔/~ · why · fix · command · proofs"]
  R -.->|"unknown or panic"| K["r/…/casebook"]
  K -.-> D
```

1. **Normalize** the input into one failure: the message that failed, gas wanted and used, the deepest error line, and the user's command if known.
2. **Classify** with ordered rules. Every rule matches an error string checked in the gno source of the release Onyx runs ([docs/VERIFIED.md](docs/VERIFIED.md) lists each with its file and line).
3. **Verify** with live queries. A rule is labelled ✔ only when a chain query confirmed it: the storage price for a deposit, the node's real chain id for a signature failure, `vm/qpkgmeta_json` for a parked package, `vm/qfile` for the source line of a panic, `r/sys/names` for a namespace. Offline, the same rule says ~ inferred.
4. **Fix** by rewriting the user's command: simulated gas + 20% (simulation runs at the consensus maximum, so its number is the true need; an on-chain out-of-gas number is only a lower bound), the minimum fee at the live gas price, and the storage deposit from the live storage price.

## Failure classes

The same list, with a real failure to run for each class, is on the site: **[hangover-pied.vercel.app/classes.html](https://hangover-pied.vercel.app/classes.html)**.

<!-- classes:start -->
| Class | Meaning | Typical fix Hangover gives | Real example |
|---|---|---|---|
| `out_of_gas` | the transaction ran out of gas | sized `-gas-wanted`/`-gas-fee` from a simulation | [run it](https://hangover-pied.vercel.app/?ex=onyx-addpkg-oog) |
| `insufficient_fee` | the fee is below the chain's minimum gas price | the minimum fee for your `-gas-wanted` | [run it](https://hangover-pied.vercel.app/?ex=onyx-addpkg-fee) |
| `storage_deposit_cap` | the storage deposit needed is above -max-deposit | `-max-deposit` = bytes × storage price × 1.2 | [run it](https://hangover-pied.vercel.app/?ex=onyx-deposit-cap) |
| `insufficient_funds` | the account cannot pay the fee, deposit or send | the faucet, or the much lower fee you actually need | [run it](https://hangover-pied.vercel.app/?ex=onyx-lock-deposit-funds) |
| `namespace_unauthorized` | the key may not deploy under that namespace | your address namespace path (checked live) | [run it](https://hangover-pied.vercel.app/?ex=onyx-namespace) |
| `package_exists` | a package already exists at that path | the next free `/vN` path (checked live) | [run it](https://hangover-pied.vercel.app/?ex=onyx-pkg-exists) |
| `invalid_package_path` | the package path or files are not valid | the matching path, or the file fix | [run it](https://hangover-pied.vercel.app/?ex=onyx-unsorted-files) |
| `compile_error` | the package does not type-check | the API migration from [`kb/migrations.yaml`](kb/migrations.yaml) | [run it](https://hangover-pied.vercel.app/?ex=local-addpkg-typecheck) |
| `realm_panic` | the realm panicked | the panicking line from on-chain source; exact code for `whyfail` panics | [run it](https://hangover-pied.vercel.app/?ex=onyx-whyfail-onchain) |
| `signature` | signature verification failed (chain-id, account or sequence) | the node's real chain id (read from `/status`) | [run it](https://hangover-pied.vercel.app/?ex=onyx-chainid) |
| `tx_decode` | the node could not decode the transaction (client too old) | the matching gnokey release | [run it](https://hangover-pied.vercel.app/?ex=onyx-old-gnokey) |
| `package_not_live` | the package called is not live (absent, or parked by the inert policy) | wait, split deploy and call, or why it will never be enabled | [run it](https://hangover-pied.vercel.app/?ex=onyx-call-own-parked) |
| `run_restricted` | MsgRun is restricted to an allowlist on this chain | use a realm call; `run_submitters` shown | [run it](https://hangover-pied.vercel.app/?ex=onyx-run-restricted) |
| `unspendable_send` | coins were sent where nothing can spend them | drop `-send`, fund later | [run it](https://hangover-pied.vercel.app/?ex=onyx-addpkg-send) |
| `not_pkg_approver` | only a package approver may enable packages | wait for the approver | [run it](https://hangover-pied.vercel.app/?ex=onyx-enable-not-approver) |
| `stale_approval` | the parked package changed after it was approved | stop re-submitting | [run it](https://hangover-pied.vercel.app/?ex=onyx-stale-approval) |
| `bad_call` | the call does not match the function | the right `-args` count, split packed args, or `vm/qeval` for read-only functions | [run it](https://hangover-pied.vercel.app/?ex=onyx-packed-args) |
| `unknown` | no rule matched | none guessed: the chain's message is shown verbatim, and the casebook is consulted | none (no rule matched) |
<!-- classes:end -->

`hangover classes` prints the list. Anything else is reported as `unknown`, with the chain's message verbatim, never guessed.

## Proof corpus

45 real failures, 31 with proof the fix works, each tested in CI against the expected class and fix. Onyx transactions are snapshotted verbatim from the indexer in [`corpus/onyx/`](corpus/onyx/) (and re-checked live weekly); gnokey runs are captured verbatim, with the command and binary in each file's header, in [`corpus/captures/`](corpus/captures/). "Proof the fix works" is a later successful Onyx tx by the same account doing what Hangover suggests (checked by hand: same caller, same target), or a captured run of the fixed command. Cases marked "none" or "n/a" (approver-only actions, MsgRun closed by design) are not counted as proven. Full data: [`corpus/cases.yaml`](corpus/cases.yaml).

<!-- corpus:start -->
| # | Input | Class | What happened | Proof the fix works |
|---|---|---|---|---|
| 2 | Onyx tx `/QrNb4P273…` | `out_of_gas` | addpkg of bolisong with -gas-wanted 1,000,000 ran out at 2,001,101 in AddInertPackagePreprocess | pBIPyPHY3cFtaHIUXC9n0YXb7vfF1ordML5RAMApnOs= (height 272474, same creator and path, gas-wanted 10M, used 7,390,875: the on-chain 2,001,101 was a lower bound) |
| 40 | [capture](corpus/captures/onyx-addpkg-fee.txt) | `insufficient_fee` | -gas-fee 1ugnot for -gas-wanted 10,000,000 on Onyx; the minimum is 10000ugnot at 1ugnot/1000gas | corpus/captures/fixed-onyx-deploy-hangoverdemo.txt (same package, fee sized by hangover fix, OK at height 1748567) |
| 15 | Onyx tx `wyZVXcUrxw…` | `storage_deposit_cap` | rubricbench.FillDummies needed 22,106,300ugnot of storage deposit (221,063 bytes) but -max-deposit was 20,000,000ugnot | Lr1qWrX1/2BZEBt2Nn5g9x9YL8OE4Cz/8FK72NribGo= (height 1624220, same call with -max-deposit 25000000ugnot succeeded) |
| 21 | [capture](corpus/captures/onyx-addpkg-unfunded.txt) | `insufficient_funds` | first deploy from a fresh key on Onyx: the account does not exist yet (never funded) | corpus/captures/fixed-onyx-deploy-whyfail.txt (same key after funding at faucet.gno.land: OK at height 1748562) |
| 38 | Onyx tx `uc4gvip1OW…` | `package_not_live` | hangoverdemo.Claim right after Hangover's own addpkg: the chain says only "internal error"; the package is parked until an approver enables it | corpus/captures/fixed-onyx-call-claim.txt (the same Claim after the approver enabled the package at height 1748576: OK, tx 3+iCbmSxyCTviDJzFFNmAU2Ajv5fcmBGoq4fS7fSrnQ=) |
| 14 | Onyx tx `wdEL0V0lWo…` | `namespace_unauthorized` | addpkg to gno.land/p/kodam27/questlib: the key is not authorized to deploy to namespace kodam27 | tAD7XIk35KyQxzdPb1Y8eYqYW8JxMfK7R0nPGi1jTf8= (height 1480285: the same creator deployed exactly that path) |
| 44 | Onyx tx `eT1cqzqcbV…` | `realm_panic` | hangoverdemo.Tip(500) on Onyx: a whyfail panic decoded exactly (code bad_amount, hangoverdemo.gno:25); casebook entry #1 on Onyx explains it | corpus/captures/fixed-onyx-whyfail.txt (Tip 5: OK at height 1748594, tx hkCo8S8IpX3DvZrZqNE8tV46W3YNRXOW8AtnpJBajII=) |
| 41 | [capture](corpus/captures/onyx-chainid.txt) | `signature` | a send signed for -chainid test5 and sent to Onyx: signature verification failed | corpus/captures/fixed-onyx-send.txt (same send with -chainid onyx-1, OK at height 1748576) |

<details>
<summary>All 45 failures</summary>

| # | Input | Class | What happened | Proof the fix works |
|---|---|---|---|---|
| 1 | Onyx tx `RzxiyHt5Vf…` | `out_of_gas` | connect4_v2.ClaimTimeout ran out of gas: 3,027,965 used of -gas-wanted 3,000,000 (a lower bound, not the real need) | none on chain from this account for the same call |
| 2 | Onyx tx `/QrNb4P273…` | `out_of_gas` | addpkg of bolisong with -gas-wanted 1,000,000 ran out at 2,001,101 in AddInertPackagePreprocess | pBIPyPHY3cFtaHIUXC9n0YXb7vfF1ordML5RAMApnOs= (height 272474, same creator and path, gas-wanted 10M, used 7,390,875: the on-chain 2,001,101 was a lower bound) |
| 3 | Onyx tx `69cbdM/b/t…` | `insufficient_funds` | game13.ClaimAndMint: the account could not lock the storage deposit (lockStorageDeposit: insufficient coins) | none on chain for the same call |
| 4 | Onyx tx `Ag4Gffhzlm…` | `insufficient_funds` | nslogic/v2.RegisterName: insufficient account funds; 2802592ugnot < 7246377ugnot | none checked |
| 5 | Onyx tx `vJ+K9qdtYD…` | `insufficient_funds` | bank send: insufficient account funds; 998000ugnot < 3000000ugnot | none checked |
| 6 | Onyx tx `nITMISb5mO…` | `package_not_live` | call to veripulse.CreateTask crashed with "unexpected node … veripulse:0:0": the package is parked (inert) and was never enabled; its source imports the removed "std" package | none: the package is still inert today (hangover pkg gno.land/r/g1j32d7wan33mn2jc0xzvdthxhejhj024gdzjxmy/veripulse) |
| 7 | Onyx tx `dghHlrL/ib…` | `package_not_live` | one tx added hello1 and called hello1.Prove: under the inert policy the addpkg only parks the code, so the call found nothing and the whole tx reverted | the same account's later calls succeeded, e.g. 7dgU12iAxw2IutZIbAaDuYM7hTUP0SGp35TBrlwvh+M= (height 1551460) |
| 8 | Onyx tx `c9I9hHG2FO…` | `invalid_package_path` | addpkg built by hand with files [veripulse.gno, gnomod.toml]: mempackage has unsorted files | VLlzvr279p7XjCXVFLy2nHdUi9Ix00sRhTpBqflSpgk= (height 1353635, same creator and path, files [gnomod.toml, veripulse.gno]) |
| 9 | Onyx tx `OhcgP8pXFU…` | `package_exists` | package already exists: gno.land/r/g1u97n…/gnodice | local equivalent: corpus/captures/fixed-addpkg-exists.txt |
| 10 | Onyx tx `VG8kuwddvg…` | `unspendable_send` | addpkg of tavernpoll with -send 1000000ugnot: an inert submission cannot carry a payment | ggsaNzRGCTVkearz4zyHy6jSBk1Yft5egdshMq9SmiI= (height 1353299, same creator and path, send empty) |
| 11 | Onyx tx `ADBqqtlWdF…` | `not_pkg_approver` | the creator sent MsgEnablePackage for their own package: address g1j32d… is not a pkg approver | n/a: only approvers can enable |
| 12 | Onyx tx `fdjGpLFKUf…` | `stale_approval` | the approver's enable of tengen/v3/cup was refused: the author re-submitted the addpkg (height 1651596) after the reviewed one (1651514) | n/a: approver action |
| 13 | Onyx tx `ig78XBo6JO…` | `realm_panic` | nslogic/v2.RegisterNameRef panicked: "nslogic: this domain is not accepting new names" (domain frogtrader), source line shown from vm/qfile | vBYLRQ3dz+eXQltnTFMp8yJInnZ6XRsjLNgoVfdjH24= (height 1600301, same caller and func, domain frenzone) |
| 14 | Onyx tx `wdEL0V0lWo…` | `namespace_unauthorized` | addpkg to gno.land/p/kodam27/questlib: the key is not authorized to deploy to namespace kodam27 | tAD7XIk35KyQxzdPb1Y8eYqYW8JxMfK7R0nPGi1jTf8= (height 1480285: the same creator deployed exactly that path) |
| 15 | Onyx tx `wyZVXcUrxw…` | `storage_deposit_cap` | rubricbench.FillDummies needed 22,106,300ugnot of storage deposit (221,063 bytes) but -max-deposit was 20,000,000ugnot | Lr1qWrX1/2BZEBt2Nn5g9x9YL8OE4Cz/8FK72NribGo= (height 1624220, same call with -max-deposit 25000000ugnot succeeded) |
| 16 | Onyx tx `uTpD8oPVNw…` | `bad_call` | survivor2.CreateSeason called with one -args '"Season 2" 7': two values packed into one argument (want 2, got 1) | none checked |
| 17 | Onyx tx `5cVF7eyl8i…` | `bad_call` | MsgCall to rooms/v3.Debrief, a read-only function without `cur realm`: non-crossing functions cannot be called with MsgCall | n/a |
| 18 | Onyx tx `9GmCa/b3FQ…` | `bad_call` | MsgCall to brinewar/v7.FindCove: name FindCove not declared (no such function in that version) | n/a |
| 19 | Onyx tx `ot0/gOUOB+…` | `bad_call` | proofly3.Deposit with an empty last -args: error parsing int64 "" | n/a |
| 20 | Onyx tx `aD4qG0+HvO…` | `invalid_package_path` | addpkg of warmpocket without a gnomod.toml in the package | n/a |
| 21 | [capture](corpus/captures/onyx-addpkg-unfunded.txt) | `insufficient_funds` | first deploy from a fresh key on Onyx: the account does not exist yet (never funded) | corpus/captures/fixed-onyx-deploy-whyfail.txt (same key after funding at faucet.gno.land: OK at height 1748562) |
| 22 | [capture](corpus/captures/onyx-old-gnokey-v150-send.txt) | `tx_decode` | gnokey v1.5.0 against Onyx: tx decode error, non-canonical encoding of std.Tx | every other capture here uses that build |
| 23 | [capture](corpus/captures/local-addpkg-oog-simulated.txt) | `out_of_gas` | -gas-wanted 1,000,000 for a 3,623,589-gas deploy, caught by gnokey's simulation (nothing charged) | corpus/captures/fixed-addpkg-oog.txt (hangover fix --send: OK, height 306) |
| 24 | [capture](corpus/captures/local-addpkg-oog-onchain.txt) | `out_of_gas` | the same deploy with -simulate skip: failed on chain at 1,549,179 gas (a lower bound; the real need is 3,623,589) | corpus/captures/fixed-addpkg-oog.txt |
| 25 | [capture](corpus/captures/local-addpkg-fee.txt) | `insufficient_fee` | -gas-fee 1ugnot for -gas-wanted 10,000,000; the minimum is 10000ugnot at 1ugnot/1000gas | corpus/captures/fixed-addpkg-fee.txt (OK) |
| 26 | [capture](corpus/captures/local-addpkg-deposit.txt) | `storage_deposit_cap` | -max-deposit 1000ugnot; the deploy stores 5063 bytes = 506300ugnot | corpus/captures/fixed-addpkg-oog.txt (deposit 608000ugnot, OK) |
| 27 | [capture](corpus/captures/local-addpkg-chainid.txt) | `signature` | -chainid onyx-1 sent to a node whose chain is hangover-local: signature verification failed | corpus/captures/local-addpkg-ok.txt (same key, right chain id, OK) |
| 28 | [capture](corpus/captures/local-addpkg-typecheck.txt) | `compile_error` | old API: not enough arguments in call to banker.NewBanker | testdata/migrations-fixed/bankerarity lints clean (gno lint) |
| 29 | [capture](corpus/captures/local-addpkg-name-mismatch.txt) | `invalid_package_path` | package name "counter" does not match the last path element "counter1" | corpus/captures/fixed-addpkg-name-mismatch.txt (OK) |
| 30 | [capture](corpus/captures/local-addpkg-invalid-path.txt) | `invalid_package_path` | package hello deployed at …/feefixed (a slip while writing this corpus) | corpus/captures/fixed-addpkg-fee.txt (run3/hello, OK) |
| 31 | [capture](corpus/captures/local-addpkg-exists.txt) | `package_exists` | second deploy to the same path: package already exists | corpus/captures/fixed-addpkg-exists.txt (OK) |
| 32 | [capture](corpus/captures/local-call-absent-pkg.txt) | `package_not_live` | call to a path with no code: the VM reports a raw "unexpected node … :0:0" | n/a |
| 33 | [capture](corpus/captures/local-call-panic.txt) | `realm_panic` | counter.Inc(0): "counter: Inc: step must be positive, got 0" at counter.gno:17 (simulation) | corpus/captures/fixed-call-panic.txt (OK) |
| 34 | [capture](corpus/captures/local-call-panic-onchain.txt) | `realm_panic` | counter.Inc(-5) on chain (-simulate skip): the same panic with a tx hash | corpus/captures/fixed-call-panic.txt |
| 35 | [capture](corpus/captures/local-whyfail-sim.txt) | `realm_panic` | hangoverdemo.Tip(0): whyfail panic decoded exactly (realm, Tip, bad_amount) | corpus/captures/fixed-whyfail.txt (OK) |
| 36 | [capture](corpus/captures/local-whyfail-onchain.txt) | `realm_panic` | hangoverdemo.Tip(500) on chain: the same whyfail code with a tx hash; casebook entry #2 matches it | corpus/captures/fixed-whyfail.txt |
| 37 | [capture](corpus/captures/local-send-funds.txt) | `insufficient_funds` | -gas-fee 99999999999999ugnot: more than the balance; the minimum for 1M gas is 1000ugnot | corpus/captures/fixed-send-funds.txt (OK) |
| 38 | Onyx tx `uc4gvip1OW…` | `package_not_live` | hangoverdemo.Claim right after Hangover's own addpkg: the chain says only "internal error"; the package is parked until an approver enables it | corpus/captures/fixed-onyx-call-claim.txt (the same Claim after the approver enabled the package at height 1748576: OK, tx 3+iCbmSxyCTviDJzFFNmAU2Ajv5fcmBGoq4fS7fSrnQ=) |
| 39 | [capture](corpus/captures/onyx-call-parked-sim.txt) | `package_not_live` | the same call caught by gnokey's simulation, before anything is broadcast | corpus/captures/fixed-onyx-call-claim.txt (OK at height 1748592) |
| 40 | [capture](corpus/captures/onyx-addpkg-fee.txt) | `insufficient_fee` | -gas-fee 1ugnot for -gas-wanted 10,000,000 on Onyx; the minimum is 10000ugnot at 1ugnot/1000gas | corpus/captures/fixed-onyx-deploy-hangoverdemo.txt (same package, fee sized by hangover fix, OK at height 1748567) |
| 41 | [capture](corpus/captures/onyx-chainid.txt) | `signature` | a send signed for -chainid test5 and sent to Onyx: signature verification failed | corpus/captures/fixed-onyx-send.txt (same send with -chainid onyx-1, OK at height 1748576) |
| 42 | [capture](corpus/captures/onyx-send-ante-oog.txt) | `out_of_gas` | a 1ugnot send with -gas-wanted 100,000 ran out in the ante handler (313,500 used): signature checks and account writes cost gas before the send itself | corpus/captures/fixed-onyx-send.txt (OK at height 1748576) |
| 43 | [capture](corpus/captures/onyx-run-restricted.txt) | `run_restricted` | maketx run on Onyx: only the addresses in the vm run_submitters param may send MsgRun | none: MsgRun stays closed to this key by design |
| 44 | Onyx tx `eT1cqzqcbV…` | `realm_panic` | hangoverdemo.Tip(500) on Onyx: a whyfail panic decoded exactly (code bad_amount, hangoverdemo.gno:25); casebook entry #1 on Onyx explains it | corpus/captures/fixed-onyx-whyfail.txt (Tip 5: OK at height 1748594, tx hkCo8S8IpX3DvZrZqNE8tV46W3YNRXOW8AtnpJBajII=) |
| 45 | [capture](corpus/captures/onyx-whyfail-sim.txt) | `realm_panic` | hangoverdemo.Tip(0) caught by gnokey's simulation on Onyx: the same structured code, nothing broadcast | corpus/captures/fixed-onyx-whyfail.txt (OK at height 1748594) |

</details>
<!-- corpus:end -->

Captures marked `onyx-` (and `fixed-onyx-`) were made on Onyx with Hangover's faucet-funded test key. Captures marked `local-` were made earlier, before that key was funded, on a local `gnoland` built from the same release (v1.8.1-rc.1); the error strings come from the same code paths ([docs/VERIFIED.md §8](docs/VERIFIED.md#8-local-node-used-for-reproductions)), and each class they cover now also has an Onyx case.

## On-chain components

| Package | What it does | Tests |
|---|---|---|
| [`onchain/p/whyfail`](onchain/p/whyfail) | `whyfail.Abort("Withdraw", "not_owner", detail)` panics with `<realm>: Withdraw: not_owner: <detail>`. Hangover decodes it exactly, and only trusts it when that realm and function are on the stack (a realm cannot spoof another's errors). | 7 `gno test` |
| [`onchain/r/casebook`](onchain/r/casebook) | Community explanations keyed by failure signature: `Add`, `Vote` (no self-votes, one per address), `Edit` (author only), `Lookup` (most votes wins), `Render`. Hangover consults it for panics and unknowns, labelled community-written. | 7 `gno test`, including edit-by-non-author rejection |
| [`onchain/r/hangoverdemo`](onchain/r/hangoverdemo) | A tip jar that fails with `whyfail`, for the end-to-end demo. | 1 `gno test` |

**Live on Onyx.** All three were deployed with `hangover fix --send` (each deploy command started at `-gas-wanted 1000000`, which would have run out; the captures show the measured gas and the sized command) and enabled by Onyx package approvers a few minutes later:

| Package | gnoweb | addpkg tx (height) | enabled at height |
|---|---|---|---|
| `p/g1ktg9s3…/whyfail` | [https://onyx.testnets.gno.land/p/…/whyfail](https://onyx.testnets.gno.land/p/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/whyfail) | `1I6iyo+DFT…` (1,748,562), [capture](corpus/captures/fixed-onyx-deploy-whyfail.txt) | 1,748,570 to 1,748,576 (`enable_package` txs `r6WcgPGBz4…`, `5izkR7fmel…`, `QOUWtVXb64…`) |
| `r/g1ktg9s3…/casebook` | [https://onyx.testnets.gno.land/r/…/casebook](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook) | `gQp9tO1nUX…` (1,748,566), [capture](corpus/captures/fixed-onyx-deploy-casebook.txt) | same |
| `r/g1ktg9s3…/hangoverdemo` | [https://onyx.testnets.gno.land/r/…/hangoverdemo](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo) | `WPTeRLg6Qi…` (1,748,567), [capture](corpus/captures/fixed-onyx-deploy-hangoverdemo.txt) | same |

`hangover pkg gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook` shows the live status with its query. The end-to-end flow then ran on Onyx: a call made before approval failed with a raw `internal error` (corpus case `onyx-call-own-parked`), `Tip(500)` failed with a structured whyfail panic (tx `eT1cqzqcbV…`), casebook entry #1 was added for its signature (tx `K60Z3M388o…`), and `hangover tx eT1cqzqcbVYnNATNicEDiKvwaC/zzmx96PEneQuar9M=` now shows the decoded code, the source line and the casebook entry. The same flow also runs on a local node ([`scripts/local-e2e.sh`](scripts/local-e2e.sh)).

## How this differs

Other Gnome Tavern tools look at Gno transactions too. They answer different questions, and work well alongside Hangover.

| Tool | Question it answers | When |
|---|---|---|
| **Hangover** | Why did this fail, and what exact command works? | after a failure, or before broadcasting (`fix`) |
| [Taster](https://github.com/bilal-feroz/Taster) | What will this transaction take from me, and does it match what the realm declared? | before signing |
| [RealmBudget](https://github.com/Tollcraft/RealmBudget) | Did a code change raise per-call gas or storage cost past a budget? | in CI, before shipping a realm |
| [costcard](https://github.com/cyberhooman/costcard) | What does each function of my realm cost to call (gas, storage bytes, GNOT deposit), and did this pull request make it dearer? Runs your calls on a fresh in-memory node and comments the change on every PR; cards are published to an Onyx realm | in CI, on every pull request |
| [GasScope](https://github.com/HaeunJang271/GasScope) | Where are the gas hotspots in my realm's code? A static analyzer with a FlameGraph web app, a PR workflow that compares the score with the base commit, and an on-chain leaderboard | while writing a realm |
| [Assayer](https://github.com/longbds0108/Assayer) | How does each call's gas grow as the realm's state grows, and at what size does it stop fitting in a block? Measures with `gno test` at growing sizes, plus 21 static bug rules, with reports on chain | before deploying a realm |
| Security analyzers | Is this realm code unsafe? | code review |

Of these, and of the other developer-tool entries we found and read (deploy-receipt, callsite-ledger, timefork, realmcheck, journeyman), Hangover is the only one that covers the loop from setup to deploy to debugging, with failure diagnosis built in: `doctor` before you deploy, sized `deploy` and `call`, `watch` while a package is parked, and a diagnosis whenever a step fails. We did not read every one of the roughly 170 Gnome Tavern repositories, so this is a claim about the tools named here.

costcard is the closest: it measures gas and deposits from real transactions. It works forward from code you are about to merge and reports a cost. Hangover works backward from a failure that already happened (a tx hash or gnokey's output, including transactions that never reached a block), names the cause, and outputs a fixed gnokey command whose `-gas-wanted`, `-gas-fee` and `-max-deposit` come from a simulation and live chain prices. The others measure what code costs; Hangover tells you why a transaction failed and what to send instead.

## Usage

### Install the CLI

Download a release binary (Linux or macOS, amd64 or arm64; no Go needed):

```bash
curl -fsSL https://github.com/ahmardchain/Hangover-Dev-Kit/releases/latest/download/hangover_$(uname -s)_$(uname -m).tar.gz | tar -xz hangover && sudo mv hangover /usr/local/bin/
```

Windows zips and checksums are on the [latest release](https://github.com/ahmardchain/Hangover-Dev-Kit/releases/latest). Every `v*` tag builds these with [a workflow](.github/workflows/release.yml).

Or with Go 1.24+:

```bash
go install github.com/ahmardchain/hangover/cmd/hangover@latest
```

`fix` also needs `gnokey` on your PATH, at the release the network runs (Onyx: v1.8.1-rc.1):

```bash
go install github.com/gnolang/gno/gno.land/cmd/gnokey@v1.8.1-rc.1
```

Or build from source:

```bash
git clone https://github.com/ahmardchain/Hangover-Dev-Kit && cd Hangover-Dev-Kit
go build -o hangover ./cmd/hangover
./hangover tx nITMISb5mOfsWQVtWmNAEUkhiq7mPBjdZcs/liJm0Cs=
```

That is a real failed call on Onyx ([the same tx in the playground](https://hangover-pied.vercel.app/?tx=nITMISb5mOfsWQVtWmNAEUkhiq7mPBjdZcs%2FliJm0Cs%3D)). To run the playground locally (static files, no backend):

```bash
scripts/build-web.sh && python3 -m http.server -d web 8000
```

Then open http://localhost:8000. Every example in its list is a real failure and runs in one click; `?ex=<case-id>` or `?tx=<hash>` links run on load.

### Commands

```text
hangover doctor [-pkgpath PATH] [KEY]    check gnokey release, chain id, key, funds, namespace, path, gas and storage price
hangover deploy -pkgdir DIR -pkgpath PATH KEY
                                         sized addpkg → confirm → send → wait for enable → live
hangover call PKGPATH.Func [ARGS…] KEY   sized call → confirm → send; on failure, the diagnosis
hangover watch PKGPATH                   poll until live (exit 0) or absent (exit 1)
hangover tx <hash>                       explain a failed Onyx transaction (base64 or hex hash)
gnokey maketx … 2>&1 | hangover explain [--cmd '<the gnokey command>']
hangover fix [--send] -- gnokey maketx … simulate, then print the right-sized command (--send runs it)
hangover pkg <pkgpath>                   live, parked (inert) or absent, and why
hangover classes                         list failure classes
hangover mcp                             MCP server on stdio
```

Dev-loop flags: `-home DIR`, `-chainid ID`, `-remote URL`, `-gnokey BIN`, `--yes` (no confirmation prompt), `--password-stdin` (read the key password from the first line of stdin, for scripts), `--wait 10m` / `--no-wait` (deploy), `--interval 15s`, `--timeout` (watch).

Common flags: `--json` (exit code 1 when a failure was diagnosed, 2 on error), `--proof` (show the curl behind each fact), `--offline`, `--headroom 0.20`, `--rpc URL`, `--casebook PATH`. Environment overrides are in [`.env.example`](.env.example); Hangover reads no secrets `fix` never broadcasts without `--send`, and `deploy` and `call` never broadcast without a yes.

**GitHub Action**: explain a failed deploy step in the job summary.

```yaml
- run: gnokey maketx addpkg … 2>&1 | tee gnokey.log
  continue-on-error: true
- uses: ahmardchain/Hangover-Dev-Kit@main
  with:
    output-file: gnokey.log
```

Inputs: `tx`, `output-file`, `command`, `fail-on-diagnosis` (default true). Output: `class`. CI runs it on a real capture.

## Use it from your AI agent (MCP)

Coding agents guess gnokey flags too. Give them Hangover over MCP, so they read the cause before they retry.

<!-- agents:start -->
Download the binary or `go install` it ([Install the CLI](#install-the-cli)), then connect it:

```bash
claude mcp add hangover -- hangover mcp
```

Other clients read an `mcpServers` file:

```json
{ "mcpServers": { "hangover": { "command": "hangover", "args": ["mcp"] } } }
```

- **Claude Code:** `claude mcp add` writes it for you (local scope by default; `--scope project` writes `.mcp.json` in the project root, `--scope user` writes `~/.claude.json`). ([docs](https://code.claude.com/docs/en/mcp))
- **Cursor:** `~/.cursor/mcp.json` for every project, or `.cursor/mcp.json` in one project. ([docs](https://cursor.com/docs/context/mcp))
- **Claude Desktop:** macOS `~/Library/Application Support/Claude/claude_desktop_config.json`, Windows `%APPDATA%\Claude\claude_desktop_config.json` (Settings → Developer → Edit Config opens it). Use the absolute path to `hangover` here, e.g. the output of `echo $(go env GOPATH)/bin/hangover`: apps started from the dock may not have Go's bin folder on their PATH. ([docs](https://modelcontextprotocol.io/docs/develop/connect-local-servers))

**No install:** a hosted endpoint at `https://hangover-pied.vercel.app/mcp` (Streamable HTTP). Claude Code: `claude mcp add --transport http hangover-hosted https://hangover-pied.vercel.app/mcp`. explain_tx and explain_output only (no fix_command, doctor, deploy or call: they need your gnokey and keys). Stateless Streamable HTTP, one JSON-RPC message per POST. At most 20 requests per minute per IP and 300 per minute overall, per server instance; requests up to 256 KiB and 25 seconds. No accounts, no keys, nothing stored. For unlimited use and the local tools, install it and run `hangover mcp` locally.

| Tool | Takes | Returns |
|---|---|---|
| `explain_tx`: Why did this Onyx transaction fail? | `hash` (base64 as gnokey prints it, or hex) | class, cause labelled verified or inferred, fix, corrected command when one applies, facts with the query behind each |
| `explain_output`: Why did this gnokey run fail? | `output` (everything gnokey printed), optional `command` | the same diagnosis; with `command`, the corrected command sized from chain numbers |
| `fix_command`: Size a gnokey maketx command before broadcasting. | `command` (a full `gnokey maketx ...` line) | the command with `-gas-wanted`, `-gas-fee` and `-max-deposit` from a simulation plus 20% headroom, or the diagnosis if the simulation fails. Needs gnokey installed locally; runs `-simulate only` and never broadcasts |
| `doctor`: Is my setup ready to deploy? | optional `key`, `pkgpath`, `home`, `chainid`, `remote` | ✔/✗ per check (gnokey release, chain id, key, funds, namespace, path free, gas and storage price) with the query behind each. Read-only |
| `deploy`: Deploy a package with sized flags. | `pkgdir`, `pkgpath`, `key`, `confirm` | the sized addpkg; with `confirm: "yes"` (only after the user approves) it sends, waits for the enable and checks the package is live; the diagnosis on failure |
| `call`: Call a realm function with sized flags. | `target` (PKGPATH.Func), `args`, `key`, `confirm` | the diagnosis if the simulation fails (nothing sent); otherwise the sized call, sent only with `confirm: "yes"` after the user approves |

`fix_command` needs gnokey installed locally and never broadcasts. The server also supports MCP `prompts`: `prompts/get debug_gnokey_failure` returns the prompt below, with the failed command and output appended when the client passes them.

**Prompt for your agent** (for `CLAUDE.md`, `AGENTS.md` or `.cursorrules`):

```text
When a gnokey command or a Gno.land transaction fails:
1. Do not guess or bump -gas-wanted, -gas-fee or -max-deposit by hand.
2. Call hangover explain_output with the full gnokey output (and the command), or explain_tx with the tx hash.
3. Read the cause. If it is labelled "verified", trust it. If it is "inferred", say so to the user.
4. For out of gas, insufficient fee or deposit-cap failures, call fix_command and use the command it returns.
5. For namespace, compile, panic or signature failures, apply the fix it describes. Do not retry the same command unchanged.
6. Before a first deploy, call doctor. To deploy or call, use the deploy and call tools: show the user the sized command and pass confirm "yes" only after they approve it.
7. Never broadcast without the user's approval.
```

Tested with a real coding agent on corpus case `onyx-deposit-cap` and on a failing deploy whose returned command then worked first time: [docs/agent-demo.md](docs/agent-demo.md) (unedited; in one run the agent skipped step 2, and the transcript says so). Agents that read URLs can use [https://hangover-pied.vercel.app/llms.txt](https://hangover-pied.vercel.app/llms.txt).

<!-- agents:end -->

## Troubleshooting

**`fix` says gnokey is not installed or not on PATH.** `fix` runs gnokey to simulate your command, so it needs a gnokey binary. Install the release the network runs (`go install github.com/gnolang/gno/gno.land/cmd/gnokey@v1.8.1-rc.1` for Onyx), or write gnokey's full path as the first word of the command you pass.

**`signature verification failed; verify correct account, sequence, and chain-id`.** Most often the `-chainid` is wrong (Onyx is `onyx-1`). Hangover reads the node's real chain id from `/status` and says so, marked ✔ verified ([real case](https://hangover-pied.vercel.app/?ex=onyx-chainid)). If the chain id is right, check that the key and account sequence are the ones you meant.

**`hangover tx <hash>` can't find the transaction.** Onyx's RPC has `tx_index` off, so lookup by hash goes through the Onyx indexer. If the indexer is down you get `indexer: …`; with `-remote` pointing at a network Hangover has no indexer for, you get `no tx indexer known for …`. Pipe the output gnokey printed into `hangover explain` instead (or paste it into the playground): that needs no indexer.

**The playground is slow the first time.** It downloads the engine as WebAssembly, about 3 MB gzipped (11.6 MB unpacked). The browser caches it, so later visits are quick.

**The hosted `/mcp` endpoint has no `fix_command`, `doctor`, `deploy` or `call`.** The server at hangover-pied.vercel.app/mcp offers `explain_tx` and `explain_output` only, because those tools run your gnokey with your key. Run `hangover mcp` locally for them.

**`go install …@latest` gave an old version.** The Go module proxy caches `@latest` for a while after a new tag. Ask for the tag directly, for example `go install github.com/ahmardchain/hangover/cmd/hangover@v0.2.0`, or download the binary from the [latest release](https://github.com/ahmardchain/Hangover-Dev-Kit/releases/latest). `hangover version` shows what you have.

## Known limits

- **Onyx first.** Network constants (indexer, gnoweb, release) are for onyx-1. With `-remote` pointing elsewhere, chain checks go to that node, but tx lookup by hash needs an indexer.
- **One test key.** Every `onyx-` capture comes from one faucet-funded key, so the corpus shows what that key could trigger; failures that need an approver's or a run submitter's key (`not_pkg_approver`, `stale_approval`) come from other people's real Onyx transactions.
- **The browser can't run `fix`.** Simulation needs your gnokey and key; the playground explains, the CLI sizes.
- **On-chain out-of-gas numbers are lower bounds.** Hangover never sizes from them; it tells you to run `hangover fix`.
- **Realm panics are explained, not understood.** Hangover shows the exact source line and stack; what the realm's check means is up to the realm (or `whyfail`, or the casebook).
- **Why a parked package stays inert** is partly inferred: the approver's code is not public, so Hangover reports what `vm/qpkgmeta_json` says plus static checks (removed imports, optional `gno lint`).
- **The casebook is community text**, shown as such and never labelled verified.
- The playground's WebAssembly engine is about 3 MB gzipped.

## What's next

Each item answers a limit above or a request we saw from builders. Nothing here is built yet unless it says so.

- **Mainnet and new gno releases.** Network settings are onyx-1 only today. Add a profile per network, plus a CI job that reruns every corpus case against each new gno release tag and flags any error string that changed. The corpus tests and the source lines in `docs/VERIFIED.md` already exist, so the job reruns tests we already have.
- **Right-sized deploys in CI.** The GitHub Action only explains failures today. Add a mode that runs `hangover fix` (simulate, then size gas, fee and deposit) before `addpkg`, so a deploy step gets its flags right the first time instead of failing and retrying.
- **Grow the casebook with builders.** The casebook is live on Onyx and the CLI reads it on every panic or unknown error, so a new entry reaches users without a Hangover release. It has one entry today (ours). Next: seed it with the realm panics from the 945 failed Onyx txs, and print the `Add` command (already done for unmatched panics) in the playground too.
- **Explanations where failed txs are shown.** The engine already runs in the browser (WebAssembly) and outputs `--json`. Offer it to the gnoweb and Adena maintainers so a failed tx can show its cause next to it. This needs their agreement.
- **`whyfail` as a convention.** Propose structured realm panics (`whyfail|code|detail`) to gno.land so tools can decode realm errors exactly, not by matching text.
- **Honest usage numbers.** Publish corpus size and casebook entries, counted by CI from the repo and the chain. `go install` has no download counter, so we will not quote install numbers we cannot measure.

## Tests and verification

- `go test ./...`: parsers, sizing math, whyfail spoof rejection, signatures, MCP protocol, CLI exit codes, and the corpus (45 failures + 2 success controls, offline).
- `HANGOVER_ONLINE=1 go test ./internal/corpus -run Online`: re-diagnoses every Onyx case live.
- `scripts/gno-test.sh`: `gno lint` and `gno test` for the on-chain packages against gno v1.8.1-rc.1.
- CI runs all of the above ([workflow](.github/workflows/ci.yml)); the live check runs weekly.
- [`docs/VERIFIED.md`](docs/VERIFIED.md): every error string, query path and parameter Hangover depends on, with its source line or the curl that shows it.
- [`VERIFY.md`](VERIFY.md): how a judge can check every claim in this README in a few minutes.

## Team

Built by [ahmardchain](https://github.com/ahmardchain), solo, for the Gnome Tavern hackathon.

## Community

- Hackathon: [Gnome Tavern on DoraHacks](https://dorahacks.io/hackathon/gnome-tavern/detail).
- Issues and pull requests are welcome: a failure Hangover gets wrong or calls `unknown` is the most useful report. Include the tx hash or the exact gnokey output.
- **Add a casebook entry.** If you know what a realm panic means, put it on chain so every Hangover user sees it next time. When `hangover` meets an unmatched panic it prints this command with the signature filled in:

  ```bash
  gnokey maketx call -pkgpath gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook -func Add \
    -args '<signature>' -args '<what it means>' -args '<how to fix it>' \
    -gas-fee 10000ugnot -gas-wanted 10000000 -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 <your-key>
  ```

  Entries are community text: Hangover shows them as such and never marks them verified.

## License

[MIT](LICENSE), copyright 2026 ahmardchain.
