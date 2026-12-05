# Phase 21 — Does knowing it is a loop change what a person does? (Go sandbox)

Built on phase 20 (prospective memory). Go only. Branch
`feature/prospective-memory`.

Phase 18 showed that a time loop is *visible* in a rememberer's memory: a
detector run from outside fires. That is evidence for an observer. This
phase asks the next question, with a hand-written controller and no search:
can a person tell a world that is reset from a world in which things merely
recur, by an experiment of its own, and does the answer change what it then
does about a recurring danger — and is it worse off if the answer is taken
away or turned round?

## Short answers

- **Does remembering the event keep a person out of it?** Yes, and the
  controls remove it. Persons that ignore the event are struck in 27-55% of
  their periods; persons that remember it and leave the patch for 12 ticks,
  in 1.0-1.6%, in both worlds and at all three sizes (10 of 10 seeds). With
  the memory wiped every period the numbers are those of `ignore`, to the
  last digit. With the event remembered at the wrong phase and in the wrong
  patch they are those of `ignore` within the spread (26-55%). The stake is
  real at 8 and 16 persons: 23 to 44 points more survivors, 0.7 to 4.9 more
  food per person per period; at 64 persons, where most starve anyway, 3 to
  5 points and no food.
- **Does the probe tell a reset from a recurrence?** In the loop, yes: 0
  wrong of 644 readings (`diag`), 1 of 668 (`flipped`). In the periodic
  world it gives false "reset" readings, more with crowding: 0 of 51, 1 of
  99, 15 of 298 (5%) with `diag` at 8, 16, 64 persons, and 0 of 80, 3 of
  159, 22 of 594 with `flipped`; at 64 persons 9 or 10 of the 10 seeds have
  at least one. Something in the periodic world removes marks. I have not
  traced what.
- **Does the reading change what is done?** Yes — by the hand of whoever
  wrote the controller, so this is a check that the wiring works and not a
  finding: with `diag`, 0 persons work on the nest in the loop, and 51 of
  51, 98 of 99, 283 of 298 of those that know of the event in the periodic
  world. With the memory wiped no reading is ever taken (a reading needs a
  mark from an earlier period) and nobody works.
- **Is a person worse off with the reading turned round?** In the loop,
  yes, in food: `flipped` works on a nest that is back every period (49, 25,
  6 ticks per person per period at 8, 16, 64 persons; the nest stands in 25
  of 25 periods) and eats 4.5 less of 16.1 at 8 persons and 1.1 less of 9.5
  at 16 (10 of 10 seeds), and is struck more often (+1.0 to +3.7 points, 9
  or 10 of 10). It does not die more; at 64 persons it survives better
  (+3.4 points, 9 of 10), as does `fix` (+3.2, 10 of 10) — I did not look
  into why. In the periodic world the wrong reading costs almost nothing:
  `flipped` keeps dodging for good where `diag` removes the nest by period
  3 to 8, and the difference is the last 1-1.6 points of strikes.
- **Is the reading worth having?** Against always fixing, in the loop: yes
  (the food above). Against always dodging: barely. `diag` and plain `dodge`
  differ in the loop in nothing, and in the periodic world by 1.1-1.6 points
  of strikes (9 or 10 of 10), no food, and survival only at 64 persons
  (+1.5 points, 9 of 10). In this world dodging is cheap (2-5 ticks per
  period), so knowing which world it is pays little. The experiment shows
  the chain memory - expectation - probe - choice working end to end and
  failing under each control; it does not show that recognising the loop is
  valuable where a cheap response works in both worlds.

## What was built

| | What | Where |
|---|---|---|
| The event | `--threat 40`: a nest stands in the middle of the one rich patch (half of all new food falls there). At tick 40 of every period, while the nest stands, every person in that patch is struck: with `--threat-damage 100`, killed. | `pkg/sandbox/threat.go` (`Loop.strike`) |
| Two worlds | **loop**: the world is restored every 200 ticks (phase 18); the nest is back, whatever was done to it; the dead are back. **periodic**: `--loop-noreset`, nothing is restored; the dead get a new body when the period ends; work done on the nest stays done. In both, the event comes at the same tick of every period. | `Loop.restore`, `Loop.revive` |
| Knowing of it | A person learns of the event (its phase and patch) by being struck or by standing within sight (5 cells) of somebody who is. What it knows is the person's, and survives death and reset. | `Forager.learnThreat` |
| dodge | A person that knows of the event is out of the remembered patch from 12 ticks before the remembered phase until the phase. Works in both worlds; has to be done every period. | `Scheduler.threatMove` |
| fix | A well-fed person (energy 80 or more) that knows of the event walks to the nest and works on it: one unit per tick while standing next to it, 400 units remove it. At most 4 persons can stand next to it, so it cannot be removed in the 40 ticks before the event: in the loop the work is done again every period and prevents nothing; in the periodic world it ends the event for good. Fixers dodge as well, while they believe the nest stands. | same |
| The probe | On learning of the event a person puts a mark on the ground where it stands (a tile nothing else makes). A period later it walks back and looks. Mark still there: the world keeps what is done to it, "periodic". Mark gone: "reset". | same |
| diag | Probe; while there is no reading, dodge; reading "periodic": fix; reading "reset": dodge. | `Threat.fixes` |
| flipped (control) | diag with the reading inverted: fixes in the loop, only dodges in the periodic world. | `Threat.reading` |
| memory wiped (control) | What a person knows of the event (and its mark and reading) is wiped when a period ends. | `Loop.recordThreat` |
| event scrambled (control) | The event is remembered at another phase and in another patch (fixed per person): the same amount of memory, the wrong identity. | `Forager.learnThreat` |
| no nest (control) | The same world without the nest. | `Loop.initThreat` |
| Records | Every `lap` line gets `threat`: `nest`, `hp`, `at_risk`, `struck`, `known`, `dodge`, `work`, `marks`, `reset`, `periodic`, `undecided`, `fixers`, `new_diag`, `wrong_diag`. | `ThreatLap` |
| CLI | `--threat PHASE`, `--threat-plan ignore|dodge|fix|diag|flipped`, `--threat-damage`, `--threat-work 400`, `--threat-lead 12`, `--threat-amnesia`, `--threat-scramble`, `--threat-no-nest`. Needs `--forage`. | `cmd/sandbox/main.go` |

Everybody forages with the `value` controller of phase 20 (16 patches, one
rich, never changing; food seen within 5 cells; food perishes after 30
ticks). All persons of a run have the same plan.

What is and is not shown by construction. The controller is written by hand:
that a person *can* dodge, fix, probe and choose is put in, not found. What
the measurement can show is (1) whether the probe gives the right reading in
the sandbox as it is, with its deaths, restores and dropped items; (2)
whether acting on the reading leaves a person better off than acting on its
opposite or on none, in each world; (3) whether taking the memory away or
scrambling it removes the effect.

### Rules fixed before measuring

Phase 40, lead 12, work 400, damage 100, one rich patch with half the food:
set in two smoke passes on seed 101 (not in the measurement), 16 persons.
One change was made there: damage was raised from 50 to 100, because at 50
being struck changed neither survival nor food and the event had no stake.
Periods 6-30 are counted unless a table says otherwise. An effect is called
an effect where at least 9 of 10 seeds go the same way.

## Measurements

8, 16 and 64 persons (`--npcs` 16, 32, 128), seeds 1..10, L = 200, 30
periods, two worlds, nine arms: 540 runs. **Worlds per cell: 10** (the
seeds); all arms of a seed share the first 1001 ticks. Differences are per
seed, mean ± sd of the 10 differences, with the seeds that went up and
down; `**` = 9 or 10 of 10 one way. The 25 counted periods of a run are not
independent worlds.

```
go build -o /tmp/sandbox ./cmd/sandbox
python3 tools/threat_measure.py /tmp/sandbox /tmp/threat-runs 3     # prints every table below
# which runs, for N in 16 32 128, S in 1..10:
#   sandbox --npcs N --seed S --ticks 7001 --loop 200 --loop-start 1001 --loop-remember 1 --chronicle F \
#           --yield-grid 4 --yield-rich 1 --yield-share 0.5 --yield-stay 1 --food-sight 5 --food-ttl 30 \
#           --forage value --threat 40 --threat-damage 100   WORLD  ARM
# WORLD   loop: nothing; periodic: --loop-noreset
# ARM     --threat-plan ignore | dodge | fix | diag | flipped;  ignore --threat-no-nest;
#         dodge --threat-amnesia;  dodge --threat-scramble;  diag --threat-amnesia
```

"alive" in the loop is counted when the period ends, before the restore
brings the dead back; in the periodic world, before they get a new body.

### struck, % of the living at the event (mean ± sd over 10 seeds)

| arm | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| no nest | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| ignore | 55.3 ± 12.8 | 47.8 ± 4.6 | 41.3 ± 4.5 | 38.1 ± 1.0 | 31.1 ± 3.7 | 26.9 ± 0.8 |
| dodge | 1.4 ± 0.7 | 1.4 ± 0.7 | 1.0 ± 0.7 | 1.1 ± 0.5 | 1.0 ± 0.3 | 1.6 ± 0.5 |
| fix | 2.5 ± 1.5 | 0.1 ± 0.2 | 1.6 ± 0.7 | 0.0 ± 0.0 | 5.0 ± 1.1 | 0.0 ± 0.0 |
| diag | 1.6 ± 0.8 | 0.2 ± 0.5 | 1.1 ± 0.8 | 0.0 ± 0.0 | 1.0 ± 0.4 | 0.0 ± 0.0 |
| flipped | 3.1 ± 1.9 | 1.3 ± 0.7 | 2.0 ± 0.8 | 1.1 ± 0.7 | 4.7 ± 1.0 | 1.4 ± 0.3 |
| dodge, memory wiped | 55.3 ± 12.8 | 47.8 ± 4.6 | 41.3 ± 4.5 | 38.1 ± 1.0 | 31.1 ± 3.7 | 26.9 ± 0.8 |
| dodge, event scrambled | 55.4 ± 13.3 | 49.3 ± 5.1 | 39.9 ± 5.7 | 37.9 ± 2.3 | 31.8 ± 4.6 | 26.4 ± 1.6 |
| diag, memory wiped | 55.8 ± 13.1 | 49.7 ± 4.4 | 41.3 ± 4.8 | 37.1 ± 2.0 | 31.4 ± 2.9 | 27.1 ± 2.0 |

### periods with the nest standing at the event, of 25 (mean ± sd over 10 seeds)

| arm | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| no nest | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| ignore | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 |
| dodge | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 |
| fix | 25.0 ± 0.0 | 0.1 ± 0.3 | 25.0 ± 0.0 | 0.0 ± 0.0 | 25.0 ± 0.0 | 0.0 ± 0.0 |
| diag | 25.0 ± 0.0 | 0.2 ± 0.6 | 25.0 ± 0.0 | 0.0 ± 0.0 | 25.0 ± 0.0 | 0.0 ± 0.0 |
| flipped | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 23.1 ± 4.8 | 25.0 ± 0.0 | 21.3 ± 6.0 |
| dodge, memory wiped | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 |
| dodge, event scrambled | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 |
| diag, memory wiped | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 | 25.0 ± 0.0 |

### work on the nest, ticks per person per period (mean ± sd over 10 seeds)

| arm | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| no nest | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| ignore | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| dodge | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| fix | 49.1 ± 1.7 | 0.1 ± 0.2 | 25.0 ± 0.1 | 0.0 ± 0.0 | 6.2 ± 0.1 | 0.0 ± 0.0 |
| diag | 0.0 ± 0.0 | 0.1 ± 0.4 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| flipped | 48.9 ± 2.2 | 0.0 ± 0.0 | 25.0 ± 0.0 | 0.3 ± 0.4 | 6.2 ± 0.1 | 0.2 ± 0.1 |
| dodge, memory wiped | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| dodge, event scrambled | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| diag, memory wiped | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |

### keeping out of a patch, ticks per person per period (mean ± sd over 10 seeds)

| arm | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| no nest | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| ignore | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| dodge | 5.2 ± 1.3 | 4.5 ± 0.7 | 4.0 ± 0.8 | 3.4 ± 0.3 | 2.4 ± 0.6 | 2.3 ± 0.4 |
| fix | 6.0 ± 2.3 | 0.0 ± 0.0 | 5.5 ± 1.3 | 0.0 ± 0.0 | 3.4 ± 1.0 | 0.0 ± 0.0 |
| diag | 5.2 ± 1.4 | 0.0 ± 0.1 | 4.0 ± 0.8 | 0.0 ± 0.0 | 2.4 ± 0.6 | 0.0 ± 0.0 |
| flipped | 6.2 ± 2.3 | 4.4 ± 0.5 | 5.5 ± 1.4 | 3.0 ± 0.6 | 3.3 ± 1.0 | 1.9 ± 0.5 |
| dodge, memory wiped | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |
| dodge, event scrambled | 0.7 ± 0.4 | 0.9 ± 0.3 | 0.8 ± 0.2 | 0.9 ± 0.1 | 0.6 ± 0.1 | 0.8 ± 0.1 |
| diag, memory wiped | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 | 0.0 ± 0.0 |

### alive when the period ends, % (mean ± sd over 10 seeds)

| arm | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| no nest | 84.5 ± 10.1 | 93.3 ± 1.2 | 76.0 ± 8.8 | 75.3 ± 2.1 | 31.9 ± 2.5 | 26.9 ± 0.7 |
| ignore | 39.0 ± 14.8 | 51.1 ± 4.7 | 46.4 ± 5.2 | 53.9 ± 1.2 | 27.4 ± 2.2 | 23.3 ± 1.1 |
| dodge | 82.7 ± 10.0 | 93.2 ± 1.6 | 76.2 ± 9.0 | 76.7 ± 1.9 | 32.0 ± 2.1 | 26.5 ± 1.3 |
| fix | 83.0 ± 10.6 | 93.1 ± 0.7 | 79.2 ± 10.6 | 75.9 ± 2.5 | 35.2 ± 3.4 | 26.6 ± 1.2 |
| diag | 83.0 ± 10.6 | 93.2 ± 1.6 | 76.0 ± 9.1 | 76.9 ± 2.0 | 31.6 ± 2.7 | 28.0 ± 1.0 |
| flipped | 82.7 ± 11.5 | 93.0 ± 1.5 | 78.6 ± 11.1 | 76.1 ± 1.4 | 35.4 ± 3.5 | 28.3 ± 0.8 |
| dodge, memory wiped | 39.0 ± 14.8 | 51.1 ± 4.7 | 46.4 ± 5.2 | 53.9 ± 1.2 | 27.4 ± 2.2 | 23.3 ± 1.1 |
| dodge, event scrambled | 38.4 ± 15.0 | 49.7 ± 4.7 | 46.8 ± 5.2 | 54.2 ± 2.2 | 27.1 ± 1.6 | 24.1 ± 0.6 |
| diag, memory wiped | 38.6 ± 15.0 | 49.1 ± 4.2 | 46.4 ± 5.8 | 54.8 ± 1.7 | 26.8 ± 2.3 | 23.9 ± 0.7 |

### food per person per period (mean ± sd over 10 seeds)

| arm | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| no nest | 16.46 ± 1.35 | 14.23 ± 0.53 | 9.48 ± 0.71 | 8.09 ± 0.17 | 2.45 ± 0.17 | 2.12 ± 0.03 |
| ignore | 11.21 ± 2.89 | 11.57 ± 0.73 | 8.24 ± 0.65 | 7.40 ± 0.17 | 2.38 ± 0.21 | 2.08 ± 0.05 |
| dodge | 16.12 ± 1.17 | 14.12 ± 0.35 | 9.48 ± 0.72 | 8.06 ± 0.15 | 2.43 ± 0.17 | 2.11 ± 0.05 |
| fix | 11.31 ± 1.67 | 14.30 ± 0.42 | 8.33 ± 0.66 | 8.10 ± 0.18 | 2.38 ± 0.18 | 2.11 ± 0.05 |
| diag | 16.28 ± 1.19 | 14.29 ± 0.41 | 9.54 ± 0.74 | 8.03 ± 0.12 | 2.40 ± 0.18 | 2.13 ± 0.04 |
| flipped | 11.60 ± 1.51 | 14.05 ± 0.31 | 8.38 ± 0.71 | 8.04 ± 0.15 | 2.39 ± 0.18 | 2.14 ± 0.04 |
| dodge, memory wiped | 11.21 ± 2.89 | 11.57 ± 0.73 | 8.24 ± 0.65 | 7.40 ± 0.17 | 2.38 ± 0.21 | 2.08 ± 0.05 |
| dodge, event scrambled | 10.85 ± 2.93 | 11.18 ± 0.70 | 8.32 ± 0.63 | 7.48 ± 0.21 | 2.38 ± 0.19 | 2.09 ± 0.04 |
| diag, memory wiped | 11.27 ± 2.95 | 11.27 ± 0.78 | 8.37 ± 0.72 | 7.41 ± 0.24 | 2.37 ± 0.21 | 2.09 ± 0.03 |

### paired differences against `dodge` (same seed): mean ± sd (seeds up, down); ** = 9 or 10 of 10 one way

struck, % of the living at the event

| difference | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| fix - dodge | +1.08 ± 1.05 (8↑ 2↓) | -1.30 ± 0.63 (0↑ 10↓) ** | +0.57 ± 0.50 (8↑ 1↓) | -1.05 ± 0.53 (0↑ 9↓) ** | +3.96 ± 1.18 (10↑ 0↓) ** | -1.59 ± 0.45 (0↑ 10↓) ** |
| diag - dodge | +0.17 ± 0.39 (3↑ 0↓) | -1.20 ± 0.59 (0↑ 10↓) ** | +0.07 ± 0.30 (4↑ 3↓) | -1.05 ± 0.53 (0↑ 9↓) ** | -0.02 ± 0.20 (3↑ 6↓) | -1.59 ± 0.45 (0↑ 10↓) ** |
| flipped - dodge | +1.68 ± 1.67 (9↑ 0↓) ** | -0.04 ± 0.29 (5↑ 4↓) | +0.99 ± 0.82 (9↑ 1↓) ** | +0.09 ± 0.36 (6↑ 4↓) | +3.68 ± 0.90 (10↑ 0↓) ** | -0.21 ± 0.34 (2↑ 8↓) |
| ignore - dodge | +53.86 ± 12.67 (10↑ 0↓) ** | +46.44 ± 4.67 (10↑ 0↓) ** | +40.27 ± 4.28 (10↑ 0↓) ** | +37.02 ± 1.21 (10↑ 0↓) ** | +30.04 ± 3.65 (10↑ 0↓) ** | +25.29 ± 0.68 (10↑ 0↓) ** |
| no nest - dodge | -1.45 ± 0.73 (0↑ 10↓) ** | -1.36 ± 0.71 (0↑ 10↓) ** | -1.04 ± 0.69 (0↑ 9↓) ** | -1.05 ± 0.53 (0↑ 9↓) ** | -1.02 ± 0.33 (0↑ 10↓) ** | -1.59 ± 0.45 (0↑ 10↓) ** |

alive when the period ends, %

| difference | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| fix - dodge | +0.30 ± 2.50 (7↑ 3↓) | -0.05 ± 1.72 (5↑ 5↓) | +3.02 ± 2.34 (9↑ 1↓) ** | -0.80 ± 2.87 (3↑ 6↓) | +3.19 ± 1.94 (10↑ 0↓) ** | +0.07 ± 1.42 (6↑ 4↓) |
| diag - dodge | +0.40 ± 1.17 (5↑ 2↓) | +0.00 ± 1.91 (4↑ 4↓) | -0.20 ± 1.27 (5↑ 4↓) | +0.25 ± 2.40 (5↑ 5↓) | -0.48 ± 1.22 (4↑ 6↓) | +1.46 ± 1.40 (9↑ 1↓) ** |
| flipped - dodge | +0.05 ± 1.91 (5↑ 3↓) | -0.15 ± 1.76 (4↑ 5↓) | +2.35 ± 2.89 (8↑ 2↓) | -0.60 ± 2.54 (4↑ 6↓) | +3.35 ± 1.95 (9↑ 1↓) ** | +1.76 ± 1.48 (9↑ 1↓) ** |
| ignore - dodge | -43.65 ± 9.74 (0↑ 10↓) ** | -42.05 ± 4.59 (0↑ 10↓) ** | -29.82 ± 5.91 (0↑ 10↓) ** | -22.77 ± 2.13 (0↑ 10↓) ** | -4.63 ± 1.21 (0↑ 10↓) ** | -3.23 ± 1.09 (0↑ 10↓) ** |
| no nest - dodge | +1.90 ± 1.98 (8↑ 0↓) | +0.20 ± 1.81 (5↑ 4↓) | -0.23 ± 1.25 (4↑ 6↓) | -1.35 ± 2.38 (2↑ 8↓) | -0.15 ± 0.86 (5↑ 5↓) | +0.34 ± 0.97 (7↑ 2↓) |

food per person per period

| difference | loop, 8 persons | periodic, 8 persons | loop, 16 persons | periodic, 16 persons | loop, 64 persons | periodic, 64 persons |
| --- | --- | --- | --- | --- | --- | --- |
| fix - dodge | -4.82 ± 1.21 (0↑ 10↓) ** | +0.18 ± 0.32 (7↑ 3↓) | -1.15 ± 0.31 (0↑ 10↓) ** | +0.05 ± 0.14 (7↑ 3↓) | -0.06 ± 0.10 (3↑ 7↓) | +0.01 ± 0.07 (5↑ 5↓) |
| diag - dodge | +0.16 ± 0.23 (6↑ 2↓) | +0.17 ± 0.27 (7↑ 3↓) | +0.05 ± 0.12 (7↑ 3↓) | -0.03 ± 0.18 (4↑ 6↓) | -0.03 ± 0.05 (2↑ 8↓) | +0.03 ± 0.08 (4↑ 6↓) |
| flipped - dodge | -4.52 ± 1.38 (0↑ 10↓) ** | -0.08 ± 0.40 (4↑ 6↓) | -1.11 ± 0.25 (0↑ 10↓) ** | -0.02 ± 0.19 (5↑ 5↓) | -0.05 ± 0.09 (2↑ 8↓) | +0.03 ± 0.06 (7↑ 3↓) |
| ignore - dodge | -4.92 ± 2.61 (0↑ 10↓) ** | -2.56 ± 0.81 (0↑ 10↓) ** | -1.24 ± 0.61 (0↑ 10↓) ** | -0.66 ± 0.12 (0↑ 10↓) ** | -0.06 ± 0.10 (4↑ 6↓) | -0.02 ± 0.06 (2↑ 8↓) |
| no nest - dodge | +0.34 ± 0.43 (9↑ 1↓) ** | +0.11 ± 0.47 (7↑ 3↓) | -0.00 ± 0.18 (5↑ 5↓) | +0.03 ± 0.17 (5↑ 5↓) | +0.02 ± 0.05 (7↑ 3↓) | +0.01 ± 0.06 (6↑ 3↓) |

### the probe: readings when the run ends, summed over the 10 seeds; wrong readings of all readings taken in the run

| arm | world | persons | persons x seeds | know of the event | marks placed | read reset | read periodic | no reading | wrong readings | seeds with a wrong reading | would work on the nest |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| diag | loop | 8 | 80 | 71 | 71 | 71 | 0 | 0 | 0/71 | 0 | 0 |
| diag | periodic | 8 | 80 | 51 | 51 | 0 | 51 | 0 | 0/51 | 0 | 51 |
| diag | loop | 16 | 160 | 138 | 138 | 137 | 0 | 1 | 0/137 | 0 | 0 |
| diag | periodic | 16 | 160 | 99 | 99 | 1 | 98 | 0 | 1/99 | 1 | 98 |
| diag | loop | 64 | 640 | 441 | 438 | 436 | 0 | 5 | 0/436 | 0 | 0 |
| diag | periodic | 64 | 640 | 298 | 298 | 15 | 283 | 0 | 15/298 | 9 | 283 |
| flipped | loop | 8 | 80 | 72 | 72 | 72 | 0 | 0 | 0/72 | 0 | 72 |
| flipped | periodic | 8 | 80 | 80 | 80 | 0 | 80 | 0 | 0/80 | 0 | 0 |
| flipped | loop | 16 | 160 | 141 | 141 | 141 | 0 | 0 | 0/141 | 0 | 141 |
| flipped | periodic | 16 | 160 | 160 | 160 | 3 | 156 | 1 | 3/159 | 3 | 3 |
| flipped | loop | 64 | 640 | 460 | 460 | 454 | 1 | 5 | 1/455 | 1 | 454 |
| flipped | periodic | 64 | 640 | 595 | 594 | 22 | 572 | 1 | 22/594 | 10 | 22 |
| diag, memory wiped | loop | 8 | 80 | 45 | 157 | 0 | 0 | 45 | 0/0 | 0 | 0 |
| diag, memory wiped | periodic | 8 | 80 | 46 | 169 | 0 | 0 | 46 | 0/0 | 0 | 0 |
| diag, memory wiped | loop | 16 | 160 | 64 | 428 | 0 | 0 | 64 | 0/0 | 0 | 0 |
| diag, memory wiped | periodic | 16 | 160 | 66 | 429 | 0 | 0 | 66 | 0/0 | 0 | 0 |
| diag, memory wiped | loop | 64 | 640 | 215 | 1679 | 0 | 0 | 215 | 0/0 | 0 | 0 |
| diag, memory wiped | periodic | 64 | 640 | 223 | 1495 | 0 | 0 | 223 | 0/0 | 0 | 0 |

### the nest in the periodic world: first period in which it was gone at the event, per seed (- = never)

| arm | 8 persons | 16 persons | 64 persons |
| --- | --- | --- | --- |
| fix | 3 4 4 5 5 6 3 5 4 7 | 4 4 4 5 3 3 3 2 3 4 | 3 2 4 3 5 4 3 4 4 4 |
| diag | 4 5 5 6 6 6 5 5 5 8 | 4 6 5 5 4 4 4 3 4 4 | 4 4 5 4 6 4 5 4 5 5 |
| flipped | - - - - - - - - - - | - 27 - - - 16 - - - - | 18 26 - - - 28 - 15 - - |
| dodge | - - - - - - - - - - | - - - - - - - - - - | - - - - - - - - - - |

### struck per period, all persons of all seeds, periods 1..12 (who learns how fast)

| arm | world | persons | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| ignore | loop | 8 | 8 | 24 | 28 | 32 | 34 | 42 | 42 | 46 | 36 | 39 | 35 | 41 |
| ignore | loop | 16 | 22 | 48 | 55 | 53 | 68 | 62 | 63 | 63 | 58 | 59 | 61 | 65 |
| ignore | loop | 64 | 48 | 88 | 102 | 122 | 130 | 132 | 135 | 136 | 150 | 159 | 158 | 159 |
| ignore | periodic | 8 | 8 | 22 | 37 | 39 | 46 | 41 | 48 | 49 | 49 | 33 | 34 | 36 |
| ignore | periodic | 16 | 22 | 56 | 62 | 75 | 69 | 49 | 50 | 62 | 70 | 63 | 64 | 57 |
| ignore | periodic | 64 | 48 | 92 | 105 | 113 | 128 | 118 | 135 | 149 | 166 | 162 | 166 | 150 |
| dodge | loop | 8 | 8 | 18 | 8 | 4 | 5 | 2 | 3 | 4 | 2 | 1 | 3 | 1 |
| dodge | loop | 16 | 22 | 31 | 11 | 4 | 13 | 5 | 4 | 6 | 4 | 3 | 1 | 3 |
| dodge | loop | 64 | 48 | 66 | 32 | 33 | 33 | 15 | 18 | 7 | 10 | 9 | 9 | 13 |
| dodge | periodic | 8 | 8 | 17 | 13 | 6 | 7 | 5 | 5 | 5 | 5 | 1 | 1 | 3 |
| dodge | periodic | 16 | 22 | 39 | 16 | 15 | 9 | 7 | 8 | 3 | 6 | 4 | 2 | 5 |
| dodge | periodic | 64 | 48 | 67 | 72 | 50 | 40 | 28 | 29 | 22 | 23 | 11 | 14 | 12 |
| diag | loop | 8 | 8 | 18 | 8 | 3 | 6 | 3 | 6 | 2 | 2 | 0 | 2 | 1 |
| diag | loop | 16 | 22 | 31 | 10 | 8 | 11 | 3 | 5 | 3 | 4 | 5 | 4 | 2 |
| diag | loop | 64 | 48 | 66 | 38 | 26 | 33 | 19 | 16 | 11 | 9 | 10 | 6 | 9 |
| diag | periodic | 8 | 8 | 17 | 15 | 3 | 3 | 2 | 1 | 0 | 0 | 0 | 0 | 0 |
| diag | periodic | 16 | 22 | 39 | 14 | 6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| diag | periodic | 64 | 48 | 66 | 81 | 20 | 4 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| dodge, memory wiped | loop | 8 | 8 | 24 | 28 | 32 | 34 | 42 | 42 | 46 | 36 | 39 | 35 | 41 |
| dodge, memory wiped | loop | 16 | 22 | 48 | 55 | 53 | 68 | 62 | 63 | 63 | 58 | 59 | 61 | 65 |
| dodge, memory wiped | loop | 64 | 48 | 88 | 102 | 122 | 130 | 132 | 135 | 136 | 150 | 159 | 158 | 159 |
| dodge, memory wiped | periodic | 8 | 8 | 22 | 37 | 39 | 46 | 41 | 48 | 49 | 49 | 33 | 34 | 36 |
| dodge, memory wiped | periodic | 16 | 22 | 56 | 62 | 75 | 69 | 49 | 50 | 62 | 70 | 63 | 64 | 57 |
| dodge, memory wiped | periodic | 64 | 48 | 92 | 105 | 113 | 128 | 118 | 135 | 149 | 166 | 162 | 166 | 150 |
| dodge, event scrambled | loop | 8 | 8 | 24 | 28 | 31 | 35 | 37 | 39 | 42 | 37 | 40 | 40 | 41 |
| dodge, event scrambled | loop | 16 | 22 | 48 | 52 | 53 | 62 | 62 | 58 | 57 | 61 | 58 | 59 | 55 |
| dodge, event scrambled | loop | 64 | 48 | 93 | 105 | 126 | 141 | 138 | 147 | 151 | 158 | 163 | 160 | 159 |
| dodge, event scrambled | periodic | 8 | 8 | 22 | 37 | 38 | 44 | 42 | 47 | 44 | 46 | 39 | 40 | 39 |
| dodge, event scrambled | periodic | 16 | 22 | 56 | 61 | 74 | 70 | 52 | 60 | 62 | 69 | 66 | 61 | 61 |
| dodge, event scrambled | periodic | 64 | 48 | 93 | 107 | 123 | 125 | 131 | 128 | 131 | 162 | 161 | 154 | 154 |

Reading the last table: `ignore` is struck more from period to period up to
about period 6, because the `value` foragers gather in the rich patch, where
the nest is. `dodge` falls to a few strikes by period 4-6 in the loop and
more slowly in the periodic world at 64 persons, where a person learns only
by being struck or seeing it and many are elsewhere or dead at tick 40.

## Tests

`go test ./pkg/sandbox -run Threat` (5 tests). Run against 16 mutations of
the code, 16 caught: strike regardless of patch; strike when the nest is
gone; nobody learns by seeing; scramble that leaves the phase right;
scramble that leaves the patch right; dodge window shifted past the event;
dodging the wrong patch; work that does not reduce the nest; nest not
restored by the reset; nest restored in the periodic world; marks kept
across a reset; marks lost in the periodic world; reading taken in the
period the mark was made; `flipped` not inverting; amnesia not wiping; nest
lost when somebody dies on it. One mutation of the first list did not
compile and was replaced (sight widened by 1000), which was caught.

## Checked by running again

After the last code change the binary was rebuilt and 40 of the 540 runs,
drawn at random, were run again: all 40 gave the same lap records, number
for number, as the measurement. The other 500 were run once.

## Not verified, not done, does not work

- The controller is hand-written. Nothing here was found by search or
  evolution, and no genome uses the mark or the nest.
- Why marks disappear in the periodic world (the false "reset" readings),
  and the one "periodic" reading in the loop, were not traced.
- Why `fix` and `flipped` survive better than `dodge` in the loop at 16 and
  64 persons while eating less was not looked into.
- One event, one phase, one patch, one damage value (100 = death). At
  damage 50 (smoke, seed 101) being struck changed neither survival nor
  food.
- Dodging is cheap by construction (lead 12 of 200 ticks). A world where
  the response that works in both worlds is expensive — the case in which
  the reading should pay — was not built.
- The nest cannot be removed within one period by construction (400 units,
  at most 4 workers, 40 ticks), so "fixing is futile in the loop" is put
  in, not measured. A nest removable within a period would make fixing
  useful in the loop as well; not tried.
- All persons of a run have the same plan; mixtures were not run.
- The scrambled control changes phase and patch together; each alone was
  tested in the unit tests only, not measured.
- The smoke passes used seed 101, 16 persons only.
