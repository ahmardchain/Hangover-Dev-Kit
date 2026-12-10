#!/usr/bin/env python3
"""Regenerate the corpus tables and counts from corpus/cases.yaml.

Usage: python3 scripts/readmetable/gen.py

The corpus table lives in docs/REFERENCE.md, between <!-- corpus:start --> and
<!-- corpus:end -->: a few featured rows (one per main class, each with proof
the fix works) and the full list in a <details> block. Capture links are
relative to docs/. Count phrases in that file and the README badge are updated
when the wording still matches.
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
    inp = f"Onyx tx `{c['tx'][:10]}…`" if c.get("tx") else f"[capture](../corpus/captures/{c['capture']})"
    return f"| {num[c['id']]} | {inp} | `{c['class']}` | {cell(c['summary'])} | {cell(c.get('evidence') or 'none checked')} |"
head = ["| # | Input | Class | What happened | Proof the fix works |", "|---|---|---|---|---|"]
byid = {c["id"]: c for c in fails}
featured = "\n".join(head + [row(byid[f]) for f in FEATURED])
full = "\n".join(head + [row(c) for c in fails])
block = (f"<!-- corpus:start -->\n{featured}\n\n<details>\n<summary>All {n} failures</summary>\n\n"
         f"{full}\n\n</details>\n<!-- corpus:end -->")

def patch_counts(text):
    text = re.sub(r"corpus-\d+%20real%20failures", f"corpus-{n}%20real%20failures", text)
    text = re.sub(
        r"^\d+ real failures(, \d+ with proof the fix works)?,",
        f"{n} real failures, {m} with proof the fix works,",
        text,
        flags=re.M,
    )
    text = re.sub(
        r"the corpus \(\d+ failures \+ \d+ success controls?",
        f"the corpus ({n} failures + {len(cases)-n} success controls",
        text,
    )
    return text

ref = root / "docs/REFERENCE.md"
s = ref.read_text()
if "<!-- corpus:start -->" not in s:
    raise SystemExit("docs/REFERENCE.md: corpus markers not found")
s = re.sub(r"<!-- corpus:start -->.*?<!-- corpus:end -->", lambda _: block, s, count=1, flags=re.S)
ref.write_text(patch_counts(s))

readme = root / "README.md"
readme.write_text(patch_counts(readme.read_text()))
print(f"{len(cases)} cases, {n} failures, {m} with proof")
