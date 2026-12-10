# DoraHacks submission (draft)

**Name:** Hangover

**Tagline:** Your gnokey said no. Hangover tells you why, and hands you the command that works.

**One-line description:** Hangover tells Gno.land builders exactly why a transaction failed and hands back a gnokey command that works, so no more guessing gas, fees or deposits.

**Description:**
Hangover explains failed Gno.land transactions. Give it an Onyx tx hash, gnokey's error output, or the
gnokey command you are about to run. It names the cause, explains it in plain English, marks each claim
✔ verified (confirmed by a live chain query you can rerun) or ~ inferred, and prints a corrected gnokey
command with -gas-wanted, -gas-fee and -max-deposit sized from a simulation, the live gas price and the
live storage price.

It covers 17 failure classes keyed to error strings checked in the gno source Onyx runs (v1.8.1-rc.1),
including the ones the chain reports badly: calls into packages parked by the inert policy (a raw
"internal error"), deploy-and-call in one tx, stale approvals, packed -args, and old APIs such as
banker.NewBanker and the removed std package. It classifies all 945 failed Onyx transactions offline.

Surfaces: CLI (`tx`, `explain`, `fix`, `pkg`, `--json`), a no-wallet web playground (the engine compiled
to WebAssembly, querying Onyx from the browser), an MCP server for coding agents, a GitHub Action, and two
on-chain packages: p/…/whyfail (structured realm errors Hangover decodes exactly) and r/…/casebook
(community explanations with votes).

Proof: 45 real failures (Onyx txs and verbatim gnokey captures), 31 of them with evidence the fix works,
all tested in CI. Every Gno fact the rules rely on is listed with its source line or curl in docs/VERIFIED.md.

**On-chain (live on Onyx):** https://onyx.testnets.gno.land/p/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/whyfail · https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook · https://onyx.testnets.gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo

**Links:** repo https://github.com/ahmardchain/hangover · playground https://hangover-pied.vercel.app · demo video (fill in once recorded)
