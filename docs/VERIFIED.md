# VERIFIED.md: every Gno fact Hangover depends on

Hangover's rules key on error strings, query paths and chain parameters. Each
one is listed here with where it was checked: a line in the gno source of the
release Onyx runs, a live call to Onyx, or a reproduction committed to this repo.

- **Source** means `gnolang/gno` at tag **v1.8.1-rc.1** (commit `296f29ac3`), linked as
  `path:line`. Line numbers are for that tag; master moves.
- **Live** means a call to Onyx (`onyx-1`) on 2026-12-10, shown as a command you can rerun.
  `| jq -r .result.response.ResponseBase.Data | base64 -d` is abbreviated `| data`.
- **Repro** means a capture in `corpus/captures/` (verbatim gnokey output, header
  says which binary, node and command) or a snapshot in `corpus/onyx/`.

If a fact here goes stale, the weekly CI job (`onyx`) that re-diagnoses the
corpus against live Onyx is expected to fail first.

## 1. The network

| Fact | Value | Checked |
|---|---|---|
| Chain id | `onyx-1` | Live: `curl -s https://rpc.onyx.testnets.gno.land/status \| jq .result.node_info.network` |
| Release | `v1.8.1-rc.1`, commit 296f29ac3 | Source: `misc/deployments/onyx.gno.land/UPGRADES.md` (row v1.8.1-rc.1, "rolling"); still the latest row on master today |
| RPC | `https://rpc.onyx.testnets.gno.land` (gnokey `-remote https://rpc.onyx.testnets.gno.land:443`) | Live |
| tx lookup by hash on RPC | **not possible**: `tx_index` is `"off"` | Live: `curl -s …/status \| jq .result.node_info.other.tx_index` → `"off"`. So Hangover looks txs up in the indexer. |
| Indexer | `https://indexer.onyx.testnets.gno.land/graphql/query` | Live: `getTransactions(where:{hash:{eq:"…"}})`, also `block_height:{eq:N}`, `success:{eq:false}`, and nested `messages:{value:{MsgCall:{caller:{eq:…},pkg_path:{eq:…},func:{eq:…}}}}` filters. Field names in `internal/chain/chain.go` `txFields`. |
| Indexer type name for MsgRun | appears as `UnexpectedMessage` | Live (seen in later-success lookups for the corpus) |
| CORS | `Access-Control-Allow-Origin: *` on both RPC and indexer | Live: `curl -s -D - -o /dev/null -H 'Origin: https://example.org' https://rpc.onyx.testnets.gno.land/status \| grep -i access-control` (same for an `OPTIONS` to the indexer). This is why the playground can be a static page. |
| gnoweb | `https://onyx.testnets.gno.land` | Live: `…/r/nym-memenames001/nslogic/v2$source&file=name.gno` → 200 |
| Faucet | `https://faucet.gno.land` (choose Onyx) | Live page; protected by reCAPTCHA, so it cannot be scripted |
| Latest height at check time | 1,748,219 | Live `/status` |

## 2. Chain parameters Hangover reads live

All via `curl -s 'https://rpc.onyx.testnets.gno.land/abci_query?path=%22params/<key>%22' | data`.

| Key | Value on 2026-12-10 | Used for |
|---|---|---|
| `vm:p:code_submission_policy` | `"inert"` | inert-policy explanations (parked addpkg, deploy-and-call, -send refusal) |
| `vm:p:storage_price` | `"100ugnot"` (per byte) | storage deposit math: 5063 bytes → 506300ugnot (matches gnokey's STORAGE FEE in `corpus/captures/local-simulate-only.txt`) |
| `vm:p:default_deposit` | `"100000000ugnot"` | the cap used when `-max-deposit` is not given |
| `vm:p:pkg_approvers` | 7 addresses | not_pkg_approver rule |
| `vm:p:run_submitters` | `["g1aeddlftlfk27ret5rf750d7w5dume3kcsm8r8m"]` | run_restricted rule: on Onyx, `maketx run` is refused for everyone else |
| `vm:p:chain_domain` | `"gno.land"` | path validation |
| `auth/gasprice` (path `auth/gasprice`, not params) | `{"gas":"1000","price":"1ugnot"}` | minimum fee; `curl -s '…/abci_query?path=%22auth/gasprice%22' \| data` |

## 3. Query paths

| Path | Data | Answer | Checked |
|---|---|---|---|
| `vm/qfile` | `<pkgpath>/<file>` (hex in `data=0x…`) | the file's source | Live: line 57 of `gno.land/r/nym-memenames001/nslogic/v2/name.gno` is `panic("nslogic: this domain is not accepting new names")`, the panic in corpus case onyx-realm-panic |
| `vm/qeval` | `<pkgpath>.<expr>` | e.g. `(true bool)` | Live: `gno.land/r/sys/names.IsAuthorizedAddressForNamespace("g1ktg…","g1ktg…")` → `(true bool)`; with `"kodam27"` → `(false bool)`. Source: `gno.land/pkg/sdk/vm/handler.go:99` |
| `vm/qpkgmeta_json` | `<pkgpath>` | `{"status":"live"\|"inert"\|"absent", creator, height, max_deposit, reason, pending}` | Live: veripulse → `inert`, height 1353635, reason `waiting for a package approver to enable it`; an unused path → `{"status":"absent"}`. Source: `handler.go:112`, reason string `keeper_inert.go:529` |
| `params/<module>:<key>` | — | JSON value | Live (section 2) |

## 4. Error strings → rules

Each rule in `internal/diag/rules.go` matches text the chain or gnokey really prints.

| Class | String matched | Source | Repro |
|---|---|---|---|
| out_of_gas | `gas used (%d) exceeds tx's gas wanted (%d) during operation: %v; simulate with consensus maximum (%d) to get real transaction usage` | `tm2/pkg/store/types/gas.go:141` | `local-addpkg-oog-simulated`, `local-addpkg-oog-onchain`, Onyx `Rzxiy…`, `/QrN…` |
| out_of_gas (simulated vs on-chain) | `during operation: simulation` means gnokey's pre-broadcast simulation, which runs at the consensus maximum, so its GAS USED is the **true** need; on chain the tx stops at `-gas-wanted`, so GAS USED is only a **lower bound** | `tm2/pkg/crypto/keys/client/maketx_test.go:170` (simulation wording) | Local: on-chain stop at 1,549,179 vs simulated need 3,623,589 for the same deploy. Onyx: bolisong stopped at 2,001,101, its later success used 7,390,875 (`pBIPy…`). |
| insufficient_fee | `insufficient fees; got: {Gas-Wanted: %d, Gas-Fee %s}, fee required: %+v as block gas price` | `tm2/pkg/sdk/auth/ante.go:569` | `local-addpkg-fee` |
| (fee math) | the fee passes when fee/gas_wanted ≥ price/gas, compared by cross-multiplication, so the minimum is `ceil(gas_wanted × price ÷ gas)` | `tm2/pkg/std/gasprice.go:85` (`IsGTE`), used at `ante.go:560` | 10,000,000 gas → 10000ugnot at 1ugnot/1000gas: `fixed-addpkg-fee` OK |
| storage_deposit_cap | `not enough deposit to cover the storage usage: requires %d%s for %d bytes` | `gno.land/pkg/sdk/vm/keeper.go:2530` | `local-addpkg-deposit`, Onyx `wyZV…` |
| insufficient_funds | `insufficient funds to pay for fees; %d%s < %s` / `insufficient account funds; %d%s < %s` / `lockStorageDeposit failed for realm %s: %w` | `ante.go:528`, `tm2/pkg/sdk/bank/keeper.go:380`, `keeper.go:2537` | `local-send-funds`, Onyx `vJ+K…`, `Ag4G…`, `69cb…` |
| insufficient_funds (new key) | `unknown address error` / `account <addr> does not exist`: an address the chain has never seen (never funded) | node trace `tm2/pkg/std/errors.go:102` in the capture | `onyx-addpkg-unfunded` |
| namespace_unauthorized | `%s is not authorized to deploy packages to namespace \`%s\`` | `keeper.go:616`; the namespace is the first path element after `r/` or `p/` (`keeper.go:504`, regex `reNamespace`), checked by `r/sys/names.IsAuthorizedAddressForNamespace` (`keeper.go:606`) | Onyx `wdEL…`; the address namespace is allowed (live qeval above, and `tAD7X…` deployed exactly the path Hangover suggests) |
| package_exists | `package already exists: <path>` | `keeper.go:902` | `local-addpkg-exists`, Onyx `Ohcg…` |
| invalid_package_path (name) | `package name %q does not match path element %q`; a `/vN` suffix is skipped | `gnovm/pkg/gnolang/mempackage.go:265-283` | `local-addpkg-name-mismatch`, `local-addpkg-invalid-path` |
| invalid_package_path (files) | `mempackage %q has unsorted files` | `tm2/pkg/std/memfile.go:130` | Onyx `c9I9…` |
| invalid_package_path (gnomod) | `gnomod.toml not in mem package %s (name=%s)` / `invalid gnomod.toml: 'module' is required` | `gnovm/pkg/gnomod/parse.go:134`, `gnovm/pkg/gnomod/file.go:118` | Onyx `aD4q…` |
| bad_call (arity) | `wrong number of arguments in call to %s: want %d got %d` (the count includes `cur realm`) | `gno.land/pkg/sdk/vm/keeper.go:1441` | Onyx `uTpD…` (two values packed in one `-args`) |
| bad_call (non-crossing) | `function %s is non-crossing and cannot be called with MsgCall; query with vm/qeval or use MsgRun` | `keeper.go:1355` | Onyx `5cVF…`; `gnokey query vm/qeval -data "<pkg>.<expr>"` works (ran it) |
| bad_call (argument type) | `error parsing int64 "": …` | `gno.land/pkg/sdk/vm/convert.go:108` (one format per integer type) | Onyx `ot0/…` |
| bad_call (no such function) | `name %s not declared` | `gnovm/pkg/gnolang/nodes.go:1856` | Onyx `9GmC…` |
| compile_error | type-check errors (`<file>:<line>:<col>: <msg>`) | — | `local-addpkg-typecheck` |
| realm_panic | `panic: <msg>` + frames `<Func> at <pkg>/<file>:<line>` in the VM's stack | — | `local-call-panic`, `local-call-panic-onchain`, Onyx `ig78…` |
| signature | `signature verification failed; verify correct account, sequence, and chain-id` | `ante.go:302`, `ante.go:363` | `onyx-chainid`, `local-addpkg-chainid` (Hangover reads the node's real chain id from `/status`) |
| tx_decode | `non-canonical encoding of %v: …` plus the hint ` (upgrade your client to gno v1.7.1+)` | `tm2/pkg/amino/amino.go:1224`, `tm2/pkg/sdk/baseapp.go:761` | `onyx-old-gnokey-v150-send` (gnokey v1.5.0 against Onyx) |
| package_not_live | `unexpected node with location <pkg>:0:0`: the raw panic when a call targets a path with no live code (absent **or** inert) | `gnovm/pkg/gnolang/store.go:947` | `local-call-absent-pkg`, Onyx `nITM…` (inert), `dghH…` (deploy-and-call) |
| run_restricted | `%s is not authorized to send MsgRun; see the vm run_submitters param` | `gno.land/pkg/gnoland/app.go:1595` with format at `app.go:1635` | `onyx-run-restricted` (Onyx, stack shows `app.go:1634`/`1594`) |
| unspendable_send | `… a package submitted under the "inert" policy cannot carry a payment, because init() runs in a later message …` | `keeper.go:1028` | Onyx `VG8k…` |
| not_pkg_approver | `address %s is not a pkg approver` | `gno.land/pkg/sdk/vm/keeper_inert.go:78` | Onyx `ADBq…` |
| stale_approval | `the parked package at %s is not the submission that was approved (approved the one from height %d, parked one is from height %d); it was re-submitted after review` (and the source-hash variant) | `keeper_inert.go:131-148` | Onyx `fdjG…` |

## 4b. Coverage of every failed Onyx transaction

`go run ./scripts/onyxstats failed.json` classifies, offline, every tx the indexer returns for
`getTransactions(where:{success:{eq:false}})`: on 2026-12-10, 945 txs (heights 88,989 to 1,745,114),
all 945 got a class (none left as unknown). A seeded random sample of 30 was checked by hand against
the chain's own message (`go run ./scripts/onyxstats failed.json sample`); all 30 matched.

| class | txs |
|---|---|
| realm_panic | 568 |
| out_of_gas | 210 |
| insufficient_funds | 73 |
| package_not_live | 32 |
| bad_call | 22 |
| invalid_package_path | 16 |
| package_exists | 12 |
| unspendable_send | 5 |
| not_pkg_approver | 4 |
| namespace_unauthorized, storage_deposit_cap, stale_approval | 1 each |

## 5. Behaviour under the inert policy

- An addpkg is parked: submit-time checks are path, existence, namespace, CLA, the -send refusal and
  `AddInertPackagePreprocess` gas (`keeper.go:1000`). Type-checking, `init()` and the storage deposit
  happen later, when an approver sends MsgEnablePackage. (Source: `keeper.go` around 990-1050, `keeper_inert.go`.)
- So an addpkg that prints `OK!` on Onyx is **not** live yet. `hangover pkg <path>` reads `vm/qpkgmeta_json`.
- An addpkg and a call to it in the same tx always fails: the call hits `store.go:947`, and the whole
  tx reverts (Onyx `dghH…`, live policy check in its `--proof` output).
- An out-of-gas addpkg on Onyx fails in `AddInertPackagePreprocess` (Onyx `/QrN…`).

## 6. gnokey behaviour

| Fact | Checked |
|---|---|
| `maketx` simulates before broadcasting by default; `-simulate only` prints the result and stops; `-simulate skip` broadcasts without simulating | Source: `tm2/pkg/crypto/keys/client/maketx.go:106-118`; Repro: `local-simulate-only` (HEIGHT 0, no hash), `local-addpkg-oog-onchain` (skip) |
| Simulation output carries GAS USED, STORAGE DELTA (bytes), STORAGE FEE and `INFO: estimated gas usage: N (suggested, with 5% margin: M), gas fee: Fugnot, current gas price: 1ugnot/1000gas` | Repro: `local-simulate-only` |
| `go install github.com/gnolang/gno/gno.land/cmd/gnokey@v1.8.1-rc.1` works (Go ≥ 1.25.9; the toolchain switches automatically) | Ran it; every capture's header names the build |
| gnokey's RPC client dials TCP itself and ignores `HTTPS_PROXY` | Observed in this sandbox (DNS failure behind the proxy). Not a Hangover rule; the reason the captures used a local relay. |

## 7. Gno API facts behind `kb/migrations.yaml`

| Fact | Source |
|---|---|
| `banker.NewBanker(bt BankerType, rlm realm) Banker`: the realm is a second argument | `gnovm/stdlibs/chain/banker/banker.gno:117`; error captured in `local-addpkg-typecheck` |
| the `std` package is gone (split into `chain`, `chain/runtime`, `chain/banker`, …) | `gnovm/stdlibs/` tree; Onyx `nITM…`'s parked source imports `"std"` and was never enabled |
| `PreviousRealm` moved to `chain/runtime/unsafe`; the idiom is `cur.Previous().Address()` | `gnovm/stdlibs/chain/runtime/unsafe/unsafe.gno:26` |
| crossing functions take `cur realm` first and are called as `pkg.F(cross, …)`; tests use `F(cross(cur), …)` | every `examples/` realm at the tag; our own `onchain/` tests pass with it |
| `testing.SetRealm` must be called in the test body: calling it inside a helper function has no effect on the next `cross(cur)` call | found while writing `onchain/r/casebook` tests (a helper `as(addr)` failed, inlining passed) |
| `p/nt/avl/v0`, `p/nt/ufmt/v0`, `p/nt/seqid/v0`, `p/nt/ownable/v0` are live on Onyx; `p/demo/avl` and unversioned `p/nt/avl` are absent | Live `vm/qpkgmeta_json` |

Every migration's broken example is in `testdata/migrations/` with its real `gno lint` error, and
its fixed version in `testdata/migrations-fixed/` lints clean. `kb/kb_test.go` checks each pattern
against its own captured error.

## 8. Local node used for reproductions

`gnoland` v1.8.1-rc.1, chain id `hangover-local`, started with
`gnoland start -lazy -skip-failing-genesis-txs -chainid hangover-local` and the test address
added to the genesis balances. It runs the permissionless code policy (not inert), so local
deploys go live at once; that difference is noted in each capture's header (`# remote:`).
Scripts: `scripts/local-repro.sh` (failures), `scripts/local-e2e.sh` (whyfail + casebook),
`scripts/local-fixes.sh` (the suggested fixes, captured as `fixed-*.txt`).

## 9. Not verified / open

- The gpao approver's own source is not public, so Hangover does not claim why a package stays
  inert beyond what `qpkgmeta_json` says plus static checks (removed imports, `gno lint`).
- Who the approvers are and what they check: our three packages were enabled 3 to 14 blocks after
  submission (section 10), but approval is not guaranteed and its timing is not a chain rule.

## 10. Onyx runs with the funded test key (2026-12-10)

Key `g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr` (account 7583), funded with 100000000ugnot at
faucet.gno.land by the project owner. Every capture below is in `corpus/captures/`, unedited.

| What | Result | Tx / height |
|---|---|---|
| `hangover fix --send` addpkg whyfail (asked for 1M gas) | measured 8,445,431, sent 10,140,000 / 10140ugnot, OK | `1I6iyo+DFT0HVEQ31xVK6I5cIissou0lm/9GAv8PnF8=` / 1748562 |
| same for casebook | measured 17,782,723, OK | `gQp9tO1nUXZifmcOzNaWZkzOSsg+1vjHxxIqNdL2U84=` / 1748566 |
| same for hangoverdemo | measured 5,304,311, OK | `WPTeRLg6QiiHVl5pKwNU7eTWtW3tuBGOUyTSSaUVWyo=` / 1748567 |
| call hangoverdemo.Claim while parked | `internal error` / `unexpected node with location …hangoverdemo:0:0` | `uc4gvip1OWMARREEKDEKNIhmpgGD9Gm8QaC9tKINm0U=` / 1748569 |
| package approvers enable the three packages | `enable_package` txs (indexer typeUrl) | `r6WcgPGBz4giKhB4RczJCcTOtEFCipF7CcoYFNk2gtI=` / 1748570, `5izkR7fmel/Z+I+DECBB1R7escSS16BG2LYnf8qnaaE=` / 1748575, `QOUWtVXb643BuvIylkc7CQc7meyw0H32avpVC5yuZAU=` / 1748576 |
| `vm/qpkgmeta_json` afterwards | `"status":"live"` for all three, `max_deposit` 100000000ugnot (the default deposit param) | `gnokey query vm/qpkgmeta_json -data gno.land/r/<addr>/casebook -remote https://rpc.onyx.testnets.gno.land:443` |
| Claim after enable | OK | `3+iCbmSxyCTviDJzFFNmAU2Ajv5fcmBGoq4fS7fSrnQ=` / 1748592 |
| Tip(500) | whyfail panic `…hangoverdemo: Tip: bad_amount: n must be 1..100, got 500` | `eT1cqzqcbVYnNATNicEDiKvwaC/zzmx96PEneQuar9M=` / 1748593 |
| Tip(5) | OK | `hkCo8S8IpX3DvZrZqNE8tV46W3YNRXOW8AtnpJBajII=` / 1748594 |
| casebook.Add for `whyfail\|gno.land/r/<addr>/hangoverdemo\|Tip\|bad_amount` | OK, entry #1 | `K60Z3M388oIh2UtxoQ8ATaP0GkqoFXGf6X4zQtujyJA=` / 1748595 |
| -gas-fee 1ugnot for 10M gas | `insufficient fees; got: {Gas-Wanted: 10000000, Gas-Fee 1ugnot}, fee required: 1ugnot/1000gas` (CheckTx, nothing charged) | capture only |
| send signed for -chainid test5 | `signature verification failed; verify correct account, sequence, and chain-id` | capture only |
| send with -gas-wanted 100000 | out of gas in the ante handler: `gas used (313500) exceeds tx's gas wanted (100000) during operation: DepthSet` | capture only |
| maketx run | `… is not authorized to send MsgRun; see the vm run_submitters param` (simulation, GAS USED 0) | capture only |
| corrected send (-chainid onyx-1, 1M gas) | OK | `hDPq2s8rHYwzhFa6oVf6GxNSa2U8CBOPPbCU8jLKnQY=` / 1748576 |

Balance after all of the above: 96498250ugnot (fees plus the storage deposits charged at enable).

## 11. Gno.land mainnet (`gnoland-1`, 2026-12-12)

Same key and address as §10. Each addpkg was sent with plain `gnokey maketx addpkg -chainid gnoland-1`, with `-remote` pointed at a local TCP relay to `https://rpc.gno.land` (the sandbox has no direct DNS); gas was sized from a simulation (whyfail measured 8,445,548 on mainnet; casebook and hangoverdemo from Onyx simulations of the same source).

| What | Result | Tx / height |
|---|---|---|
| `/status` | node `v1.0.0-rc.0`, network `gnoland-1` | `curl -s https://rpc.gno.land/status` |
| params | `auth` gas price 1ugnot/1000gas, `vm:p:storage_price` 100ugnot, `vm:p:code_submission_policy` `inert`, 4 `vm:p:pkg_approvers` | `abci_query?path="params/vm:p:pkg_approvers"` |
| addpkg whyfail (10,140,000 gas, -max-deposit 5000000ugnot) | OK, gas used 8,445,644; first seen `live` 06:02Z | `PulUY3D5lG1SSS5Xc5joUWfr9zlGI4p27Rb0Ijb3heQ=` / 2222690 |
| addpkg casebook (32,000,000 gas, -max-deposit 25000000ugnot) | OK, gas used 25,139,807; `inert` ("waiting for a package approver to enable it") through 2026-12-14 12:34Z, `live` by 2026-12-15 02:34Z, after the GPAS batch that published all parked packages | `Y4nECFEhRz4uOcN6UcvTezPzRz22nLrJO02HHqBTVhQ=` / 2223723 |
| addpkg hangoverdemo (6,370,000 gas, -max-deposit 3000000ugnot) | OK, gas used 5,304,531; first seen `live` 07:03Z | `9ncGbTlMJJxg7H3ATp28iNfDpLWftaSrsiaIDOqSWYY=` / 2223724 |
| `vm/qinertpaths` with prefix `gno.land/` | 133 packages parked, casebook among them (13:20Z) | `abci_query?path="vm/qinertpaths"&data=<base64 "gno.land/">` |
| gnoweb | `https://gno.land/p/<addr>/whyfail` and `/r/<addr>/hangoverdemo` → 200; `/r/<addr>/casebook` → 404 while inert, 200 once live | `curl -s -o /dev/null -w '%{http_code}' …` |

Balance after the three deploys: 48660190ugnot (from 50000000ugnot). The status times are when a 20-second poll of `vm/qpkgmeta_json` first saw the change, not enable-tx heights (no mainnet indexer was used).
