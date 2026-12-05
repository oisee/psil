#!/usr/bin/env python3
"""Measure the time loop (reports/2026-12-05-018-time-loop.md).

Usage:  go build -o /tmp/sandbox ./cmd/sandbox
        python3 tools/loop_measure.py /tmp/sandbox [outdir]

Runs npcs 32/128 x seeds 1..5 x L 200/1000 x 30 laps for every caste mix
below and prints markdown tables. Every number comes from the "lap" lines
of the chronicles. The snapshot is taken at tick 1001, right after a GA and
refill round, so the looped population is npcs/2.
"""
import json, os, statistics, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

BIN = sys.argv[1]
OUT = sys.argv[2] if len(sys.argv) > 2 else tempfile.mkdtemp(prefix="loop-")
os.makedirs(OUT, exist_ok=True)
NPCS, SEEDS, LS, LAPS, T0 = [32, 128], [1, 2, 3, 4, 5], [200, 1000], 30, 1001
R, D, B, NR, TH = "--loop-remember", "--loop-develop", "--loop-both", "--loop-noreset", "--theft"
W0 = ["--loop-window", "0"]
CFG = {
    "A": [],
    "B": [D, "0.5"],
    "B-ctl": [D, "0.5", NR],
    "C": [R, "0.5"],
    "C-frozen": [R, "0.5", NR],
    "C-frozen-w0": [R, "0.5", NR] + W0,
    "C-ga": [B, "1", NR],
    "C-ga-w0": [B, "1", NR] + W0,
    "Ct": [R, "0.5", TH],
    "Ct-frozen": [R, "0.5", NR, TH],
    "Ct-frozen-w0": [R, "0.5", NR, TH] + W0,
    "Ct-ga": [B, "1", NR, TH],
    "Ct-ga-w0": [B, "1", NR, TH] + W0,
    "M": [R, "0.25", D, "0.5"],
    "M-w0": [R, "0.25", D, "0.5"] + W0,
    "D0": [B, "0.5"],
    "D1": [B, "0.5", "--loop-dejavu"],
    "Dt0": [B, "0.5", TH],
    "Dt1": [B, "0.5", TH, "--loop-dejavu"],
}


def run(job):
    cfg, n, L, seed = job
    path = os.path.join(OUT, "%s_%d_%d_%d.jsonl" % (cfg, n, L, seed))
    cmd = [BIN, "--npcs", str(n), "--seed", str(seed), "--ticks", str(T0 + LAPS * L), "--loop", str(L),
           "--loop-start", str(T0), "--chronicle", path] + CFG[cfg]
    subprocess.run(cmd, capture_output=True, check=True)
    laps = [json.loads(l) for l in open(path) if l.startswith('{"t":"lap"')]
    assert len(laps) == LAPS, (job, len(laps))
    return job, laps


jobs = [(c, n, L, s) for c in CFG for n in NPCS for L in LS for s in SEEDS]
with ThreadPoolExecutor(max_workers=os.cpu_count() or 4) as ex:
    RES = dict(ex.map(run, jobs))


def runs(cfg, n, L):
    return [RES[(cfg, n, L, s)] for s in SEEDS]


def pct(a, b):
    return "%d/%d (%d%%)" % (a, b, round(100 * a / b)) if b else "0/0 (n/a)"


def pooled(cfg, n, L, caste, field, lap, of="n"):
    """sum over seeds of a field and of its denominator at a lap (1-based)"""
    a = b = 0
    for laps in runs(cfg, n, L):
        c = laps[lap - 1]["castes"].get(caste)
        if c:
            a += c[field]
            b += c[of]
    return a, b


def series(cfg, n, L, caste, field):
    """per lap, the mean over seeds"""
    return [statistics.mean(laps[k]["castes"][caste].get(field, 0) for laps in runs(cfg, n, L)) for k in range(LAPS)]


def slope(ys):
    xs = range(1, len(ys) + 1)
    mx, my = statistics.mean(xs), statistics.mean(ys)
    return sum((x - mx) * (y - my) for x, y in zip(xs, ys)) / sum((x - mx) ** 2 for x in xs)


def seed_slopes(cfg, n, L, caste, field):
    return [slope([lap["castes"][caste].get(field, 0) for lap in laps]) for laps in runs(cfg, n, L)]


def row(*cells):
    print("| " + " | ".join(str(c) for c in cells) + " |")


def head(*cells):
    row(*cells)
    row(*["---"] * len(cells))


print("### A. All loopers\n")
head("npcs", "L", "persons (5 seeds)", "laps 2-30 identical to lap 1 (digest)", "looper-days identical to lap 1", "alive at lap end")
for n in NPCS:
    for L in LS:
        same = sum(lap["digest"] == laps[0]["digest"] for laps in runs("A", n, L) for lap in laps[1:])
        days = [pooled("A", n, L, "looper", "same_day", k) for k in range(2, LAPS + 1)]
        row(n, L, pooled("A", n, L, "looper", "n", 1)[0], pct(same, 5 * (LAPS - 1)),
            pct(sum(a for a, _ in days), sum(b for _, b in days)), pct(*pooled("A", n, L, "looper", "alive", 1)))

print("\n### B1. Loopers next to developers: who still lives the lap-1 day\n")
head("npcs", "L", "loopers", "lap 2", "lap 5", "lap 10", "lap 30",
     "first differing tick at lap 2: min / median / max", "laps 2-30 (of 145) whose digest equals lap 1")
for n in NPCS:
    for L in LS:
        fd = sorted(t for laps in runs("B", n, L) for t in laps[1]["castes"]["looper"].get("first_diff", []))
        same = sum(lap["digest"] == laps[0]["digest"] for laps in runs("B", n, L) for lap in laps[1:])
        row(n, L, pooled("B", n, L, "looper", "n", 1)[0],
            *[pct(*pooled("B", n, L, "looper", "same_day", k)) for k in (2, 5, 10, 30)],
            "%d / %d / %d" % (fd[0], statistics.median(fd), fd[-1]) if fd else "n/a", same)

print("\n### B2. Fitness gained per lap (mean over persons, then over 5 seeds)\n")
head("npcs", "L", "who", "lap 1", "laps 2-5", "laps 6-10", "laps 11-20", "laps 21-30",
     "slope per lap, laps 1-30 (per seed: min..max, seeds > 0)")


def fitrow(n, L, who, cfg, caste, field):
    ys = series(cfg, n, L, caste, field)
    ss = seed_slopes(cfg, n, L, caste, field)
    seg = lambda a, b: "%.0f" % statistics.mean(ys[a - 1:b])
    row(n, L, who, "%.0f" % ys[0], seg(2, 5), seg(6, 10), seg(11, 20), seg(21, 30),
        "%+.2f (%+.2f..%+.2f, %d/5)" % (slope(ys), min(ss), max(ss), sum(x > 0 for x in ss)))


for n in NPCS:
    for L in LS:
        fitrow(n, L, "developers, loop: mean", "B", "developer", "fit_mean")
        fitrow(n, L, "developers, loop: best", "B", "developer", "fit_best")
        fitrow(n, L, "developers, no reset: mean", "B-ctl", "developer", "fit_mean")
        fitrow(n, L, "developers, no reset: best", "B-ctl", "developer", "fit_best")
        fitrow(n, L, "loopers beside developers, loop: mean", "B", "looper", "fit_mean")
        fitrow(n, L, "loopers beside developers, no reset: mean", "B-ctl", "looper", "fit_mean")
        fitrow(n, L, "all-looper world: mean", "A", "looper", "fit_mean")

print("\n### B3. Developers: turnover and survival\n")
head("npcs", "L", "run", "genomes rewritten per lap", "distinct genomes lap 1 -> lap 30", "alive at lap end: lap 1", "laps 21-30")
for n in NPCS:
    for L in LS:
        for cfg in ("B", "B-ctl"):
            rw = statistics.mean(series(cfg, n, L, "developer", "rewritten"))
            g = series(cfg, n, L, "developer", "genomes")
            al = series(cfg, n, L, "developer", "alive")
            nn = series(cfg, n, L, "developer", "n")[0]
            row(n, L, "loop" if cfg == "B" else "no reset", "%.1f of %.1f" % (rw, nn), "%.1f -> %.1f" % (g[0], g[-1]),
                "%.0f%%" % (100 * al[0] / nn), "%.0f%%" % (100 * statistics.mean(al[20:]) / nn))


def first_notice(cfg, n, L, caste, field):
    out = []
    for laps in runs(cfg, n, L):
        ks = [lap["lap"] for lap in laps if lap["castes"][caste][field] > 0]
        out.append(str(ks[0]) if ks else "-")
    return " ".join(out)


print("\n### C1. Rememberers in a loop (half rememberers, half loopers)\n")
head("world", "npcs", "L", "rememberers", "days identical to lap 1, laps 2-30", "laps 2-30 with the lap-1 digest",
     "saw an event in the lap", "detector", "first lap somebody notices (per seed)",
     "noticed by lap 2", "lap 3", "lap 5", "lap 10", "lap 30", "loopers noticing by lap 30")
for world, cfg in (("plain", "C"), ("theft", "Ct")):
    for n in NPCS:
        for L in LS:
            days = [pooled(cfg, n, L, "rememberer", "same_day", k) for k in range(2, LAPS + 1)]
            same = sum(lap["digest"] == laps[0]["digest"] for laps in runs(cfg, n, L) for lap in laps[1:])
            for det in ("noticed_plain", "noticed_phase"):
                row(world, n, L, pooled(cfg, n, L, "rememberer", "n", 1)[0],
                    pct(sum(a for a, _ in days), sum(b for _, b in days)), pct(same, 5 * (LAPS - 1)),
                    pct(*pooled(cfg, n, L, "rememberer", "saw_event", 30)),
                    det[8:], first_notice(cfg, n, L, "rememberer", det),
                    *[pct(*pooled(cfg, n, L, "rememberer", det, k)) for k in (2, 3, 5, 10, 30)],
                    pct(*pooled(cfg, n, L, "looper", det, 30)))

print("\n### C2. The same detectors where there is no loop (false positives)\n")
head("world", "control", "window", "npcs", "L", "persons", "detector", "by period 3", "5", "10", "30")
for world, pre in (("plain", "C"), ("theft", "Ct")):
    for ctl, caste, name in (("frozen", "rememberer", "same brains, no GA"), ("ga", "both", "GA on everybody every L")):
        for w in (2, 0):
            cfg = "%s-%s%s" % (pre, ctl, "" if w == 2 else "-w0")
            for n in NPCS:
                for L in LS:
                    for det in ("noticed_plain", "noticed_phase"):
                        row(world, name, w, n, L, pooled(cfg, n, L, caste, "n", 1)[0], det[8:],
                            *[pct(*pooled(cfg, n, L, caste, det, k)) for k in (3, 5, 10, 30)])

print("\n### C3. Rememberers when the loop does not replay exactly (1/4 rememberers, 1/2 developers, 1/4 loopers)\n")
head("window", "npcs", "L", "rememberers", "days identical to lap 1 at lap 30", "saw an event in lap 30", "detector",
     "noticed by lap 3", "5", "10", "30")
for w, cfg in ((2, "M"), (0, "M-w0")):
    for n in NPCS:
        for L in LS:
            for det in ("noticed_plain", "noticed_phase"):
                row(w, n, L, pooled(cfg, n, L, "rememberer", "n", 1)[0],
                    pct(*pooled(cfg, n, L, "rememberer", "same_day", 30)),
                    pct(*pooled(cfg, n, L, "rememberer", "saw_event", 30)), det[8:],
                    *[pct(*pooled(cfg, n, L, "rememberer", det, k)) for k in (3, 5, 10, 30)])

print("\n### D. Deja vu sensor (half 'both' = rememberer + developer, half loopers)\n")
head("world", "npcs", "L", "'both' persons per seed", "deja vu thinks per person per lap: lap 2 / laps 21-30",
     "genomes reading sensor 17, lap 1 -> lap 30: with sensor", "without",
     "laps 2-30 whose digest differs from the run without the sensor",
     "fitness gain laps 21-30: with sensor", "without", "slope with (seeds > 0)", "slope without (seeds > 0)")
for world, c0, c1 in (("plain", "D0", "D1"), ("theft", "Dt0", "Dt1")):
    for n in NPCS:
        for L in LS:
            dv, nn = series(c1, n, L, "both", "deja_vu"), series(c1, n, L, "both", "n")[0]
            r1, r0 = series(c1, n, L, "both", "reads_17"), series(c0, n, L, "both", "reads_17")
            diff = sum(a["digest"] != b["digest"] for s in SEEDS
                       for a, b in zip(RES[(c0, n, L, s)][1:], RES[(c1, n, L, s)][1:]))
            f1, f0 = series(c1, n, L, "both", "fit_mean"), series(c0, n, L, "both", "fit_mean")
            s1, s0 = seed_slopes(c1, n, L, "both", "fit_mean"), seed_slopes(c0, n, L, "both", "fit_mean")
            row(world, n, L, "%.0f" % nn, "%.2f / %.2f" % (dv[1] / nn, statistics.mean(dv[20:]) / nn),
                "%.1f -> %.1f" % (r1[0], r1[-1]), "%.1f -> %.1f" % (r0[0], r0[-1]), pct(diff, 5 * (LAPS - 1)),
                "%.0f" % statistics.mean(f1[20:]), "%.0f" % statistics.mean(f0[20:]),
                "%+.2f (%d/5)" % (slope(f1), sum(x > 0 for x in s1)), "%+.2f (%d/5)" % (slope(f0), sum(x > 0 for x in s0)))
