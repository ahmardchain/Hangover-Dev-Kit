# VERIFY.md: check Hangover's claims yourself

Every claim in the README can be checked with a command below. You need Go 1.24+ and `curl`/`jq`.
Nothing here needs a wallet or a key.

```bash
git clone https://github.com/ahmardchain/Hangover-Dev-Kit && cd Hangover-Dev-Kit
go build -o hangover ./cmd/hangover
```

## 1. The tests pass

```bash
go test ./...                                              # unit tests + corpus (45 failures + 2 success controls), offline
HANGOVER_ONLINE=1 go test ./internal/corpus -run Online -v # every Onyx case, re-diagnosed live
```

On-chain packages (needs the gno release Onyx runs):

```bash
go install github.com/gnolang/gno/gnovm/cmd/gno@v1.8.1-rc.1
GNO=gno GNOROOT="$(go env GOMODCACHE)/github.com/gnolang/gno@v1.8.1-rc.1" scripts/gno-test.sh
```

## 2. The examples are real, not made up

Pick any Onyx case in `corpus/cases.yaml` and fetch it yourself from the public indexer:

```bash
curl -s https://indexer.onyx.testnets.gno.land/graphql/query -H 'content-type: application/json' \
  -d '{"query":"{ getTransactions(where:{hash:{eq:\"wyZVXcUrxwAOjNa+z93gJ/F+CR5j+EB39iuSNPtMh04=\"}}) { block_height success response { log } } }"}' | jq .
```

Compare it with the saved snapshot `corpus/onyx/wyZVXcUrxwAOjNa-z93gJ_F-CR5j-EB39iuSNPtMh04.json`.
The offline test fails if a snapshot holds a different tx than its case names.

The "proof the fix works" hashes are fetched the same way: for example `Lr1qWrX1/2BZEBt2Nn5g9x9YL8OE4Cz/8FK72NribGo=`
is the same `FillDummies` call with `-max-deposit 25000000ugnot`, succeeding 13 blocks after the failure.

Captures in `corpus/captures/` are verbatim gnokey output; each header names the gnokey build, the node and
the exact command. Reproduce the local ones with a local node: `scripts/local-repro.sh`, `scripts/local-e2e.sh`,
`scripts/local-fixes.sh` (see `docs/VERIFIED.md` §8).

## 3. The diagnoses check out against the chain

```bash
./hangover tx wyZVXcUrxwAOjNa+z93gJ/F+CR5j+EB39iuSNPtMh04= --proof
```

Every fact marked ✔ prints the `curl` that shows it. Run any of them. For example the storage price behind
the deposit math:

```bash
curl -s 'https://rpc.onyx.testnets.gno.land/abci_query?path=%22params/vm:p:storage_price%22' | jq -r .result.response.ResponseBase.Data | base64 -d
```

## 4. The error strings come from gno's source

`docs/VERIFIED.md` §4 lists every string a rule matches with its file and line in gnolang/gno at tag
`v1.8.1-rc.1` (the release Onyx runs, per `misc/deployments/onyx.gno.land/UPGRADES.md`). For example:

```bash
curl -s https://raw.githubusercontent.com/gnolang/gno/v1.8.1-rc.1/gno.land/pkg/sdk/vm/keeper.go | sed -n 2530p
```

## 5. "All 945 failed Onyx transactions are classified"

```bash
curl -s https://indexer.onyx.testnets.gno.land/graphql/query -H 'content-type: application/json' \
  -d "{\"query\":\"{ getTransactions(where:{success:{eq:false}}) { $(go run ./scripts/printfields) } }\"}" > failed.json
go run ./scripts/onyxstats failed.json          # histogram; new failures since 2026-12-10 will raise the count
go run ./scripts/onyxstats failed.json sample   # 30 random txs: class beside the chain's own message
```

## 6. The quotes in "The problem" are exact

The seven quotes are in [docs/REFERENCE.md](docs/REFERENCE.md#the-problem). Each links to the entrant's repository; search its README for the quoted text.

## 7. The playground runs the same engine

```bash
scripts/build-web.sh && python3 -m http.server -d web 8000
```

Open `http://localhost:8000/?ex=onyx-deploy-and-call`. The page loads `hangover.wasm`, built from
`cmd/hangover-wasm` with the same `internal/diag` rules, and queries Onyx directly from your browser
(both Onyx endpoints send `Access-Control-Allow-Origin: *`).
