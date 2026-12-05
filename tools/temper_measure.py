#!/usr/bin/env python3
"""Measure temperaments (reports/2026-12-05-019-temperament.md).

Usage:  go build -o /tmp/sandbox ./cmd/sandbox
        python3 tools/temper_measure.py /tmp/sandbox [outdir]

Runs npcs 32/128 x seeds 1..5, L = 200, 30 laps or periods, for every
configuration in CFG and prints markdown tables. Every number comes from the
"lap" lines of the chronicles (their "tempers" and "castes" parts). The
chronicles are deleted after parsing; the parsed laps are cached in
outdir/laps.json.gz, and a second call with the same outdir only prints.
"""
import gzip, json, os, statistics, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

BIN = sys.argv[1]
OUT = sys.argv[2] if len(sys.argv) > 2 else tempfile.mkdtemp(prefix="temper-")
os.makedirs(OUT, exist_ok=True)
NPCS, SEEDS, L, LAPS, T0 = [32, 128], [1, 2, 3, 4, 5], 200, 30, 1001
TEMPERS = ["plain", "keeper", "seeker", "both"]
MIX = ["--temper-mix", "plain:0.25,keeper:0.25,seeker:0.25,both:0.25"]
RX = ["--temper-reflex"]
ENVS = {"u": [], "f": ["--food-patch", "-1"], "m": ["--food-patch", "5"]}
ENVNAME = {"u": "food anywhere", "f": "food in one quarter, fixed", "m": "food quarter moves every 5 periods"}
SWEEP = {
    "t10": ["--temper-threshold", "10"],
    "t20": ["--temper-threshold", "20"],
    "t40": [],
    "t60": ["--temper-threshold", "60"],
    "t80": ["--temper-threshold", "80"],
    "low0": ["--temper-low", "0"],
    "hold0": ["--temper-release", "0"],
    "nohold": ["--temper-release", "40"],
}
SWEEPNAME = {"t10": "threshold 10 (release 5)", "t20": "threshold 20 (release 10)", "t40": "threshold 40, release 20 (as measured)",
             "t60": "threshold 60 (release 30)", "t80": "threshold 80 (release 40)", "low0": "low drive 0 instead of 50",
             "hold0": "release 0 (hold until the signal is gone)", "nohold": "release 40 (no holding)"}


def pure(t):
    return ["--temper-mix", t + ":1"]


CFG = {}
A, B, D = ["--loop-remember", "1"], ["--loop-remember", "0.5", "--loop-develop", "0.5"], ["--loop-remember", "0.5"]
C, CG, E = ["--loop-remember", "1", "--loop-noreset"], ["--loop-both", "1", "--loop-noreset"], ["--loop-both", "0.5"]
CFG["A-off"], CFG["A-on"] = A + MIX, A + MIX + RX
for t in TEMPERS:
    CFG["A-" + t] = A + pure(t) + RX
CFG["A-keeper-low0"] = A + pure("keeper") + RX + ["--temper-low", "0"]
CFG["B-off"], CFG["B-on"] = B + MIX, B + MIX + RX
CFG["B-keeper"], CFG["B-seeker"] = B + pure("keeper") + RX, B + pure("seeker") + RX
for e, fl in ENVS.items():
    CFG["C%s-off" % e], CFG["C%s-on" % e] = C + fl + MIX, C + fl + MIX + RX
    for t in TEMPERS:
        CFG["C%s-%s" % (e, t)] = C + fl + pure(t) + RX
    CFG["G%s-off" % e], CFG["G%s-on" % e] = CG + fl + MIX, CG + fl + MIX + RX
CFG["D-off"], CFG["D-on"] = D + MIX, D + MIX + RX
CFG["Dt-off"], CFG["Dt-on"] = D + MIX + ["--theft"], D + MIX + RX + ["--theft"]
for k, fl in SWEEP.items():
    if k != "t40":
        for base, name in ((A, "A"), (B, "B"), (C, "Cu"), (C + ENVS["m"], "Cm")):
            CFG["S-%s-%s" % (name, k)] = base + MIX + RX + fl
PLACE = ["--temper-place"]
for e, fl in ENVS.items():
    CFG["P%s-on" % e] = C + fl + MIX + RX + PLACE
    for t in TEMPERS:
        CFG["P%s-%s" % (e, t)] = C + fl + pure(t) + RX + PLACE
for near in (3, 8, 100):
    CFG["N-near%d" % near] = C + MIX + ["--temper-near", str(near)]
CFG["N-place"] = C + MIX + PLACE
CFG["E-off"], CFG["E-reward"] = E + MIX, E + MIX + ["--temper-reward"]
CFG["E-reflex"], CFG["E-both"] = E + MIX + RX, E + MIX + RX + ["--temper-reward"]


def command(cfg, n, seed, path):
    return [BIN, "--npcs", str(n), "--seed", str(seed), "--ticks", str(T0 + LAPS * L), "--loop", str(L),
            "--loop-start", str(T0), "--chronicle", path] + CFG[cfg]


def run(job):
    cfg, n, seed = job
    path = os.path.join(OUT, "%s_%d_%d.jsonl" % (cfg, n, seed))
    subprocess.run(command(cfg, n, seed, path), capture_output=True, check=True)
    laps = [json.loads(l) for l in open(path) if l.startswith('{"t":"lap"')]
    assert len(laps) == LAPS, (job, len(laps))
    os.remove(path)
    for lap in laps:
        for c in lap["castes"].values():
            c.pop("first_diff", None)
            c.pop("acts", None)
    return "%s/%d/%d" % job, laps


CACHE = os.path.join(OUT, "laps.json.gz")
RES = json.load(gzip.open(CACHE, "rt")) if os.path.exists(CACHE) else {}
jobs = [(c, n, s) for c in CFG for n in NPCS for s in SEEDS if "%s/%d/%d" % (c, n, s) not in RES]
if jobs:
    with ThreadPoolExecutor(max_workers=os.cpu_count() or 4) as ex:
        RES.update(ex.map(run, jobs))
    json.dump(RES, gzip.open(CACHE, "wt"))


def laps_of(cfg, n, s):
    return RES["%s/%d/%d" % (cfg, n, s)]


def tsum(cfg, n, s, tempers, field, lo=1, hi=LAPS):
    """sum of a field over the given temperaments and laps lo..hi (1-based)"""
    tot = 0
    for lap in laps_of(cfg, n, s)[lo - 1:hi]:
        for t in tempers:
            v = lap["tempers"].get(t)
            if v:
                tot += v[field]
    return tot


def wsum(cfg, n, s, tempers, field, weight, lo=1, hi=LAPS):
    tot = 0
    for lap in laps_of(cfg, n, s)[lo - 1:hi]:
        for t in tempers:
            v = lap["tempers"].get(t)
            if v:
                tot += v[field] * v[weight]
    return tot


RATIO = {  # metric -> (numerator field, denominator field)
    "alive": ("alive", "n"), "cells": ("cells", "n"), "food": ("food", "n"),
    "same_act": ("same_act", "ticks"), "same_cell": ("same_cell", "ticks"), "dist": ("dist", "both_alive"),
    "keep": ("keep_fires", "n"), "seek": ("seek_fires", "n"), "switches": ("switches", "n"),
    "switchers": ("switchers", "n"), "same_day": ("same_day", "n"),
}
MEAN = {"fit": ("fit_mean", "n"), "surprise": ("surprise", "thinks"), "familiar": ("familiar", "thinks"), "drive": ("drive", "n")}


def metric(cfg, n, s, tempers, m, lo=1, hi=LAPS):
    if isinstance(tempers, str):
        tempers = TEMPERS if tempers == "all" else [tempers]
    if m in RATIO:
        a, b = RATIO[m]
        den = tsum(cfg, n, s, tempers, b, lo, hi)
        return tsum(cfg, n, s, tempers, a, lo, hi) / den if den else float("nan")
    f, w = MEAN[m]
    den = tsum(cfg, n, s, tempers, w, lo, hi)
    return wsum(cfg, n, s, tempers, f, w, lo, hi) / den if den else float("nan")


def seeds(cfg, n, tempers, m, lo=1, hi=LAPS):
    return [metric(cfg, n, s, tempers, m, lo, hi) for s in SEEDS]


def clean(xs):
    return [x for x in xs if x == x]


def mean(xs):
    xs = clean(xs)
    return statistics.mean(xs) if xs else float("nan")


def fmt(x, m):
    if x != x:
        return "n/a"
    if m in ("alive", "same_act", "same_cell", "switchers", "same_day"):
        return "%.1f%%" % (100 * x)
    if m in ("fit", "drive"):
        return "%.0f" % x
    return "%.2f" % x


def sfmt(x, m):
    if x != x:
        return "n/a"
    if m in ("alive", "same_act", "same_cell", "switchers", "same_day"):
        return "%+.1f pt" % (100 * x)
    if m in ("fit", "drive"):
        return "%+.0f" % x
    return "%+.2f" % x


def versus(a, b, m):
    """a and b: per-seed values. 'mean a | mean b | mean diff (min..max; seeds up/down)'"""
    d = clean([x - y for x, y in zip(a, b)])
    if not d:
        return [fmt(mean(a), m), fmt(mean(b), m), "n/a"]
    up, down = sum(x > 0 for x in d), sum(x < 0 for x in d)
    return [fmt(mean(a), m), fmt(mean(b), m),
            "%s (%s..%s; %d up, %d down of %d)" % (sfmt(statistics.mean(d), m), sfmt(min(d), m), sfmt(max(d), m), up, down, len(d))]


def row(*cells):
    print("| " + " | ".join(str(c) for c in cells) + " |")


def head(*cells):
    print()
    row(*cells)
    row(*["---"] * len(cells))


def pct(a, b):
    return "%d/%d (%d%%)" % (a, b, round(100 * a / b)) if b else "0/0"


def pooled_at(cfg, n, tempers, field, lap):
    a = sum(tsum(cfg, n, s, tempers, field, lap, lap) for s in SEEDS)
    b = sum(tsum(cfg, n, s, tempers, "n", lap, lap) for s in SEEDS)
    return a, b


def first_lap(cfg, n, s, tempers, field):
    for lap in laps_of(cfg, n, s):
        if any(lap["tempers"].get(t, {}).get(field, 0) > 0 for t in tempers):
            return lap["lap"]
    return None


def firsts(cfg, n, tempers, field):
    return " ".join(str(first_lap(cfg, n, s, tempers, field) or "-") for s in SEEDS)


def digest_same(cfg, n):
    return sum(lap["digest"] == laps_of(cfg, n, s)[0]["digest"] for s in SEEDS for lap in laps_of(cfg, n, s)[1:])


print("Commands: `sandbox --npcs N --seed S --ticks %d --loop %d --loop-start %d --chronicle F` plus:\n" % (T0 + LAPS * L, L, T0))
for c in CFG:
    print("    %-16s %s" % (c, " ".join(CFG[c])))

# ---------------------------------------------------------------- A
print("\n### A. Stable loop, everybody remembers\n")
print("Laps 2-30 whose digest equals lap 1 (5 seeds x 29 laps), and the first lap in which a reflex fires / the digest changes, per seed:")
head("npcs", "run", "laps 2-30 identical to lap 1", "first lap with a reflex (seeds 1..5)", "first lap whose digest differs (seeds 1..5)")
for n in NPCS:
    for cfg in ["A-off", "A-on"] + ["A-" + t for t in TEMPERS] + ["A-keeper-low0"]:
        diff = []
        for s in SEEDS:
            ls = laps_of(cfg, n, s)
            d = [lap["lap"] for lap in ls if lap["digest"] != ls[0]["digest"]]
            diff.append(str(d[0]) if d else "-")
        row(n, cfg, pct(digest_same(cfg, n), 5 * (LAPS - 1)), firsts(cfg, n, TEMPERS, "fired"), " ".join(diff))

print("\nMixed population with reflexes (A-on), by temperament. 'acted' = own reflex overrode a move; 'differs' = action sequence differs from lap 1 (own reflex or a changed world). Cumulative over laps, pooled over 5 seeds. Without reflexes (A-off) every cell is 0.")
head("npcs", "temperament", "persons", "first lap acted (seeds 1..5)", "first seek reflex", "first keep reflex",
     "acted by lap 3", "5", "10", "30", "differs by lap 3", "5", "10", "30")
for n in NPCS:
    for t in TEMPERS:
        row(n, t, pooled_at("A-on", n, [t], "n", 1)[0], firsts("A-on", n, [t], "fired"),
            firsts("A-on", n, [t], "seek_fires"), firsts("A-on", n, [t], "keep_fires"),
            *[pct(*pooled_at("A-on", n, [t], "ever_fired", k)) for k in (3, 5, 10, 30)],
            *[pct(*pooled_at("A-on", n, [t], "ever_diff", k)) for k in (3, 5, 10, 30)])

print("\nWho breaks it: in the first lap whose digest differs, the earliest tick with a reflex, per temperament (A-on; '-' = none in that lap).")
head("npcs", "seed", "lap", "plain", "keeper", "seeker", "both")
for n in NPCS:
    for s in SEEDS:
        ls = laps_of("A-on", n, s)
        d = [lap for lap in ls if lap["digest"] != ls[0]["digest"]]
        if d:
            row(n, s, d[0]["lap"], *[(lambda v: "-" if v is None or v["first_fire"] < 0 else "tick %d (%d persons)" % (v["first_fire"], v["fired"]))(d[0]["tempers"].get(t)) for t in TEMPERS])
        else:
            row(n, s, "-", "", "", "", "")

print("\nHow much: reflex ticks per person per lap and closeness to lap 1, laps 3-30, A-on (mean of 5 seeds).")
head("npcs", "temperament", "keep ticks", "seek ticks", "switches per person per lap", "same action as lap 1", "same cell", "distance to lap-1 cell", "fitness per lap: on", "off", "on - off")
for n in NPCS:
    for t in TEMPERS:
        row(n, t, *[fmt(mean(seeds("A-on", n, t, m, 3)), m) for m in ("keep", "seek", "switches", "same_act", "same_cell", "dist")],
            *versus(seeds("A-on", n, t, "fit", 3), seeds("A-off", n, t, "fit", 3), "fit"))

# ---------------------------------------------------------------- B
print("\n### B. Disturbed loop (half developers, half rememberers with temperaments)\n")
print("Laps 2-30. 'on' = reflexes on, 'off' = the same persons, seeds and castes with reflexes off. Share of person-ticks (alive in the lap or in lap 1) with the lap-1 action / in the lap-1 cell; distance in cells where alive in both.")
for m, title in (("same_cell", "same cell as lap 1"), ("dist", "distance to the lap-1 cell"), ("same_act", "same action as lap 1"),
                 ("same_day", "persons whose whole day equals lap 1"), ("fit", "fitness gained per lap"), ("alive", "alive at the end of the lap"),
                 ("food", "food eaten per lap"), ("cells", "cells visited per lap")):
    head("npcs", "who", title + ": on", "off", "on - off (per-seed min..max; seeds)")
    for n in NPCS:
        for t in TEMPERS:
            row(n, t + " (mix)", *versus(seeds("B-on", n, t, m, 2), seeds("B-off", n, t, m, 2), m))
        for t in ("keeper", "seeker"):
            row(n, "all " + t + "s (pure)", *versus(seeds("B-" + t, n, "all", m, 2), seeds("B-off", n, "all", m, 2), m))
print("\nKeepers against plain rememberers inside the same runs (B-on), laps 2-30:")
head("npcs", "measure", "keeper", "plain", "keeper - plain", "the same difference with reflexes off (B-off)")
for n in NPCS:
    for m in ("same_cell", "dist", "same_act", "fit", "alive"):
        row(n, m, *versus(seeds("B-on", n, "keeper", m, 2), seeds("B-on", n, "plain", m, 2), m),
            versus(seeds("B-off", n, "keeper", m, 2), seeds("B-off", n, "plain", m, 2), m)[2])
print("\nReflex ticks per person per lap (B-on, laps 2-30) and the developers beside them:")
head("npcs", "temperament", "keep ticks", "seek ticks", "switches", "mean surprise: on", "off", "mean familiarity: on", "off")
for n in NPCS:
    for t in TEMPERS:
        row(n, t, *[fmt(mean(seeds("B-on", n, t, m, 2)), m) for m in ("keep", "seek", "switches")],
            fmt(mean(seeds("B-on", n, t, "surprise", 2)), "surprise"), fmt(mean(seeds("B-off", n, t, "surprise", 2)), "surprise"),
            fmt(mean(seeds("B-on", n, t, "familiar", 2)), "familiar"), fmt(mean(seeds("B-off", n, t, "familiar", 2)), "familiar"))


def caste_fit(cfg, n, s, caste, lo, hi):
    return statistics.mean(lap["castes"][caste]["fit_mean"] for lap in laps_of(cfg, n, s)[lo - 1:hi])


head("npcs", "developers' fitness per lap, laps 21-30: rememberers with reflexes", "without", "difference")
for n in NPCS:
    row(n, *versus([caste_fit("B-on", n, s, "developer", 21, 30) for s in SEEDS], [caste_fit("B-off", n, s, "developer", 21, 30) for s in SEEDS], "fit"))

# ---------------------------------------------------------------- C
print("\n### C. Ordinary world (no reset; the dead get a new body every 200 ticks; brains frozen)\n")
for m, title, lo in (("fit", "fitness gained per period", 1), ("alive", "alive at the end of the period", 1),
                     ("food", "food eaten per period", 1), ("cells", "cells visited per period", 1)):
    print("\n%s, periods %d-30:" % (title, lo))
    head("world", "npcs", "temperament", "reflexes on", "off (same persons)", "on - off (per-seed min..max; seeds)")
    for e in ENVS:
        for n in NPCS:
            for t in TEMPERS:
                row(ENVNAME[e], n, t, *versus(seeds("C%s-on" % e, n, t, m, lo), seeds("C%s-off" % e, n, t, m, lo), m))
print("\nReflex ticks per person per period, switches between the two reflexes, and persons with at least one switch in a period (mixed population, reflexes on, periods 1-30):")
head("world", "npcs", "temperament", "keep ticks", "seek ticks", "switches per person per period", "persons switching in a period", "mean surprise", "mean familiarity")
for e in ENVS:
    for n in NPCS:
        for t in TEMPERS:
            row(ENVNAME[e], n, t, *[fmt(mean(seeds("C%s-on" % e, n, t, m)), m) for m in ("keep", "seek", "switches", "switchers", "surprise", "familiar")])

print("\nMixed population against four pure populations, whole population, periods 1-30 (mean of 5 seeds; in brackets the difference to the same world with reflexes off: mean; seeds up/down).")
pops = ["on"] + TEMPERS


def popcell(pre, e, n, p, m):
    a, b = seeds("%s%s-%s" % (pre, e, p), n, "all", m), seeds("C%s-off" % e, n, "all", m)
    d = [x - y for x, y in zip(a, b)]
    return "%s (%s; %d/%d)" % (fmt(mean(a), m), sfmt(statistics.mean(d), m), sum(x > 0 for x in d), sum(x < 0 for x in d))


def poptable(pre):
    for m, title in (("fit", "fitness gained per person per period"), ("alive", "alive at the end of the period"), ("food", "food eaten per person per period")):
        print("\n%s:" % title)
        head("npcs", "population", *[ENVNAME[e] for e in ENVS], "worst of the three", "worst of anywhere / moving", "reflexes off: " + " / ".join(ENVS))
        for n in NPCS:
            for p in pops:
                vals = {e: mean(seeds("%s%s-%s" % (pre, e, p), n, "all", m)) for e in ENVS}
                row(n, "mix" if p == "on" else "all " + p, *[popcell(pre, e, n, p, m) for e in ENVS], fmt(min(vals.values()), m),
                    fmt(min(vals["u"], vals["m"]), m), " / ".join(fmt(mean(seeds("C%s-off" % e, n, "all", m)), m) for e in ENVS))
        print("\nPer seed: in how many of the 5 seeds each population has the best worst-case over the three worlds (%s):" % title)
        head("npcs", *["mix" if p == "on" else "all " + p for p in pops], "reflexes off")
        for n in NPCS:
            wins = {p: 0 for p in pops + ["off"]}
            for s in SEEDS:
                worst = {p: min(metric("%s%s-%s" % (pre, e, p), n, s, "all", m) for e in ENVS) for p in pops}
                worst["off"] = min(metric("C%s-off" % e, n, s, "all", m) for e in ENVS)
                wins[max(worst, key=worst.get)] += 1
            row(n, *[wins[p] for p in pops], wins["off"])


poptable("C")

print("\nWith evolution (everybody remembers and develops, GA on all every 200 ticks, no reset): fitness gained per period by temperament, periods 11-30.")
head("world", "npcs", "temperament", "reflexes on", "off", "on - off")
for e in ENVS:
    for n in NPCS:
        for t in TEMPERS:
            row(ENVNAME[e], n, t, *versus(seeds("G%s-on" % e, n, t, "fit", 11), seeds("G%s-off" % e, n, t, "fit", 11), "fit"))

# ---------------------------------------------------------------- P
print("\n### P. Ordinary world again, with familiarity of place (--temper-place)\n")
print("Why: mean familiarity per tick lived in the ordinary world (food anywhere, reflexes off, all temperaments, periods 11-30), for the habit-trace signal with a wider match and for familiarity of place:")
head("npcs", "habit trace, same cell (as specified)", "within 3 cells", "within 8 cells", "any cell (actions and facts only)", "familiarity of place", "for comparison: stable loop A-off, laps 11-30")
for n in NPCS:
    row(n, *["%.1f" % mean(seeds(c, n, "all", "familiar", 11)) for c in ("Cu-off", "N-near3", "N-near8", "N-near100", "N-place", "A-off")])
print("\nSame runs as C but with --temper-place; 'off' is C's reflexes-off run (the same persons).")
for m, title in (("fit", "fitness gained per period"), ("alive", "alive at the end of the period"), ("food", "food eaten per period"), ("cells", "cells visited per period")):
    print("\n%s, periods 1-30:" % title)
    head("world", "npcs", "temperament", "reflexes on, place", "off (same persons)", "on - off (per-seed min..max; seeds)")
    for e in ENVS:
        for n in NPCS:
            for t in TEMPERS:
                row(ENVNAME[e], n, t, *versus(seeds("P%s-on" % e, n, t, m), seeds("C%s-off" % e, n, t, m), m))
print("\nReflex ticks per person per period and switches (mixed population, --temper-place):")
head("world", "npcs", "temperament", "keep ticks", "seek ticks", "switches per person per period", "persons switching in a period", "mean surprise", "mean familiarity of place")
for e in ENVS:
    for n in NPCS:
        for t in TEMPERS:
            row(ENVNAME[e], n, t, *[fmt(mean(seeds("P%s-on" % e, n, t, m)), m) for m in ("keep", "seek", "switches", "switchers", "surprise", "familiar")])
print("\nMixed population against four pure populations, --temper-place:")
poptable("P")

# ---------------------------------------------------------------- D
print("\n### D. Noticing the loop (half rememberers with temperaments, half loopers)\n")
for world, pre in (("plain", "D"), ("theft", "Dt")):
    head("world", "npcs", "temperament", "run", "persons", "saw an event, mean per lap", "facts in memory at lap 30",
         "phase detector: first lap (seeds)", "noticed by lap 3", "5", "10", "30", "plain detector by lap 30")
    for n in NPCS:
        for t in TEMPERS + ["all"]:
            ts = TEMPERS if t == "all" else [t]
            for cfg in (pre + "-off", pre + "-on"):
                nn = pooled_at(cfg, n, ts, "n", 1)[0]
                saw = sum(tsum(cfg, n, s, ts, "saw_event") for s in SEEDS) / (LAPS * nn) if nn else 0
                facts = sum(wsum(cfg, n, s, ts, "facts", "n", 30, 30) for s in SEEDS) / nn if nn else 0
                row(world, n, t, cfg.split("-")[1], nn, "%.0f%%" % (100 * saw), "%.2f" % facts, firsts(cfg, n, ts, "noticed_phase"),
                    *[pct(*pooled_at(cfg, n, ts, "noticed_phase", k)) for k in (3, 5, 10, 30)], pct(*pooled_at(cfg, n, ts, "noticed_plain", 30)))
print("\nNoticing in the all-rememberer loop of A (phase detector, pooled over temperaments):")
head("npcs", "run", "persons", "noticed by lap 3", "5", "10", "30")
for n in NPCS:
    for cfg in ("A-off", "A-on"):
        row(n, cfg, pooled_at(cfg, n, TEMPERS, "n", 1)[0], *[pct(*pooled_at(cfg, n, TEMPERS, "noticed_phase", k)) for k in (3, 5, 10, 30)])

# ---------------------------------------------------------------- sweep
print("\n### Sensitivity: one sweep of the thresholds (mixed population, reflexes on)\n")
print("Each row is the same four experiments with one setting changed. 'A' = stable loop; 'B' = disturbed loop, keepers; 'C' = ordinary world, fitness on - off by temperament (mean of 5 seeds; seeds up/down).")


def sw(name, k):
    return ("%s-on" % name) if k == "t40" else "S-%s-%s" % (name, k)


def short(a, b, m):
    d = [x - y for x, y in zip(a, b)]
    d = clean(d)
    return "%s (%d/%d)" % (sfmt(statistics.mean(d), m), sum(x > 0 for x in d), sum(x < 0 for x in d)) if d else "n/a"


head("setting", "npcs", "A: first lap with a reflex (seeds)", "A: differs from lap 1 by lap 5", "A: identical laps of 145",
     "B: keepers' same-cell share, on - off", "B: keepers' distance, on - off", "B: keepers' fitness, on - off",
     "C anywhere: plain", "keeper", "seeker", "both", "C moving: plain", "keeper", "seeker", "both")
for k in SWEEP:
    for n in NPCS:
        a, b, cu, cm = sw("A", k), sw("B", k), sw("Cu", k), sw("Cm", k)
        row(SWEEPNAME[k], n, firsts(a, n, TEMPERS, "fired"), pct(*pooled_at(a, n, TEMPERS, "ever_diff", 5)), digest_same(a, n),
            *[short(seeds(b, n, "keeper", m, 2), seeds("B-off", n, "keeper", m, 2), m) for m in ("same_cell", "dist", "fit")],
            *[short(seeds(cu, n, t, "fit"), seeds("Cu-off", n, t, "fit"), "fit") for t in TEMPERS],
            *[short(seeds(cm, n, t, "fit"), seeds("Cm-off", n, t, "fit"), "fit") for t in TEMPERS])

# ---------------------------------------------------------------- E
print("\n### E. Sensors and inner reward (half 'both' caste = remember + develop, with temperaments; half loopers)\n")
print("fitness = fitness gained per lap, without the drive term. Laps 21-30 unless stated.")
head("npcs", "run", "genomes reading sensor 31 or 32: lap 1 -> lap 30 (sum of 5 seeds)", "fitness, all", "keepers+both: mean surprise laps 2-5 -> 21-30",
     "seekers+both: mean familiarity laps 2-5 -> 21-30", "drive term laps 21-30", "laps 2-30 whose digest differs from E-off")
for n in NPCS:
    for cfg in ("E-off", "E-reward", "E-reflex", "E-both"):
        r1 = sum(tsum(cfg, n, s, TEMPERS, "reads_31_32", 1, 1) for s in SEEDS)
        r30 = sum(tsum(cfg, n, s, TEMPERS, "reads_31_32", 30, 30) for s in SEEDS)
        diff = sum(x["digest"] != y["digest"] for s in SEEDS for x, y in zip(laps_of(cfg, n, s)[1:], laps_of("E-off", n, s)[1:]))
        row(n, cfg, "%d -> %d of %d" % (r1, r30, pooled_at(cfg, n, TEMPERS, "n", 1)[0]),
            fmt(mean(seeds(cfg, n, "all", "fit", 21)), "fit"),
            "%.1f -> %.1f" % (mean(seeds(cfg, n, ["keeper", "both"], "surprise", 2, 5)), mean(seeds(cfg, n, ["keeper", "both"], "surprise", 21))),
            "%.1f -> %.1f" % (mean(seeds(cfg, n, ["seeker", "both"], "familiar", 2, 5)), mean(seeds(cfg, n, ["seeker", "both"], "familiar", 21))),
            fmt(mean(seeds(cfg, n, "all", "drive", 21)), "drive"), pct(diff, 5 * (LAPS - 1)))
head("npcs", "measure (laps 21-30)", "with reward", "without", "reward - no reward")
for n in NPCS:
    for m, ts, name in (("fit", "all", "fitness, all"), ("surprise", ["keeper", "both"], "surprise of keepers+both"),
                        ("familiar", ["seeker", "both"], "familiarity of seekers+both")):
        row(n, name + ", reflexes off", *versus(seeds("E-reward", n, ts, m, 21), seeds("E-off", n, ts, m, 21), m))
        row(n, name + ", reflexes on", *versus(seeds("E-both", n, ts, m, 21), seeds("E-reflex", n, ts, m, 21), m))
