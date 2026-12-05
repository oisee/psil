#!/usr/bin/env python3
"""Measure the witness world (reports/2026-12-05-017-witness-world.md).

Usage:  go build -o /tmp/sandbox ./cmd/sandbox
        python3 tools/witness_measure.py /tmp/sandbox [outdir]

Runs npcs 16/32/128 x seeds 1..5 x 5000 ticks in five modes and prints
markdown tables. Every number comes from the chronicle's summary line and
event lines, and from the "alive=... trades=..." line on stderr.
"""
import json, os, re, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

BIN = sys.argv[1]
OUT = sys.argv[2] if len(sys.argv) > 2 else tempfile.mkdtemp(prefix="witness-")
os.makedirs(OUT, exist_ok=True)
NPCS, SEEDS, TICKS = [16, 32, 128], [1, 2, 3, 4, 5], 5000
MODES = {
    "no theft": [],
    "theft, none seeded": ["--theft", "--thieves", "0"],
    "theft, 1/8 seeded": ["--theft"],
    "wfc, no theft": ["--wfc-genome"],
    "wfc, theft, none seeded": ["--theft", "--thieves", "0", "--wfc-genome"],
}


def run(job):
    mode, n, seed = job
    path = os.path.join(OUT, "%s_%d_%d.jsonl" % (re.sub(r"\W+", "-", mode), n, seed))
    cmd = [BIN, "--npcs", str(n), "--ticks", str(TICKS), "--seed", str(seed), "--chronicle", path] + MODES[mode]
    err = subprocess.run(cmd, capture_output=True, text=True, check=True).stderr
    m = re.search(r"^alive=(\d+) .* trades=(\d+)", err, re.M)
    r = {"alive": int(m.group(1)), "trades": int(m.group(2)), "late": 0}
    for line in open(path):
        d = json.loads(line)
        if d["t"] == "summary":
            r["sum"] = d
        elif d["t"] == "event" and d["kind"] == "theft" and d["tick"] >= TICKS - 1000:
            r["late"] += 1
    return job, r


jobs = [(m, n, s) for m in MODES for n in NPCS for s in SEEDS]
with ThreadPoolExecutor(max_workers=os.cpu_count() or 4) as ex:
    res = dict(ex.map(run, jobs))


def pct(a, b):
    return "%d/%d (%d%%)" % (a, b, round(100 * a / b)) if b else "0/0 (n/a)"


print("| npcs | mode | thefts/1000 ticks (min..max by seed) | thefts in last 1000 ticks | item/gold | witnessed | recalled +200 | recalled +1000 |")
print("|---|---|---|---|---|---|---|---|")
for n in NPCS:
    for mode in MODES:
        if "no theft" in mode:
            continue
        rs = [res[(mode, n, s)] for s in SEEDS]
        S = [r["sum"] for r in rs]
        th = [s["thefts"] for s in S]
        rc = lambda i, k: sum(s["recall"][i][k] for s in S)
        print("| %d | %s | %.1f (%.1f..%.1f) | %d | %d/%d | %s | %s | %s |" % (
            n, mode, sum(th) / len(th) / (TICKS / 1000), min(th) / (TICKS / 1000), max(th) / (TICKS / 1000),
            sum(r["late"] for r in rs),
            sum(s["thefts_item"] for s in S), sum(s["thefts_gold"] for s in S),
            pct(sum(s["thefts_witnessed"] for s in S), sum(th)),
            pct(rc(0, "remembered"), rc(0, "due")), pct(rc(1, "remembered"), rc(1, "due"))))

print()
print("| npcs | mode | alive at end (by seed) | mean | trades (by seed) | mean | attacks | kills | same person after 1000 ticks, from tick 0 | from ticks 1000..4000 | of those, same brain |")
print("|---|---|---|---|---|---|---|---|---|---|---|")
for n in NPCS:
    for mode in MODES:
        rs = [res[(mode, n, s)] for s in SEEDS]
        S = [r["sum"] for r in rs]
        al, tr = [r["alive"] for r in rs], [r["trades"] for r in rs]
        sv = lambda k, lo: sum(w[k] for s in S for w in s["survival"] if (w["from"] == 0) == (lo == 0))
        print("| %d | %s | %s | %.1f | %s | %.1f | %d | %d | %s | %s | %s |" % (
            n, mode, " ".join(map(str, al)), sum(al) / len(al), " ".join(map(str, tr)), sum(tr) / len(tr),
            sum(s["attacks"] for s in S), sum(s["kills"] for s in S),
            pct(sv("survived", 0), sv("alive", 0)), pct(sv("survived", 1), sv("alive", 1)),
            pct(sv("same_brain", 1), sv("survived", 1))))
print("\nchronicles in", OUT, file=sys.stderr)
