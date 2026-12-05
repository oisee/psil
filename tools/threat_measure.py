#!/usr/bin/env python3
"""Measure the recurring event (reports/2026-12-05-021-loop-recognition.md).

Usage:  go build -o /tmp/sandbox ./cmd/sandbox
        python3 tools/threat_measure.py /tmp/sandbox outdir [jobs]

Runs npcs 16/32/128 x seeds 1..10, L = 200, 30 periods, in two worlds: the
loop (restored every period) and the periodic world (--loop-noreset: nothing
is restored, the dead get a new body every period), for every arm in ARMS.
Every number comes from the "threat" and "forage" parts of the "lap" lines of
the chronicles, which are deleted after parsing; what was parsed is cached in
outdir/threat.json.gz, and a second call with the same outdir only prints.
"""
import gzip, json, os, statistics, subprocess, sys
from concurrent.futures import ThreadPoolExecutor

BIN, OUT = sys.argv[1], sys.argv[2]
JOBS = int(sys.argv[3]) if len(sys.argv) > 3 else 4
os.makedirs(OUT, exist_ok=True)
NPCS, SEEDS, L, LAPS, T0, BURN = [16, 32, 128], list(range(1, 11)), 200, 30, 1001, 5
WORLD = ["--yield-grid", "4", "--yield-rich", "1", "--yield-share", "0.5", "--yield-stay", "1", "--food-sight", "5",
         "--food-ttl", "30", "--forage", "value", "--threat", "40", "--threat-damage", "100"]
WORLDS = {"loop": [], "periodic": ["--loop-noreset"]}
ARMS = {
    "no nest": ["--threat-plan", "ignore", "--threat-no-nest"],
    "ignore": ["--threat-plan", "ignore"],
    "dodge": ["--threat-plan", "dodge"],
    "fix": ["--threat-plan", "fix"],
    "diag": ["--threat-plan", "diag"],
    "flipped": ["--threat-plan", "flipped"],
    "dodge, memory wiped": ["--threat-plan", "dodge", "--threat-amnesia"],
    "dodge, event scrambled": ["--threat-plan", "dodge", "--threat-scramble"],
    "diag, memory wiped": ["--threat-plan", "diag", "--threat-amnesia"],
}
TK = ["nest", "hp", "at_risk", "struck", "known", "dodge", "work", "marks", "reset", "periodic", "undecided", "fixers",
      "new_diag", "wrong_diag"]
FK = ["n", "alive", "food", "steps"]


def run(args):
    npcs, world, arm, seed = args
    path = os.path.join(OUT, f"{npcs}-{world}-{arm.replace(' ', '_').replace(',', '')}-{seed}.jsonl")
    cmd = [BIN, "--npcs", str(npcs), "--seed", str(seed), "--ticks", str(T0 + L * LAPS), "--loop", str(L),
           "--loop-start", str(T0), "--loop-remember", "1", "--chronicle", path] + WORLD + WORLDS[world] + ARMS[arm]
    subprocess.run(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
    laps = []
    with open(path) as f:
        for line in f:
            if '"t":"lap"' in line:
                r = json.loads(line)
                laps.append([int(r["threat"][k]) for k in TK] + [r["forage"][k] for k in FK])
    os.remove(path)
    assert len(laps) == LAPS, (cmd, len(laps))
    return f"{npcs}/{world}/{arm}/{seed}", laps


cache = os.path.join(OUT, "threat.json.gz")
if os.path.exists(cache):
    DATA = json.load(gzip.open(cache, "rt"))
else:
    todo = [(n, w, a, s) for n in NPCS for w in WORLDS for a in ARMS for s in SEEDS]
    with ThreadPoolExecutor(JOBS) as ex:
        DATA = dict(ex.map(run, todo))
    json.dump(DATA, gzip.open(cache, "wt"))
KEYS = TK + FK


def laps(n, w, a, s):
    return DATA[f"{n}/{w}/{a}/{s}"]


def tot(n, w, a, s, key, frm=BURN):
    return sum(x[KEYS.index(key)] for x in laps(n, w, a, s)[frm:])


def last(n, w, a, s, key):
    return laps(n, w, a, s)[-1][KEYS.index(key)]


def first_gone(n, w, a, s):
    for i, x in enumerate(laps(n, w, a, s)):
        if not x[KEYS.index("nest")]:
            return i + 1
    return None


M = {
    "struck, % of the living at the event": (lambda *a: 100 * tot(*a, "struck") / max(1, tot(*a, "at_risk")), "{:.1f}"),
    "periods with the nest standing at the event, of 25": (lambda *a: tot(*a, "nest"), "{:.1f}"),
    "work on the nest, ticks per person per period": (lambda *a: tot(*a, "work") / tot(*a, "n"), "{:.1f}"),
    "keeping out of a patch, ticks per person per period": (lambda *a: tot(*a, "dodge") / tot(*a, "n"), "{:.1f}"),
    "alive when the period ends, %": (lambda *a: 100 * tot(*a, "alive") / tot(*a, "n"), "{:.1f}"),
    "food per person per period": (lambda *a: tot(*a, "food") / tot(*a, "n"), "{:.2f}"),
}


def ms(v, fmt):
    return fmt.format(statistics.mean(v)) + " ± " + fmt.format(statistics.stdev(v))


def table(head, rows):
    print("| " + " | ".join(head) + " |")
    print("| " + " | ".join("---" for _ in head) + " |")
    for r in rows:
        print("| " + " | ".join(str(c) for c in r) + " |")
    print()


persons = {n: laps(n, "loop", "ignore", 1)[0][KEYS.index("n")] for n in NPCS}
print(f"runs: {len(DATA)}; {len(SEEDS)} seeds per cell; periods {BURN + 1}..{LAPS} of {L} ticks unless said otherwise")
print("persons: " + ", ".join(f"npcs {n}: {persons[n]}" for n in NPCS) + "\n")

for name, (fn, fmt) in M.items():
    print(f"### {name} (mean ± sd over {len(SEEDS)} seeds)\n")
    table(["arm"] + [f"{w}, {persons[n]} persons" for n in NPCS for w in WORLDS],
          [[a] + [ms([fn(n, w, a, s) for s in SEEDS], fmt) for n in NPCS for w in WORLDS] for a in ARMS])

print("### paired differences against `dodge` (same seed): mean ± sd (seeds up, down); ** = 9 or 10 of 10 one way\n")
for name in ["struck, % of the living at the event", "alive when the period ends, %", "food per person per period"]:
    fn = M[name][0]
    rows = []
    for a in ["fix", "diag", "flipped", "ignore", "no nest"]:
        row = [f"{a} - dodge"]
        for n in NPCS:
            for w in WORLDS:
                d = [fn(n, w, a, s) - fn(n, w, "dodge", s) for s in SEEDS]
                up, down = sum(x > 1e-12 for x in d), sum(x < -1e-12 for x in d)
                row.append(f"{statistics.mean(d):+.2f} ± {statistics.stdev(d):.2f} ({up}↑ {down}↓)" + (" **" if max(up, down) >= 9 else ""))
        rows.append(row)
    print(f"{name}\n")
    table(["difference"] + [f"{w}, {persons[n]} persons" for n in NPCS for w in WORLDS], rows)

print("### the probe: readings when the run ends, summed over the 10 seeds; wrong readings of all readings taken in the run\n")
rows = []
for a in ["diag", "flipped", "diag, memory wiped"]:
    for n in NPCS:
        for w in WORLDS:
            rs = sum(last(n, w, a, s, "reset") for s in SEEDS)
            pr = sum(last(n, w, a, s, "periodic") for s in SEEDS)
            un = sum(last(n, w, a, s, "undecided") for s in SEEDS)
            kn = sum(last(n, w, a, s, "known") for s in SEEDS)
            fx = sum(last(n, w, a, s, "fixers") for s in SEEDS)
            nd = sum(tot(n, w, a, s, "new_diag", 0) for s in SEEDS)
            wd = sum(tot(n, w, a, s, "wrong_diag", 0) for s in SEEDS)
            mk = sum(tot(n, w, a, s, "marks", 0) for s in SEEDS)
            seeds_wrong = sum(tot(n, w, a, s, "wrong_diag", 0) > 0 for s in SEEDS)
            rows.append([a, w, persons[n], persons[n] * len(SEEDS), kn, mk, rs, pr, un, f"{wd}/{nd}", seeds_wrong, fx])
table(["arm", "world", "persons", "persons x seeds", "know of the event", "marks placed", "read reset", "read periodic",
       "no reading", "wrong readings", "seeds with a wrong reading", "would work on the nest"], rows)

print("### the nest in the periodic world: first period in which it was gone at the event, per seed (- = never)\n")
table(["arm"] + [f"{persons[n]} persons" for n in NPCS],
      [[a] + [" ".join(str(first_gone(n, "periodic", a, s) or "-") for s in SEEDS) for n in NPCS] for a in ["fix", "diag", "flipped", "dodge"]])

print("### struck per period, all persons of all seeds, periods 1..12 (who learns how fast)\n")
table(["arm", "world", "persons"] + [str(i) for i in range(1, 13)],
      [[a, w, persons[n]] + [sum(laps(n, w, a, s)[i][KEYS.index("struck")] for s in SEEDS) for i in range(12)]
       for a in ["ignore", "dodge", "diag", "dodge, memory wiped", "dodge, event scrambled"] for w in WORLDS for n in NPCS])
