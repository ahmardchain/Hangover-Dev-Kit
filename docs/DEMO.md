# Demo video script (under 3 minutes)

Everything shown is real: Onyx transactions from `corpus/cases.yaml` and commands from this repo.
Record at 1280×720 or larger, terminal font 18px+.

| Time | Screen | Say |
|---|---|---|
| 0:00–0:15 | Playground, `?ex=onyx-call-inert-pkg` loading | "Failed Gno transaction? Know why. Get the fix. On Onyx, this call failed with just *internal error*." |
| 0:15–0:45 | The slip: `package_not_live ✔ verified`, why, fix, facts | "Hangover looked it up: the package is parked by the inert policy, and it will never be enabled, because its source imports `std`, which no longer exists. Each fact has the query behind it." Open one proof. |
| 0:45–1:10 | Click `onyx-deposit-cap` | "Here a call needed 22.1M ugnot of storage deposit with a 20M cap. Hangover computes the deposit from the live storage price and rewrites the command." Point at the copy button and the math note. |
| 1:10–1:40 | Terminal: `hangover fix --send -- gnokey maketx addpkg … -gas-wanted 1000000 -max-deposit 1000ugnot …` on the local node | "Before broadcasting, `fix` simulates the deploy, sizes gas, fee and deposit with 20% headroom, and only sends with --send. OK at height N." |
| 1:40–1:55 | Terminal: `hangover tx uTpD8oPVNwwUH48hbT5/FBwQ7trlQvLQcM+K8mtZxGQ=` | "Two values packed into one -args; Hangover shows the exact split." |
| 1:55–2:05 | Run 2 of [docs/agent-demo.md](agent-demo.md): a coding agent's deploy fails out of gas, it calls Hangover's `fix_command`, and the command it returns gives OK | "Agents guess flags too. Over MCP, this one asked Hangover instead, and its command worked first time." |
| 2:05–2:30 | `onchain/p/whyfail` code, then `hangover tx eT1cqzqcbVYnNATNicEDiKvwaC/zzmx96PEneQuar9M=` (a real Onyx tx) with casebook entry #1 | "Realms can use whyfail for stable error codes. Hangover decodes them exactly, and only when the stack proves the realm raised it. The casebook realm adds community explanations." |
| 2:30–2:40 | Corpus table in [REFERENCE.md](REFERENCE.md#proof-corpus), CI badge | "Every example here is real, and CI checks the whole corpus on every push." |
| 2:40–3:00 | Corpus numbers, then the links card | "45 real failures, 31 with proof that the fix works, and every one of Onyx's 945 failed transactions gets a class. Next: a CI check against each new gno release and growing the casebook, which is live on Onyx. Repo, playground and on-chain paths are on screen." |
