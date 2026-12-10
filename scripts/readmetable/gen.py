#!/usr/bin/env python3
"""Regenerate the README corpus table and counts from corpus/cases.yaml.

Usage: python3 scripts/readmetable/gen.py   (rewrites README.md in place)
"""
import re, sys, yaml, pathlib
root = pathlib.Path(__file__).resolve().parents[2]
cases = yaml.safe_load((root / "corpus/cases.yaml").read_text())
fails = [c for c in cases if c["class"] != "success"]
def proven(c):
    e = c.get("evidence", "")
    return bool(e) and not e.startswith(("none", "blocked"))
n, m = len(fails), sum(proven(c) for c in fails)
rows = ["| # | Input | Class | What happened | Proof the fix works |", "|---|---|---|---|---|"]
for i, c in enumerate(fails, 1):
    if c.get("tx"):
        inp = f"Onyx tx `{c['tx'][:10]}…`"
    else:
        inp = f"[capture](corpus/captures/{c['capture']})"
    cell = lambda s: str(s).replace("|", "\\|").replace("\n", " ")
    rows.append(f"| {i} | {inp} | `{c['class']}` | {cell(c['summary'])} | {cell(c.get('evidence') or 'none checked')} |")
table = "\n".join(rows)
p = root / "README.md"
s = p.read_text()
s = re.sub(r"\| # \| Input \| Class .*?\n(?:\|.*\n)+", table + "\n", s, count=1)
s = re.sub(r"corpus-\d+%20real%20failures", f"corpus-{n}%20real%20failures", s)
s = re.sub(r"^\d+ real failures(, \d+ with proof the fix works)?,", f"{n} real failures, {m} with proof the fix works,", s, flags=re.M)
s = re.sub(r"the corpus \(\d+ failures \+ \d+ success controls?", f"the corpus ({n} failures + {len(cases)-n} success controls", s)
p.write_text(s)
print(f"{len(cases)} cases, {n} failures, {m} with proof")
