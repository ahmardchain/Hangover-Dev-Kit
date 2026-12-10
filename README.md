# Hangover — Gno.land Dev Kit

[![ci](https://github.com/ahmardchain/Hangover-Dev-Kit/actions/workflows/ci.yml/badge.svg)](https://github.com/ahmardchain/Hangover-Dev-Kit/actions/workflows/ci.yml)
![network](https://img.shields.io/badge/network-onyx--1%20(gno%20v1.8.1--rc.1)-2e6f8e)
![corpus](https://img.shields.io/badge/corpus-45%20real%20failures-e3120b)

**Failed Gno transaction? Know why. Get the fix.**

When a Gno.land transaction fails, Hangover tells you why and gives you the command that works.

**[Live playground](https://hangover-pied.vercel.app)** · [Verify every claim](VERIFY.md) · [Gnome Tavern](https://dorahacks.io/hackathon/gnome-tavern/detail) (closes 18 December 2026, 01:00 UTC)

## The problem

On Onyx, a failed transaction often comes back as a raw string, an out-of-gas number that is only a lower bound, or a bare panic. The flags that would have worked (`-gas-wanted`, `-gas-fee`, `-max-deposit`) are left to guesswork. [Seven hackathon READMEs](docs/REFERENCE.md#the-problem) say so in the authors' own words.

Of the **945 failed transactions** on Onyx up to height 1,745,114, **568 were realm panics**, 210 ran out of gas, 73 could not pay, and 32 called a package that was not live (the chain says `internal error`). Hangover classifies all 945. Counts: [docs/VERIFIED.md §4b](docs/VERIFIED.md#4b-coverage-of-every-failed-onyx-transaction).

## Before and after

WhyFail on corpus case [`onyx-deposit-cap`](corpus/cases.yaml). The chain text is the [tx snapshot](corpus/onyx/wyZVXcUrxwAOjNa-z93gJ_F-CR5j-EB39iuSNPtMh04.json). The diagnosis and the command are the verbatim `explain_tx` return in [docs/agent-demo.md](docs/agent-demo.md).

**Before**

```text
storage deposit processing encountered one or more errors: not enough deposit to cover the storage usage: requires 22106300ugnot for 221063 bytes
```

**After**

```text
class: storage_deposit_cap
label: verified
fix: Set -max-deposit to 26528000ugnot (22,106,300 × 120% headroom), or store less.
gnokey maketx call \
  -pkgpath gno.land/r/g1sndpl8jj05c33lpm82p63vm3hfkvyu38565l6p/rubricbench \
  -func FillDummies \
  -args 0 \
  -args 25 \
  -max-deposit 26528000ugnot \
  -gas-wanted 71623715 \
  -gas-fee 80581ugnot \
  -chainid onyx-1 \
  -remote https://rpc.onyx.testnets.gno.land:443 \
  '<your-key>'
```

![WhyFail demo: a low deposit is rejected, then the computed resend succeeds](docs/img/whyfail-demo.gif)

A real recording of `hangover whyfail --demo --fix` against a local gnodev node.

## For judges: try it in 30 seconds

**WhyFail**, no install and no wallet. Paste a failed Onyx tx hash, or the error gnokey printed, into the [playground](https://hangover-pied.vercel.app). You get the cause, then the gnokey command that works. `hangover whyfail --demo --fix` is the same flow on a local gnodev node, with a throwaway key and no faucet. The recording above is that command.

Each link below is a real Onyx failure:

| Click | What you'll see |
|---|---|
| [Deposit cap too low](https://hangover-pied.vercel.app/?ex=onyx-deposit-cap) | `storage_deposit_cap` ✔ verified: the call adds 221,063 bytes, so it must lock 22,106,300ugnot at the live 100ugnot per byte, and `-max-deposit` was 20,000,000ugnot → the corrected command with `-max-deposit 26528000ugnot`, and the math behind it |
| [Raw "internal error"](https://hangover-pied.vercel.app/?ex=onyx-call-own-parked) | our own call made before Onyx's approvers enabled the package: the chain said only "internal error" (under *what the chain said, verbatim*); Hangover says `package_not_live`: the package was enabled after the call, so call it again (marked ~ inferred, because it is live now) |
| [Structured realm panic](https://hangover-pied.vercel.app/?ex=onyx-whyfail-onchain) | `realm_panic` ✔ verified: a whyfail panic decoded exactly (code `bad_amount`, "n must be 1..100, got 500"), the on-chain source at `hangoverdemo.gno:25`, and casebook entry #1 read from Onyx |

Onyx dev-loop recording: [25s GIF](docs/img/demo.gif) · [uncut 78s](docs/img/demo.mp4) · [how it was recorded](docs/REFERENCE.md#demo-recording). The tape for the WhyFail GIF is [docs/whyfail-demo.tape](docs/whyfail-demo.tape).

## Proof

Three packages are live on Onyx (`onyx-1`). Each addpkg was sent with `hangover fix --send`. Package approvers enabled all three between heights 1,748,570 and 1,748,576. The captures and the enable txs are in [docs/REFERENCE.md](docs/REFERENCE.md#on-chain-components).

| Package | addpkg tx | height |
|---|---|---|
| [whyfail](https://onyx.testnets.gno.land/p/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/whyfail) | `1I6iyo+DFT0HVEQ31xVK6I5cIissou0lm/9GAv8PnF8=` | 1,748,562 |
| [casebook](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook) | `gQp9tO1nUXZifmcOzNaWZkzOSsg+1vjHxxIqNdL2U84=` | 1,748,566 |
| [hangoverdemo](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo) | `WPTeRLg6QiiHVl5pKwNU7eTWtW3tuBGOUyTSSaUVWyo=` | 1,748,567 |

**Corpus.** [`corpus/cases.yaml`](corpus/cases.yaml) holds 45 real failures. 31 have proof the fix works: a later success by the same account, or a captured run of the corrected command. The other 14 are marked none or n/a (an approver-only action, or MsgRun closed by design). Table: [docs/REFERENCE.md](docs/REFERENCE.md#proof-corpus).

**Tests and CI.** `go test ./...` runs the corpus offline (45 failures + 2 success controls). [`scripts/gno-test.sh`](scripts/gno-test.sh) runs `gno lint` and `gno test` on the three packages (7, 7 and 1). [CI](.github/workflows/ci.yml) runs both on every push, and the gno job runs `TestWhyFailDemoE2E` (`hangover whyfail --demo --fix` on gnodev). A live re-diagnosis of the Onyx cases runs weekly. Every error string and query is in [docs/VERIFIED.md](docs/VERIFIED.md). Checklist: [VERIFY.md](VERIFY.md).

## How Hangover meets the judging criteria

Weights are Gnome Tavern's. Each cell is something you can open.

| Criterion | What Hangover did |
|---|---|
| Technical quality (40%) | Gno packages live on Onyx ([whyfail](https://onyx.testnets.gno.land/p/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/whyfail), [casebook](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook), [hangoverdemo](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo)), with the addpkg hashes above. Tests and CI: [workflow](.github/workflows/ci.yml). The failure corpus: [`corpus/cases.yaml`](corpus/cases.yaml), 45 cases, 31 with a checked fix. |
| User appeal (20%) | **WhyFail** in the [no-wallet playground](https://hangover-pied.vercel.app): paste a failed tx, read the cause, copy the command. [`hangover whyfail --demo --fix`](docs/img/whyfail-demo.gif) resends that command on a local node. The [deposit-cap case](https://hangover-pied.vercel.app/?ex=onyx-deposit-cap) is the Onyx example. The same pain, in other builders' words: [seven README quotes](docs/REFERENCE.md#the-problem). |
| Creativity (20%) | **WhyFail** starts from a failure that already happened, rewrites the gnokey command, and with `--fix` sends it. Taster, RealmBudget, costcard, GasScope and Assayer estimate cost or gas before you ship. [How this differs](docs/REFERENCE.md#how-this-differs). |
| Docs and demo (20%) | This page, **WhyFail** on the [30-second path](#for-judges-try-it-in-30-seconds), the [local demo GIF](docs/img/whyfail-demo.gif), [known limits](#known-limits) and [what's next](#whats-next). Onyx loop: [demo.mp4](docs/img/demo.mp4) (78s) and [demo.gif](docs/img/demo.gif) (25s). The DoraHacks video is still the placeholder in [docs/SUBMISSION.md](docs/SUBMISSION.md). |

What the submission has to include:

| Requirement | Where it is |
|---|---|
| Live testnet deployment | The three Onyx links and addpkg hashes in [Proof](#proof) |
| Public repository | [ahmardchain/Hangover-Dev-Kit](https://github.com/ahmardchain/Hangover-Dev-Kit) |
| Real Gno component | [`onchain/p/whyfail`](onchain/p/whyfail), [`onchain/r/casebook`](onchain/r/casebook), [`onchain/r/hangoverdemo`](onchain/r/hangoverdemo) |
| README | This file. Longer notes: [docs/REFERENCE.md](docs/REFERENCE.md). Classes: [docs/FAILURE-CLASSES.md](docs/FAILURE-CLASSES.md). |
| Demo video | Pending. [docs/SUBMISSION.md](docs/SUBMISSION.md) still says "fill in once recorded". The repo has [docs/img/demo.mp4](docs/img/demo.mp4) and [docs/img/whyfail-demo.gif](docs/img/whyfail-demo.gif). Neither is the submission video. |
| Short description | The sentence under the tagline. The form draft is [docs/SUBMISSION.md](docs/SUBMISSION.md). |

## Built with

Gno packages on the Onyx testnet:

- [`p/whyfail`](onchain/p/whyfail) ([on Onyx](https://onyx.testnets.gno.land/p/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/whyfail)). The on-chain rules WhyFail uses when a realm panics with a stable code. Hangover decodes that code when the realm and function are on the stack. 7 `gno test`.
- [`r/casebook`](onchain/r/casebook) ([on Onyx](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook)). Community explanations, one vote per address. Hangover shows them as community text on panics and unknowns. 7 `gno test`.
- [`r/hangoverdemo`](onchain/r/hangoverdemo) ([on Onyx](https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo)). A tip jar that fails through whyfail, used for the end-to-end demo. 1 `gno test`.
- **Onyx** (`onyx-1`, gno v1.8.1-rc.1), the testnet these deploys and the corpus were checked against.

`hangover mcp` is a separate MCP server from [gnomcp](https://github.com/gnoverse/gno-mcp). gnomcp reads realms and submits transactions on gno.land. Hangover's server explains a failed transaction and returns the gnokey command that works.

## Other surfaces

The same engine. One line each; the write-up is linked.

- **CLI** (`whyfail --demo --fix`, `doctor`, `deploy`, `call`, `tx`, `explain`, `fix`, `pkg`): [install and commands](docs/REFERENCE.md#usage). The WhyFail demo is above; the other commands are in the reference.
- **MCP** (stdio, and a hosted explain-only endpoint): [connect an agent](docs/REFERENCE.md#use-it-from-your-ai-agent-mcp).
- **GitHub Action** (explain a failed deploy in the job summary): [snippet](docs/REFERENCE.md#github-action).
- **`hangover watch`**: poll until a parked package is live. [Dev loop](docs/REFERENCE.md#the-dev-loop).
- **`hangover doctor`**: gnokey release, chain id, key, funds, namespace, free path, gas price, storage price. [Dev loop](docs/REFERENCE.md#the-dev-loop).

## Built with AI

AI coding tools were used heavily to write and revise the code and these docs. The author decided the design: name the cause of a failed Gno.land transaction, label each claim verified or inferred, and return a gnokey command sized from a simulation and the live gas and storage prices; which real failures belong in the corpus; and the three on-chain packages. What was checked on the chain is listed, with the check, in [docs/VERIFIED.md](docs/VERIFIED.md).

## Known limits

Full notes: [docs/REFERENCE.md#known-limits](docs/REFERENCE.md#known-limits). Onyx first: with `-remote` elsewhere, chain checks go there, and lookup by hash needs an indexer. The `onyx-` captures are one faucet key; approver-only failures are other people's transactions. The playground explains a failure. `hangover whyfail --demo --fix` applies the computed deposit on local gnodev; other sizing is `hangover fix`. An on-chain out-of-gas number is a lower bound. A realm panic shows the source line and the stack; the meaning is the realm's, `p/whyfail`'s, or the casebook's. Why a package stays parked is partly inferred (`vm/qpkgmeta_json`, plus static checks). Casebook text is never labelled verified. The playground engine is about 3 MB gzipped (11.6 MB unpacked), the figure in [docs/REFERENCE.md](docs/REFERENCE.md#troubleshooting).

## What's next

Nothing in this list is built yet. Longer notes: [docs/REFERENCE.md#whats-next](docs/REFERENCE.md#whats-next).

- A profile per network, and a CI job that reruns the corpus against each new gno release.
- A GitHub Action mode that runs `hangover fix` before `addpkg`.
- More casebook entries, seeded from the realm panics among those 945 transactions, and the `Add` command in the playground. The casebook has one entry today.
- The same explanation beside a failed tx on gnoweb and in Adena, if those maintainers want it.
- `whyfail` proposed to gno.land as the way a realm names an error.
- Usage numbers only where CI or the chain can count them. No install totals.

## How this differs

Other Gnome Tavern tools look at a transaction too. The question each one answers:

| Tool | Question it answers |
|---|---|
| **Hangover** | Why did this fail, and what exact command works? |
| [Taster](https://github.com/bilal-feroz/Taster) | What will this transaction take, and does it match what the realm declared? |
| [RealmBudget](https://github.com/Tollcraft/RealmBudget), [costcard](https://github.com/cyberhooman/costcard), [GasScope](https://github.com/HaeunJang271/GasScope), [Assayer](https://github.com/longbds0108/Assayer) | What does this code cost, where does the gas go, and did a change make it dearer? |

The full comparison, including which repositories were read, is in [docs/REFERENCE.md#how-this-differs](docs/REFERENCE.md#how-this-differs).

## License

[MIT](LICENSE), copyright 2026 ahmardchain. Built by [ahmardchain](https://github.com/ahmardchain), solo. A wrong diagnosis is the most useful issue. To add a casebook entry: [docs/REFERENCE.md#community](docs/REFERENCE.md#community).
