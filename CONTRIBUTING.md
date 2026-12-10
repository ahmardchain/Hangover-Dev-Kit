# Contributing

Issues and pull requests are welcome. A failure Hangover gets wrong, or calls `unknown`, is the most useful report. Include the tx hash or the exact gnokey output.

## Add a corpus case

Cases live in [`corpus/cases.yaml`](corpus/cases.yaml). Each entry is a real failure. Set exactly one of `tx` or `capture`.

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | unique name, used by tests and the playground |
| `tx` | one of these | Onyx tx hash. The indexer snapshot must be `corpus/onyx/<hash>.json` (`go run ./scripts/snapshot <hash>`) |
| `capture` | one of these | file name under `corpus/captures/`, verbatim gnokey output with a `# command:` header |
| `class` | yes | the class Hangover must return (`out_of_gas`, `insufficient_fee`, …) |
| `summary` | yes | one line, what happened |
| `fixed` | no | the command or change that works |
| `evidence` | no | proof the fix worked: a later tx, a `fixed-*.txt` capture, or `none` / `n/a` with a reason |
| `contains` | no | substrings the explanation, fix, or command must include |
| `label` | no | `verified` or `inferred`, checked only by the online test |

This capture case is already in the file. Copy its shape:

```yaml
- id: local-addpkg-fee
  capture: local-addpkg-fee.txt
  class: insufficient_fee
  contains: ["10000ugnot"]
  summary: "-gas-fee 1ugnot for -gas-wanted 10,000,000; the minimum is 10000ugnot at 1ugnot/1000gas"
  fixed: "-gas-fee 10000ugnot"
  evidence: "corpus/captures/fixed-addpkg-fee.txt (OK)"
```

Check it offline:

```bash
go test ./internal/corpus -count=1
```

`HANGOVER_ONLINE=1 go test ./internal/corpus -run Online` re-fetches Onyx txs. It needs the network and is what the weekly CI job runs.

## Casebook

A community explanation is a different thing from a corpus case. The command is in [docs/REFERENCE.md](docs/REFERENCE.md#community). Hangover shows casebook text as community-written and never marks it verified.
