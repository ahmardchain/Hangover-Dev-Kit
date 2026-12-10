#!/usr/bin/env python3
"""Regenerate the README corpus tables and counts from corpus/cases.yaml.

Usage: python3 scripts/readmetable/gen.py   (rewrites README.md in place)

The README shows a few featured rows (one per main class, each with proof the
fix works) and the full list in a <details> block, between the markers
<!-- corpus:start --> and <!-- corpus:end -->.
"""
import re, pathlib, yaml
root = pathlib.Path(__file__).resolve().parents[2]
cases = yaml.safe_load((root / "corpus/cases.yaml").read_text())
fails = [c for c in cases if c["class"] != "success"]

# Evidence that is not a later success: "none…", "blocked…", "n/a…".
def proven(c):
    e = c.get("evidence", "")
    return bool(e) and not e.startswith(("none", "blocked", "n/a"))

# One per main class, all with proof the fix works.
FEATURED = [
    "onyx-addpkg-oog", "onyx-addpkg-fee", "onyx-deposit-cap", "onyx-addpkg-unfunded",
    "onyx-call-own-parked", "onyx-namespace", "onyx-whyfail-onchain", "onyx-chainid",
]
n, m = len(fails), sum(proven(c) for c in fails)
num = {c["id"]: i for i, c in enumerate(fails, 1)}
for f in FEATURED:
    assert f in num and proven(fails[num[f] - 1]), f

cell = lambda s: str(s).replace("|", "\\|").replace("\n", " ")
def row(c):
    inp = f"Onyx tx `{c['tx'][:10]}…`" if c.get("tx") else f"[capture](corpus/captures/{c['capture']})"
    return f"| {num[c['id']]} | {inp} | `{c['class']}` | {cell(c['summary'])} | {cell(c.get('evidence') or 'none checked')} |"
head = ["| # | Input | Class | What happened | Proof the fix works |", "|---|---|---|---|---|"]
byid = {c["id"]: c for c in fails}
featured = "\n".join(head + [row(byid[f]) for f in FEATURED])
full = "\n".join(head + [row(c) for c in fails])
block = (f"<!-- corpus:start -->\n{featured}\n\n<details>\n<summary>All {n} failures</summary>\n\n"
         f"{full}\n\n</details>\n<!-- corpus:end -->")

p = root / "README.md"
s = p.read_text()
if "<!-- corpus:start -->" in s:
    s = re.sub(r"<!-- corpus:start -->.*?<!-- corpus:end -->", lambda _: block, s, count=1, flags=re.S)
else:
    s = re.sub(r"\| # \| Input \| Class .*?\n(?:\|.*\n)+", lambda _: block + "\n", s, count=1)
s = re.sub(r"corpus-\d+%20real%20failures", f"corpus-{n}%20real%20failures", s)
s = re.sub(r"^\d+ real failures(, \d+ with proof the fix works)?,", f"{n} real failures, {m} with proof the fix works,", s, flags=re.M)
s = re.sub(r"the corpus \(\d+ failures \+ \d+ success controls?", f"the corpus ({n} failures + {len(cases)-n} success controls", s)
p.write_text(s)
print(f"{len(cases)} cases, {n} failures, {m} with proof")
