#!/usr/bin/env python3
"""Measure prospective memory (reports/2026-12-05-020-prospective-memory.md).

Usage:  go build -o /tmp/sandbox ./cmd/sandbox
        python3 tools/forage_measure.py /tmp/sandbox outdir [jobs]

Runs npcs 16/32/128 x seeds 1..10, L = 200, 30 periods, an ordinary world
(--loop-noreset: nothing is restored, the dead get a new body every period),
for every regime in REGIMES and every controller in ARMS, and prints markdown
tables. Every number comes from the "forage" part of the "lap" lines of the
chronicles. The chronicles are deleted after parsing; what was parsed is
cached in outdir/forage.json.gz, and a second call with the same outdir only
prints.

The `random` arm is run after `value` of the same cell and seed and changes
patch with the probability with which `value` did (movement-matched).
"""
import gzip, json, os, statistics, subprocess, sys
from concurrent.futures import ThreadPoolExecutor

BIN, OUT = sys.argv[1], sys.argv[2]
JOBS = int(sys.argv[3]) if len(sys.argv) > 3 else 4
os.makedirs(OUT, exist_ok=True)
NPCS, SEEDS, L, LAPS, T0, BURN = [16, 32, 128], list(range(1, 11)), 200, 30, 1001, 5
LOCAL = ["--food-sight", "5", "--food-ttl", "30"]
REGIMES = {  # name: (description, flags)
    "iid": ("rich patches redrawn every tick (unpredictable)", ["--yield-block", "1", "--yield-stay", "0"] + LOCAL),
    "s0": ("redrawn every 50 ticks", ["--yield-stay", "0"] + LOCAL),
    "s75": ("stay 0.75 per 50 ticks (mean 200 ticks)", ["--yield-stay", "0.75"] + LOCAL),
    "s95": ("stay 0.95 (mean 1000 ticks)", ["--yield-stay", "0.95"] + LOCAL),
    "s1": ("never change", ["--yield-stay", "1"] + LOCAL),
    "vis": ("stay 0.95, food seen from anywhere", ["--yield-stay", "0.95", "--food-ttl", "30"]),
    "last": ("stay 0.95, food never perishes", ["--yield-stay", "0.95", "--food-sight", "5"]),
    "s75x": ("stay 0.75, blocks in random order (control)", ["--yield-stay", "0.75", "--yield-shuffle"] + LOCAL),
    "s95x": ("stay 0.95, blocks in random order (control)", ["--yield-stay", "0.95", "--yield-shuffle"] + LOCAL),
}
RX = ["--forage", "brain", "--temper-reflex", "--temper-mix"]
ARMS = {
    "brain": ["--forage", "brain"],
    "keeper": RX + ["keeper:1"],
    "seeker": RX + ["seeker:1", "--temper-place"],
    "both": RX + ["both:1", "--temper-place"],
    "home": ["--forage", "home"],
    "jitter": ["--forage", "jitter"],
    "value": ["--forage", "value"],
    "shuffled": ["--forage", "shuffled"],
    "amnesia": ["--forage", "value", "--forage-amnesia"],
    "wsls": ["--forage", "wsls"],
    "random": ["--forage", "random"],  # + --forage-hop from value
}
CONTROL_ARMS = ["value", "random", "wsls"]  # the only arms run in the shuffled-in-time regimes
KEYS = ["n", "alive", "food", "steps", "decisions", "switches", "overrides", "pred", "pred_n", "pred_top", "ticks",
        "rich_ticks", "lost", "spawned"]


def run(npcs, regime, arm, seed, hop=None):
    path = os.path.join(OUT, f"{npcs}-{regime}-{arm}-{seed}.jsonl")
    cmd = [BIN, "--npcs", str(npcs), "--seed", str(seed), "--ticks", str(T0 + L * LAPS), "--loop", str(L),
           "--loop-start", str(T0), "--loop-noreset", "--loop-remember", "1", "--yield-grid", "4",
           "--chronicle", path] + REGIMES[regime][1] + ARMS[arm]
    if hop is not None:
        cmd += ["--forage-hop", f"{hop:.4f}"]
    subprocess.run(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
    laps = []
    with open(path) as f:
        for line in f:
            if '"t":"lap"' in line:
                fl = json.loads(line)["forage"]
                laps.append([fl[k] for k in KEYS])
    os.remove(path)
    assert len(laps) == LAPS, (cmd, len(laps))
    return laps


def cell(args):
    npcs, regime, seed = args
    arms = CONTROL_ARMS if regime.endswith("x") else list(ARMS)
    out = {}
    for arm in arms:
        if arm == "random":
            v = out["value"][BURN:]
            hop = sum(x[KEYS.index("switches")] for x in v) / max(1, sum(x[KEYS.index("decisions")] for x in v))
            out[arm] = run(npcs, regime, arm, seed, hop)
        else:
            out[arm] = run(npcs, regime, arm, seed)
    return f"{npcs}/{regime}/{seed}", out


cache = os.path.join(OUT, "forage.json.gz")
if os.path.exists(cache):
    DATA = json.load(gzip.open(cache, "rt"))
else:
    todo = [(n, r, s) for n in NPCS for r in REGIMES for s in SEEDS]
    with ThreadPoolExecutor(JOBS) as ex:
        DATA = dict(ex.map(cell, todo))
    json.dump(DATA, gzip.open(cache, "wt"))


def tot(npcs, regime, seed, arm, key):
    return sum(x[KEYS.index(key)] for x in DATA[f"{npcs}/{regime}/{seed}"][arm][BURN:])


MEASURES = {  # name: (function of (npcs, regime, seed, arm), format)
    "food": (lambda *a: tot(*a, "food") / tot(*a, "n"), "{:.2f}"),                      # per person per period
    "alive": (lambda *a: 100 * tot(*a, "alive") / tot(*a, "n"), "{:.1f}"),               # % alive when a period ends
    "food/100 steps": (lambda *a: 100 * tot(*a, "food") / max(1, tot(*a, "steps")), "{:.2f}"),
    "steps": (lambda *a: tot(*a, "steps") / tot(*a, "n"), "{:.0f}"),                    # per person per period, the dead included
    "in rich": (lambda *a: 100 * tot(*a, "rich_ticks") / max(1, tot(*a, "ticks")), "{:.0f}"),   # % of person-ticks
    "predict": (lambda *a: tot(*a, "pred_top") / max(1, tot(*a, "pred_n")), "{:.2f}"),   # 1 = chance, 4 = all right
    "lost": (lambda *a: 100 * tot(*a, "lost") / max(1, tot(*a, "spawned")), "{:.0f}"),   # % of food that perished
    "changes": (lambda *a: 100 * tot(*a, "switches") / max(1, tot(*a, "decisions")), "{:.0f}"),
    "override": (lambda *a: 100 * tot(*a, "overrides") / max(1, tot(*a, "ticks")), "{:.0f}"),
}


def per_seed(npcs, regime, arm, m):
    return [MEASURES[m][0](npcs, regime, s, arm) for s in SEEDS]


def ms(v, fmt):
    return fmt.format(statistics.mean(v)) + " ± " + fmt.format(statistics.stdev(v))


def diff(npcs, regime, a, b, m, ra=None):
    """a - b, paired by seed. ra: regime of a if it differs from b's."""
    va, vb = per_seed(npcs, ra or regime, a, m), per_seed(npcs, regime, b, m)
    d = [x - y for x, y in zip(va, vb)]
    up, down = sum(x > 1e-12 for x in d), sum(x < -1e-12 for x in d)
    fmt = MEASURES[m][1]
    mark = " **" if max(up, down) >= 9 else ""
    return f"{statistics.mean(d):+.2f} ± {statistics.stdev(d):.2f} ({up}↑ {down}↓){mark}"


def table(head, rows):
    print("| " + " | ".join(head) + " |")
    print("| " + " | ".join("---" for _ in head) + " |")
    for r in rows:
        print("| " + " | ".join(str(c) for c in r) + " |")
    print()


persons = {n: DATA[f"{n}/s95/1"]["brain"][0][0] for n in NPCS}
print(f"runs: {sum(len(v) for v in DATA.values())}; worlds per cell: {len(SEEDS)} seeds; periods {BURN + 1}..{LAPS} of {L} ticks")
print("persons: " + ", ".join(f"npcs {n}: {persons[n]}" for n in NPCS))
print()

MAIN = ["iid", "s0", "s75", "s95", "s1", "vis", "last"]
for m in ["food", "alive", "food/100 steps", "in rich", "predict", "lost", "steps"]:
    print(f"### {m} (mean ± sd over {len(SEEDS)} seeds)\n")
    for n in NPCS:
        table([f"{persons[n]} persons"] + MAIN,
              [[arm] + [ms(per_seed(n, r, arm, m), MEASURES[m][1]) for r in MAIN] for arm in ARMS])

print("### how often the hand-written controllers change patch, % of decisions; how often home and jitter override, % of ticks\n")
for n in NPCS:
    table([f"{persons[n]} persons"] + MAIN,
          [[arm] + [ms(per_seed(n, r, arm, "changes"), "{:.0f}") for r in MAIN] for arm in ["value", "shuffled", "amnesia", "wsls", "random"]] +
          [[arm] + [ms(per_seed(n, r, arm, "override"), "{:.0f}") for r in MAIN] for arm in ["home", "jitter"]])

PAIRS = [("value", "shuffled"), ("value", "random"), ("value", "wsls"), ("value", "amnesia"), ("wsls", "random"),
         ("value", "brain"), ("keeper", "brain"), ("seeker", "brain"), ("both", "brain"), ("home", "brain"),
         ("jitter", "brain"), ("keeper", "home"), ("keeper", "jitter")]
for m in ["food", "alive", "predict"]:
    print(f"### paired differences, {m}: mean ± sd of the per-seed differences (seeds up, down); ** = 9 or 10 of 10 one way\n")
    for n in NPCS:
        table([f"{persons[n]} persons"] + MAIN, [[f"{a} - {b}"] + [diff(n, r, a, b, m) for r in MAIN] for a, b in PAIRS])

print("### control: the same blocks of the schedule in random order (same seed, same blocks, persistence destroyed)\n")
for m in ["food", "alive", "predict"]:
    for n in NPCS:
        rows = []
        for r in ["s75", "s95"]:
            for arm in CONTROL_ARMS:
                rows.append([f"{r} {arm}", ms(per_seed(n, r, arm, m), MEASURES[m][1]), ms(per_seed(n, r + "x", arm, m), MEASURES[m][1]),
                             diff(n, r + "x", arm, arm, m, ra=r)])
            rows.append([f"{r} value - random", diff(n, r, "value", "random", m), diff(n, r + "x", "value", "random", m), ""])
        table([f"{m}, {persons[n]} persons", "in order", "shuffled in time", "in order - shuffled"], rows)
