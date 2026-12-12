# Failure classes

The short tour is the [README](../README.md). This is the class list `hangover classes` prints.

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
| `compile_error` | the package does not type-check | the API migration from [`kb/migrations.yaml`](../kb/migrations.yaml) | [run it](https://hangover-pied.vercel.app/?ex=local-addpkg-typecheck) |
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
