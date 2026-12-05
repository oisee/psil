# Phase 20 — Does memory have prospective value? (Go sandbox)

Built on phase 19 (temperament). Go only. Branch `feature/prospective-memory`.

Phase 19 asked whether a temperament helps and found that nobody gains. An
outside reading of that report said the question was too wide: the worlds of
phase 19 gave memory nothing to predict, "return to yesterday's cell" is
spatial anchoring and "go where I have not been" is coverage, and the first
thing to show is that *some* simple controller can turn a memory into food.
This phase does that one experiment: a world in which the past can predict
where food will be, hand-written controllers that use a memory of it or do
not, and controls that can show the memory to be worthless.

## Short answers

- **Can the past predict where food will be?** In the worlds built for it,
  yes. What a person has learned about the patches says nothing about the
  next period where the rich patches are redrawn every tick or every 50
  ticks (score 0.98-1.01, chance is 1), and more the longer they last: up to
  1.5 at a mean of 200 ticks, 2.5 at 1000, 3.2 where they never change (4 =
  perfect). With the same blocks in random order the score falls in 10 of 10
  seeds for every controller. This part of the mechanism holds.
- **Does a controller that uses that memory get more food?** Only at the
  lowest density and only a little. With 8 persons the hand-written `value`
  controller eats more than random movement of the same mobility where the
  rich patches persist: +0.36 food per person per period at a mean of 200
  ticks (+2.6%, 9 of 10 seeds), +0.92 at 1000 (+6.5%, 10 of 10), +0.73
  where they never change (+5%, 8 of 10). With the blocks in random order
  the advantage is gone (-0.05; +0.30, 7 of 10). With 16 and with 64 persons
  there is no advantage in any world (at most +0.16; nothing reaches 9 of
  10 where anything could be predicted). On survival there is none anywhere:
  0 of 21 cells, and one cell the other way.
- **Is it the memory of places?** No. Win-stay-lose-shift, which knows only
  the patch it stands in and goes to a random other one when it eats below
  its own average, gets the same food as `value` in every cell (no
  difference reaches 9 of 10 seeds at 8 or 16 persons) and survives slightly
  better at 8 persons (+2.8 and +1.7 points, 10 and 9 of 10). What pays is
  "stay where you eat": a memory of the last fifty ticks in one place. The
  estimates of the other patches, which is the part that deserves the name
  prospective, add nothing measurable.
- **Why so little?** Three things, all visible in the tables. (1) Whoever
  walks eats: with food seen 5 cells away and one step per tick, random
  movers lose only 5-26% of the food to decay, so there is little left to
  gain. (2) Competition equalises intake: `value` persons spend 33-53% of
  their time in rich patches (random: 20-26%) and then share them. (3) The
  controller that uses its memory knows least: `value` predicts worse than
  random movement (1.4 against 2.5 at a mean of 1000 ticks, 10 of 10
  seeds), because staying where one eats means not looking elsewhere.
- **Two of my controls do not control.** Memory read through a random
  permutation (`shuffled`) and memory wiped every period (`amnesia`) both
  lose to `value` clearly — but they lose in the unpredictable world too
  (+1.17 and +1.31 food at 8 persons, 10 of 10 seeds), where there is
  nothing to remember. They change behaviour, not only information:
  `shuffled` changes patch at 4-11% of its decisions where `value` does at
  38-65% (worlds with local sight). The valid controls are movement-matched
  random, win-stay-lose-shift and the time-shuffled schedule; the claims
  above rest on those.
- **The keep reflex against a random override and against home attraction.**
  Phase 19 found keepers surviving better where food falls anywhere. Here a
  random step on 35% of ticks (`jitter`) does the same to the same frozen
  genomes: in the two unpredictable worlds jitter gains 7 to 9 points of
  survival over the bare genome at 8 and 16 persons (9 or 10 of 10 seeds),
  keeper 8 to 13, and keeper against jitter is not consistent (one cell of
  four at 9 of 10). Keeper beats jitter clearly only where the rich patches
  never change and only at 8 persons (+1.46 food, 9 of 10; +10 points alive,
  10 of 10), and loses food to it where they change slowly (-2.3 and -2.5
  at 8 persons, -0.8 and -1.2 at 16; 9 or 10 of 10). Plain attraction to a
  fixed home cell is much worse than both (-1.4 to -11 food against the
  bare genome in every world but the one where the rich patches never
  change). So the earlier keeper gain is mostly "any override helps
  these genomes", and the part that is the keeper's own shows where the
  consultant said it should: when yesterday's place is still good today.
- **Seekers** (with the familiarity of place): more food than the bare
  genome where nothing can be predicted (+0.4 and +0.9 at 8 persons, 9 of
  10), less where the rich patches never change (-1.8 and -1.4, 10 of 10).
  The direction of a trade-off, in controllers that never use what they find.
- **Why phase 19's fitness did not see the keepers' survival.** It is in the
  code: fitness is age + 10 x food + health + 20 x gold + 30 x crafts + 15 x
  teachings - stress/5, and the lap score is its gain over 200 ticks. Dying
  half-way costs a person about 100 of age and 100 of health; 7 points more
  survivors is therefore about 14 in the mean, while one item of gold is 20
  and the per-seed spread of the mean was hundreds (-2642..+60 in one row).
  Fitness was measuring trade and craft luck; survival was a rounding error
  in it.

## What was built

| | What | Where |
|---|---|---|
| Yield patches | `--yield-grid 4`: the map is cut into 4x4 patches. 3 of them are rich and receive 75% of all new food (25% each, 12 times a poor patch). Time is cut into blocks of 50 ticks; from one block to the next the rich set stays with probability `--yield-stay` and is drawn anew otherwise. The whole schedule is drawn in advance from the seed, so all controllers of one seed live under the same schedule. How much food is spawned is decided as before (same rate, same cap, same winter); a yield only says where an item falls. | `pkg/sandbox/forage.go` (`Yield`), `World.RespawnFood` |
| Control: time shuffled | `--yield-shuffle`: the same blocks in random order. Every rich set is rich for exactly as many blocks as before; what is destroyed is that the next block resembles this one. | `NewYield` |
| Local sight | `--food-sight 5`: food is seen (by the genomes' food sensors and by the hand-written controllers) only within 5 cells. Before, the sensors reached 31 cells: the whole map. | `World.NearestFood`, `NearestFoodDir` |
| Perishable food | `--food-ttl 30`: food not eaten within 30 ticks disappears. Without it uneaten food lies until somebody walks past, and where food *falls* matters little. | `World.ageFood` |
| What a person learns | Every person keeps, per patch, an estimate of its intake there (food items per tick): while in a patch, estimate += 0.02 x (ate this tick - estimate); the estimates of the other patches return to the person's own mean intake at 1/300 per tick ("forgetting"). This is learned passively by every person, also by those whose genome moves them. | `Scheduler.forage` |
| `value` | Hand-written, replaces the genome's move and action. Every 25 ticks: go to the patch with the highest estimate minus 0.005 per patch width of travel. Between decisions: step toward food in sight, else toward the target patch, else wander inside the patch. | same |
| `shuffled` (control) | `value` reading its memory through a fixed random permutation of the patches: the same numbers, bound to the wrong places. | `Forager.Belief` |
| `amnesia` (control) | `value` whose estimates are wiped at the end of every period (200 ticks). | `Loop.recordForage` |
| `wsls` | Win-stay, lose-shift: knows only the patch it is in. Every 25 ticks: if the estimate here is below its own mean, go to a random other patch. No memory of other places is used. | `Scheduler.forage` |
| `random` | Movement-matched random exploration: every 25 ticks, changes to a random other patch with probability `--forage-hop`. The measurement sets that probability, per world and seed, to the share of decisions at which `value` changed patch in the same world and seed. | same |
| `home` | Genome moves the person; when it is more than 4 cells from where it stood when the measurement began, the move is replaced by a step back. The plainest home-range attraction, as a comparison for the keep reflex. | same |
| `jitter` | Genome moves the person; with probability 0.35 per tick the move is replaced by a random step. An override as frequent as the keep reflex (which was in force 31-41% of ticks in phase 19) and pointing nowhere. | same |
| `brain`, `keeper`, `seeker`, `both` | As in phase 19: frozen evolved genomes, without reflexes or with `--temper-reflex` (seeker and both with `--temper-place`, the variant in which the novelty reflex fires outside a loop). | `temper.go` |
| Records | Every `lap` line gets `forage`: `n`, `alive`, `food`, `steps`, `decisions`, `switches`, `overrides`, `pred`, `pred_top`, `pred_n`, `ticks`, `rich_ticks`, `lost`, `spawned`. | `ForageLap` |
| CLI | `--yield-grid`, `--yield-rich 3`, `--yield-share 0.75`, `--yield-block 50`, `--yield-stay`, `--yield-shuffle`, `--food-sight`, `--food-ttl`, `--forage KIND`, `--forage-hop`, `--forage-jitter 0.35`, `--forage-home 4`, `--forage-forget`, `--forage-amnesia`. `--forage` needs `--loop` (for the periods) and `--yield-grid`. | `cmd/sandbox/main.go` |

A genome can act several times per tick (it yields to the scheduler and is
resumed); a hand-written controller acts once.

Prediction (`pred_top`): when a period ends, each living person names the 3
patches it believes richest. The score is the mean true yield weight of those
3 over the *next* period, as a multiple of the mean patch (1 = chance, 4 =
all three right for the whole period). It is computed for every arm from
what the person has learned, whether or not the arm uses it.

### Rules fixed before measuring

- The controllers' constants (learning rate 0.02, forgetting 1/300, decision
  every 25 ticks, travel cost 0.005, first guess of own intake 0.04) were set
  in smoke passes on **seed 101**, which is not in the measurement, at 16
  and 8 persons (two earlier passes, before the changes below, used seed 1). Two changes were made there: the learning rate was
  lowered from 0.05 (with one food item every 20 ticks the estimate was
  noise), and an unknown patch is taken to give the person's own mean intake
  instead of a fixed number. Nothing was changed after the first measured run.
- Perishable food and the lower density (8 persons) were added in those same
  passes, before any measured run, and are an axis of the measurement, not a
  replacement: the world without them is measured too (`last`, and 16 and 64
  persons). Why: at 16 persons with food that lies for ever the population
  eats all food there is under every controller, so no controller can gain
  food, only take it from another.
- Periods 6-30 are counted; the first 5 are left to the estimates.
- An effect is called an effect where at least 9 of 10 seeds go the same way.
  There are several hundred comparisons; a 9-1 split happens by chance in
  about 2 of 100.

## Measurements

8, 16 and 64 persons (`--npcs` 16, 32, 128; world 32x32, 32x32, 44x44; the
same food supply for all three: about 0.75 items per tick, enough for some
22 persons). Seeds 1..10. L = 200, 30 periods, periods 6-30 counted. Ordinary
world: nothing is restored, the dead get a new body when a period ends.
2490 runs.

```
go build -o /tmp/sandbox ./cmd/sandbox
python3 tools/forage_measure.py /tmp/sandbox /tmp/forage-runs 3     # prints every table below and more
# which runs, for N in 16 32 128, S in 1..10:
#   sandbox --npcs N --seed S --ticks 7001 --loop 200 --loop-start 1001 --loop-noreset --loop-remember 1 \
#           --yield-grid 4 --chronicle F  REGIME  ARM
# REGIME  iid   --yield-block 1 --yield-stay 0    --food-sight 5 --food-ttl 30    rich patches redrawn every tick
#         s0    --yield-stay 0                    --food-sight 5 --food-ttl 30    every 50 ticks
#         s75   --yield-stay 0.75                 --food-sight 5 --food-ttl 30    mean 200 ticks
#         s95   --yield-stay 0.95                 --food-sight 5 --food-ttl 30    mean 1000 ticks
#         s1    --yield-stay 1                    --food-sight 5 --food-ttl 30    never
#         vis   --yield-stay 0.95                 --food-ttl 30                   food seen from anywhere
#         last  --yield-stay 0.95                 --food-sight 5                  food never perishes
#         s75x, s95x: s75, s95 with --yield-shuffle (value, wsls, random only)
# ARM     --forage brain | value | shuffled | wsls | home | jitter;  value --forage-amnesia;
#         random --forage-hop H (H = the share of decisions at which value changed patch, same N, REGIME, S);
#         --forage brain --temper-reflex --temper-mix keeper:1 | seeker:1 --temper-place | both:1 --temper-place
```

How to read the tables.

- **Worlds per cell: 10** (the seeds). All arms of one seed share the first
  1001 ticks (evolution of the genomes, before any controller acts) and the
  yield schedule, so differences are taken per seed and given as mean ± sd
  of the 10 differences, with how many seeds went up and down. `**` marks 9
  or 10 of 10 one way. With several hundred comparisons some `**` are
  chance: a 9-1 split has probability 0.02.
- "food" is items eaten per person per period, the dead included; "alive"
  is the share of persons alive when a period ends.
- The 25 periods of a run are not independent worlds. Mortality selects:
  estimates are the person's and survive its death, but a new body starts
  where the scheduler puts it.

### A. Hand-written controllers: food and survival

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 13.15 ± 0.31 | 14.11 ± 0.54 | 14.45 ± 0.34 | 15.06 ± 0.20 | 14.94 ± 0.69 | 17.00 ± 0.39 | 17.85 ± 0.40 |
| shuffled | 11.98 ± 0.43 | 13.32 ± 0.51 | 12.17 ± 0.69 | 11.65 ± 0.97 | 12.36 ± 1.65 | 16.86 ± 0.39 | 15.52 ± 1.29 |
| amnesia | 11.83 ± 0.59 | 12.54 ± 0.59 | 12.98 ± 0.47 | 13.11 ± 0.59 | 13.82 ± 1.42 | 17.04 ± 0.39 | 17.09 ± 0.88 |
| wsls | 13.27 ± 0.34 | 14.45 ± 0.37 | 14.61 ± 0.36 | 14.84 ± 0.39 | 14.94 ± 0.80 | 16.90 ± 0.28 | 17.92 ± 0.31 |
| random | 13.08 ± 0.36 | 14.18 ± 0.55 | 14.09 ± 0.35 | 14.13 ± 0.38 | 14.21 ± 1.14 | 16.97 ± 0.27 | 17.78 ± 0.38 |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 8.16 ± 0.14 | 8.20 ± 0.15 | 8.15 ± 0.21 | 8.32 ± 0.16 | 8.25 ± 0.21 | 8.85 ± 0.20 | 8.86 ± 0.21 |
| shuffled | 7.63 ± 0.25 | 7.83 ± 0.22 | 7.56 ± 0.24 | 7.41 ± 0.28 | 7.56 ± 0.49 | 8.78 ± 0.22 | 8.79 ± 0.19 |
| amnesia | 7.29 ± 0.16 | 7.33 ± 0.23 | 7.48 ± 0.23 | 7.78 ± 0.29 | 7.58 ± 0.38 | 8.78 ± 0.21 | 8.85 ± 0.19 |
| wsls | 8.05 ± 0.15 | 8.20 ± 0.21 | 8.22 ± 0.18 | 8.35 ± 0.21 | 8.24 ± 0.15 | 8.72 ± 0.18 | 8.92 ± 0.19 |
| random | 8.00 ± 0.10 | 8.17 ± 0.21 | 8.16 ± 0.20 | 8.20 ± 0.19 | 8.16 ± 0.21 | 8.76 ± 0.17 | 8.97 ± 0.25 |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 2.14 ± 0.04 | 2.15 ± 0.05 | 2.11 ± 0.05 | 2.14 ± 0.04 | 2.15 ± 0.04 | 2.24 ± 0.05 | 2.19 ± 0.04 |
| shuffled | 2.06 ± 0.04 | 2.08 ± 0.05 | 2.03 ± 0.05 | 2.00 ± 0.06 | 2.02 ± 0.11 | 2.24 ± 0.05 | 2.21 ± 0.04 |
| amnesia | 1.88 ± 0.06 | 1.87 ± 0.05 | 1.89 ± 0.02 | 1.97 ± 0.06 | 2.00 ± 0.07 | 2.22 ± 0.03 | 2.21 ± 0.05 |
| wsls | 2.06 ± 0.05 | 2.11 ± 0.05 | 2.11 ± 0.04 | 2.12 ± 0.05 | 2.14 ± 0.05 | 2.24 ± 0.04 | 2.22 ± 0.06 |
| random | 2.08 ± 0.03 | 2.11 ± 0.04 | 2.13 ± 0.03 | 2.11 ± 0.05 | 2.13 ± 0.04 | 2.24 ± 0.04 | 2.21 ± 0.05 |

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value - shuffled | +1.17 ± 0.44 (10↑ 0↓) ** | +0.79 ± 0.47 (10↑ 0↓) ** | +2.28 ± 0.77 (10↑ 0↓) ** | +3.40 ± 1.04 (10↑ 0↓) ** | +2.58 ± 1.19 (10↑ 0↓) ** | +0.14 ± 0.15 (8↑ 1↓) | +2.33 ± 1.27 (10↑ 0↓) ** |
| value - random | +0.07 ± 0.27 (7↑ 3↓) | -0.07 ± 0.45 (5↑ 5↓) | +0.36 ± 0.42 (9↑ 1↓) ** | +0.92 ± 0.36 (10↑ 0↓) ** | +0.73 ± 0.65 (8↑ 1↓) | +0.03 ± 0.29 (6↑ 4↓) | +0.07 ± 0.37 (6↑ 4↓) |
| value - wsls | -0.12 ± 0.28 (3↑ 6↓) | -0.34 ± 0.64 (2↑ 8↓) | -0.16 ± 0.42 (4↑ 6↓) | +0.22 ± 0.33 (8↑ 2↓) | -0.00 ± 0.46 (6↑ 4↓) | +0.10 ± 0.31 (8↑ 2↓) | -0.07 ± 0.30 (5↑ 5↓) |
| value - amnesia | +1.31 ± 0.46 (10↑ 0↓) ** | +1.57 ± 0.51 (10↑ 0↓) ** | +1.47 ± 0.54 (10↑ 0↓) ** | +1.95 ± 0.52 (10↑ 0↓) ** | +1.12 ± 1.08 (9↑ 1↓) ** | -0.04 ± 0.20 (5↑ 5↓) | +0.75 ± 0.84 (9↑ 1↓) ** |
| wsls - random | +0.19 ± 0.15 (9↑ 1↓) ** | +0.27 ± 0.63 (7↑ 3↓) | +0.52 ± 0.53 (8↑ 2↓) | +0.70 ± 0.31 (10↑ 0↓) ** | +0.73 ± 0.45 (9↑ 1↓) ** | -0.07 ± 0.25 (3↑ 7↓) | +0.14 ± 0.37 (6↑ 4↓) |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value - shuffled | +0.52 ± 0.23 (10↑ 0↓) ** | +0.37 ± 0.21 (10↑ 0↓) ** | +0.59 ± 0.20 (10↑ 0↓) ** | +0.91 ± 0.25 (10↑ 0↓) ** | +0.69 ± 0.52 (10↑ 0↓) ** | +0.07 ± 0.26 (7↑ 3↓) | +0.07 ± 0.16 (8↑ 2↓) |
| value - random | +0.16 ± 0.15 (8↑ 2↓) | +0.03 ± 0.25 (5↑ 5↓) | -0.01 ± 0.22 (4↑ 6↓) | +0.12 ± 0.16 (7↑ 3↓) | +0.10 ± 0.22 (6↑ 4↓) | +0.09 ± 0.18 (7↑ 3↓) | -0.11 ± 0.11 (2↑ 8↓) |
| value - wsls | +0.11 ± 0.15 (8↑ 2↓) | +0.00 ± 0.16 (5↑ 5↓) | -0.07 ± 0.19 (4↑ 6↓) | -0.03 ± 0.21 (4↑ 6↓) | +0.01 ± 0.19 (5↑ 5↓) | +0.14 ± 0.22 (8↑ 2↓) | -0.06 ± 0.18 (4↑ 6↓) |
| value - amnesia | +0.86 ± 0.22 (10↑ 0↓) ** | +0.87 ± 0.27 (10↑ 0↓) ** | +0.67 ± 0.25 (10↑ 0↓) ** | +0.54 ± 0.32 (10↑ 0↓) ** | +0.67 ± 0.40 (10↑ 0↓) ** | +0.08 ± 0.22 (5↑ 5↓) | +0.02 ± 0.10 (4↑ 6↓) |
| wsls - random | +0.05 ± 0.15 (7↑ 3↓) | +0.03 ± 0.22 (7↑ 3↓) | +0.06 ± 0.22 (6↑ 4↓) | +0.15 ± 0.24 (6↑ 4↓) | +0.08 ± 0.16 (6↑ 4↓) | -0.05 ± 0.19 (4↑ 6↓) | -0.05 ± 0.19 (5↑ 5↓) |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value - shuffled | +0.08 ± 0.03 (10↑ 0↓) ** | +0.07 ± 0.08 (8↑ 2↓) | +0.07 ± 0.07 (9↑ 1↓) ** | +0.14 ± 0.08 (10↑ 0↓) ** | +0.13 ± 0.13 (9↑ 1↓) ** | +0.00 ± 0.06 (4↑ 6↓) | -0.02 ± 0.05 (3↑ 7↓) |
| value - random | +0.06 ± 0.05 (9↑ 1↓) ** | +0.05 ± 0.07 (8↑ 2↓) | -0.02 ± 0.06 (4↑ 6↓) | +0.03 ± 0.06 (6↑ 4↓) | +0.02 ± 0.07 (7↑ 3↓) | +0.00 ± 0.05 (5↑ 5↓) | -0.03 ± 0.05 (3↑ 7↓) |
| value - wsls | +0.08 ± 0.04 (10↑ 0↓) ** | +0.04 ± 0.05 (7↑ 3↓) | -0.00 ± 0.04 (6↑ 4↓) | +0.02 ± 0.06 (5↑ 5↓) | +0.01 ± 0.06 (6↑ 4↓) | +0.00 ± 0.06 (5↑ 5↓) | -0.04 ± 0.06 (2↑ 8↓) |
| value - amnesia | +0.26 ± 0.06 (10↑ 0↓) ** | +0.28 ± 0.04 (10↑ 0↓) ** | +0.21 ± 0.06 (10↑ 0↓) ** | +0.17 ± 0.06 (10↑ 0↓) ** | +0.15 ± 0.09 (10↑ 0↓) ** | +0.02 ± 0.04 (8↑ 2↓) | -0.02 ± 0.05 (4↑ 6↓) |
| wsls - random | -0.02 ± 0.05 (6↑ 4↓) | +0.01 ± 0.04 (6↑ 4↓) | -0.02 ± 0.05 (2↑ 8↓) | +0.01 ± 0.06 (4↑ 6↓) | +0.01 ± 0.05 (6↑ 4↓) | +0.00 ± 0.05 (4↑ 6↓) | +0.01 ± 0.07 (4↑ 6↓) |

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 95.9 ± 0.3 | 93.9 ± 1.0 | 91.8 ± 1.6 | 93.0 ± 1.3 | 92.7 ± 1.3 | 94.6 ± 1.3 | 95.4 ± 0.8 |
| shuffled | 94.5 ± 0.8 | 90.3 ± 2.3 | 79.8 ± 2.6 | 75.9 ± 4.6 | 76.2 ± 6.3 | 94.5 ± 1.1 | 77.7 ± 5.9 |
| amnesia | 94.7 ± 0.7 | 90.5 ± 1.9 | 88.7 ± 2.2 | 87.0 ± 3.7 | 88.5 ± 5.3 | 94.7 ± 1.4 | 92.7 ± 2.6 |
| wsls | 96.0 ± 0.2 | 95.2 ± 0.6 | 94.5 ± 1.2 | 94.8 ± 0.5 | 94.3 ± 1.3 | 95.0 ± 0.9 | 95.5 ± 0.4 |
| random | 95.8 ± 0.3 | 94.5 ± 0.7 | 93.5 ± 1.6 | 93.5 ± 1.6 | 93.4 ± 2.4 | 94.8 ± 1.1 | 95.4 ± 0.6 |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 88.0 ± 0.9 | 80.0 ± 1.5 | 78.0 ± 2.0 | 76.2 ± 2.2 | 75.7 ± 3.0 | 73.0 ± 2.3 | 79.8 ± 1.3 |
| shuffled | 82.9 ± 2.5 | 75.1 ± 2.3 | 66.4 ± 2.2 | 60.0 ± 4.7 | 61.1 ± 6.1 | 73.6 ± 2.9 | 64.5 ± 3.5 |
| amnesia | 79.6 ± 1.5 | 71.7 ± 1.4 | 67.9 ± 2.7 | 69.2 ± 3.8 | 67.4 ± 5.0 | 73.7 ± 1.4 | 73.7 ± 3.3 |
| wsls | 88.8 ± 1.1 | 81.9 ± 1.6 | 78.7 ± 2.1 | 78.2 ± 1.9 | 76.2 ± 3.3 | 73.2 ± 2.1 | 81.2 ± 1.6 |
| random | 88.4 ± 1.0 | 81.7 ± 1.4 | 79.2 ± 2.3 | 79.0 ± 2.2 | 78.4 ± 3.1 | 72.9 ± 1.9 | 82.2 ± 2.6 |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 33.3 ± 0.9 | 31.6 ± 0.8 | 29.4 ± 0.9 | 29.0 ± 0.7 | 28.4 ± 0.6 | 29.1 ± 1.0 | 29.5 ± 0.8 |
| shuffled | 31.9 ± 0.5 | 29.5 ± 0.5 | 27.0 ± 1.1 | 24.1 ± 1.1 | 22.3 ± 2.5 | 28.9 ± 0.5 | 25.3 ± 1.0 |
| amnesia | 27.3 ± 0.8 | 25.2 ± 1.0 | 23.5 ± 1.0 | 24.4 ± 1.4 | 24.1 ± 2.5 | 28.2 ± 0.8 | 26.9 ± 1.1 |
| wsls | 32.0 ± 0.6 | 30.5 ± 0.7 | 28.8 ± 0.7 | 28.4 ± 0.9 | 28.7 ± 0.7 | 28.8 ± 0.8 | 30.1 ± 1.0 |
| random | 32.6 ± 0.6 | 31.0 ± 0.8 | 29.8 ± 1.2 | 29.4 ± 1.4 | 29.0 ± 1.1 | 29.2 ± 0.8 | 30.8 ± 0.7 |

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value - shuffled | +1.35 ± 0.82 (9↑ 0↓) ** | +3.55 ± 2.02 (10↑ 0↓) ** | +11.90 ± 2.71 (10↑ 0↓) ** | +17.15 ± 4.58 (10↑ 0↓) ** | +16.40 ± 5.92 (10↑ 0↓) ** | +0.10 ± 0.94 (5↑ 3↓) | +17.75 ± 6.21 (10↑ 0↓) ** |
| value - random | +0.10 ± 0.52 (3↑ 1↓) | -0.65 ± 1.40 (3↑ 6↓) | -1.70 ± 2.11 (3↑ 7↓) | -0.40 ± 1.76 (2↑ 6↓) | -0.75 ± 2.30 (2↑ 7↓) | -0.15 ± 1.18 (3↑ 4↓) | +0.00 ± 1.22 (4↑ 2↓) |
| value - wsls | -0.05 ± 0.37 (1↑ 1↓) | -1.25 ± 1.09 (1↑ 8↓) | -2.80 ± 1.64 (0↑ 10↓) ** | -1.70 ± 1.23 (0↑ 9↓) ** | -1.65 ± 1.29 (0↑ 8↓) | -0.40 ± 0.74 (2↑ 6↓) | -0.05 ± 0.93 (4↑ 4↓) |
| value - amnesia | +1.25 ± 0.86 (9↑ 1↓) ** | +3.45 ± 2.40 (9↑ 1↓) ** | +3.10 ± 2.62 (9↑ 1↓) ** | +6.05 ± 3.52 (10↑ 0↓) ** | +4.15 ± 4.98 (7↑ 2↓) | -0.05 ± 0.93 (4↑ 4↓) | +2.75 ± 2.79 (8↑ 0↓) |
| wsls - random | +0.15 ± 0.41 (3↑ 1↓) | +0.60 ± 0.84 (6↑ 1↓) | +1.10 ± 1.65 (7↑ 3↓) | +1.30 ± 1.51 (7↑ 2↓) | +0.90 ± 1.33 (7↑ 0↓) | +0.25 ± 1.01 (5↑ 2↓) | +0.05 ± 0.60 (4↑ 3↓) |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value - shuffled | +5.08 ± 2.06 (10↑ 0↓) ** | +4.88 ± 2.98 (9↑ 1↓) ** | +11.55 ± 3.16 (10↑ 0↓) ** | +16.20 ± 4.74 (10↑ 0↓) ** | +14.65 ± 6.12 (10↑ 0↓) ** | -0.57 ± 1.94 (4↑ 5↓) | +15.28 ± 3.20 (10↑ 0↓) ** |
| value - random | -0.40 ± 1.44 (4↑ 6↓) | -1.77 ± 2.08 (2↑ 7↓) | -1.23 ± 1.98 (2↑ 8↓) | -2.75 ± 2.55 (2↑ 8↓) | -2.70 ± 3.29 (2↑ 8↓) | +0.12 ± 3.07 (5↑ 3↓) | -2.45 ± 2.57 (1↑ 9↓) ** |
| value - wsls | -0.78 ± 1.29 (2↑ 7↓) | -1.95 ± 2.47 (1↑ 9↓) ** | -0.78 ± 3.47 (3↑ 7↓) | -2.00 ± 2.50 (3↑ 7↓) | -0.47 ± 3.52 (6↑ 4↓) | -0.17 ± 2.54 (6↑ 4↓) | -1.40 ± 1.63 (2↑ 8↓) |
| value - amnesia | +8.40 ± 1.67 (10↑ 0↓) ** | +8.30 ± 2.21 (10↑ 0↓) ** | +10.03 ± 3.07 (10↑ 0↓) ** | +7.08 ± 2.98 (10↑ 0↓) ** | +8.30 ± 6.27 (9↑ 1↓) ** | -0.72 ± 2.98 (3↑ 7↓) | +6.08 ± 2.64 (10↑ 0↓) ** |
| wsls - random | +0.38 ± 0.95 (7↑ 2↓) | +0.17 ± 1.91 (5↑ 4↓) | -0.45 ± 2.93 (5↑ 5↓) | -0.75 ± 2.56 (3↑ 7↓) | -2.23 ± 2.16 (2↑ 8↓) | +0.30 ± 2.34 (7↑ 3↓) | -1.05 ± 2.00 (3↑ 6↓) |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value - shuffled | +1.41 ± 0.95 (9↑ 1↓) ** | +2.07 ± 0.95 (10↑ 0↓) ** | +2.44 ± 1.38 (10↑ 0↓) ** | +4.96 ± 1.37 (10↑ 0↓) ** | +6.11 ± 2.29 (10↑ 0↓) ** | +0.17 ± 1.22 (5↑ 4↓) | +4.16 ± 0.96 (10↑ 0↓) ** |
| value - random | +0.74 ± 1.24 (8↑ 2↓) | +0.56 ± 0.93 (7↑ 2↓) | -0.37 ± 1.37 (4↑ 6↓) | -0.34 ± 1.37 (3↑ 7↓) | -0.60 ± 1.26 (2↑ 7↓) | -0.14 ± 1.13 (3↑ 5↓) | -1.26 ± 0.90 (2↑ 8↓) |
| value - wsls | +1.34 ± 0.71 (10↑ 0↓) ** | +1.04 ± 0.76 (10↑ 0↓) ** | +0.60 ± 0.99 (9↑ 1↓) ** | +0.59 ± 0.76 (7↑ 2↓) | -0.21 ± 1.08 (2↑ 7↓) | +0.29 ± 1.10 (7↑ 2↓) | -0.60 ± 1.28 (2↑ 8↓) |
| value - amnesia | +6.04 ± 0.65 (10↑ 0↓) ** | +6.34 ± 1.26 (10↑ 0↓) ** | +5.96 ± 1.60 (10↑ 0↓) ** | +4.58 ± 1.50 (10↑ 0↓) ** | +4.29 ± 2.53 (10↑ 0↓) ** | +0.87 ± 1.14 (7↑ 3↓) | +2.56 ± 1.74 (8↑ 2↓) |
| wsls - random | -0.61 ± 0.99 (4↑ 6↓) | -0.49 ± 0.71 (3↑ 7↓) | -0.97 ± 0.84 (1↑ 8↓) | -0.93 ± 1.41 (2↑ 8↓) | -0.39 ± 0.89 (3↑ 7↓) | -0.42 ± 1.00 (3↑ 7↓) | -0.66 ± 0.93 (1↑ 9↓) ** |

- `value - random`, food: `**` at 8 persons in s75 and s95, 8 of 10 in s1;
  nothing at 16 persons; at 64 persons one `**`, in the world where nothing
  can be predicted (+0.06 of 2.1), which I take for chance.
- `value - wsls`: no `**` on food at 8 and 16 persons. On survival `wsls` is
  ahead at 8 persons (s75, s95) and at 16 persons in s0 and `value` at 64 persons in the three least
  predictable worlds (+0.6 to +1.3 points).
- `vis` (food seen from anywhere) and, at 16 and 64 persons, `last` (food
  never perishes): all five within 0.2 food of each other. Memory of where
  food falls is worth nothing when food can be seen or waits.
- `value - shuffled` and `value - amnesia`: `**` nearly everywhere outside
  `vis`, including `iid`. See "two controls do not control" above.

Time shuffled (the same blocks, order destroyed), food:

| food, 8 persons | in order | shuffled in time | in order - shuffled |
| --- | --- | --- | --- |
| s75 value | 14.45 ± 0.34 | 13.85 ± 0.25 | +0.60 ± 0.44 (9↑ 1↓) ** |
| s75 random | 14.09 ± 0.35 | 13.90 ± 0.28 | +0.19 ± 0.54 (6↑ 4↓) |
| s75 wsls | 14.61 ± 0.36 | 14.21 ± 0.28 | +0.40 ± 0.37 (9↑ 1↓) ** |
| s75 value - random | +0.36 ± 0.42 (9↑ 1↓) ** | -0.05 ± 0.22 (3↑ 7↓) |  |
| s95 value | 15.06 ± 0.20 | 14.36 ± 0.31 | +0.70 ± 0.31 (10↑ 0↓) ** |
| s95 random | 14.13 ± 0.38 | 14.06 ± 0.58 | +0.08 ± 0.58 (5↑ 5↓) |
| s95 wsls | 14.84 ± 0.39 | 14.35 ± 0.50 | +0.49 ± 0.31 (10↑ 0↓) ** |
| s95 value - random | +0.92 ± 0.36 (10↑ 0↓) ** | +0.30 ± 0.46 (7↑ 3↓) |  |

| food, 16 persons | in order | shuffled in time | in order - shuffled |
| --- | --- | --- | --- |
| s75 value | 8.15 ± 0.21 | 8.28 ± 0.14 | -0.13 ± 0.27 (3↑ 7↓) |
| s75 random | 8.16 ± 0.20 | 8.17 ± 0.22 | -0.01 ± 0.27 (4↑ 6↓) |
| s75 wsls | 8.22 ± 0.18 | 8.39 ± 0.21 | -0.16 ± 0.32 (4↑ 6↓) |
| s75 value - random | -0.01 ± 0.22 (4↑ 6↓) | +0.11 ± 0.21 (7↑ 3↓) |  |
| s95 value | 8.32 ± 0.16 | 8.24 ± 0.21 | +0.08 ± 0.30 (7↑ 3↓) |
| s95 random | 8.20 ± 0.19 | 8.15 ± 0.17 | +0.05 ± 0.33 (6↑ 4↓) |
| s95 wsls | 8.35 ± 0.21 | 8.34 ± 0.21 | +0.01 ± 0.36 (5↑ 5↓) |
| s95 value - random | +0.12 ± 0.16 (7↑ 3↓) | +0.09 ± 0.19 (7↑ 3↓) |  |

| food, 64 persons | in order | shuffled in time | in order - shuffled |
| --- | --- | --- | --- |
| s75 value | 2.11 ± 0.05 | 2.12 ± 0.05 | -0.01 ± 0.06 (5↑ 5↓) |
| s75 random | 2.13 ± 0.03 | 2.10 ± 0.04 | +0.03 ± 0.04 (8↑ 2↓) |
| s75 wsls | 2.11 ± 0.04 | 2.11 ± 0.06 | +0.00 ± 0.09 (4↑ 6↓) |
| s75 value - random | -0.02 ± 0.06 (4↑ 6↓) | +0.02 ± 0.06 (6↑ 4↓) |  |
| s95 value | 2.14 ± 0.04 | 2.14 ± 0.05 | +0.01 ± 0.06 (4↑ 6↓) |
| s95 random | 2.11 ± 0.05 | 2.10 ± 0.06 | +0.02 ± 0.08 (5↑ 5↓) |
| s95 wsls | 2.12 ± 0.05 | 2.13 ± 0.05 | -0.01 ± 0.05 (4↑ 6↓) |
| s95 value - random | +0.03 ± 0.06 (6↑ 4↓) | +0.04 ± 0.06 (8↑ 2↓) |  |

At 8 persons `value` and `wsls` lose 0.4-0.7 food when the order is
destroyed (9 or 10 of 10), `random` loses nothing, and the advantage of
`value` over `random` is gone at s75 and reduced to 7 of 10 seeds at s95. At
16 and 64 persons there was no advantage to remove.

How mobile they are, and whether the match holds (changes of patch in % of
decisions; `random` is set to `value`'s rate; overrides in % of ticks for
`home` and `jitter`):

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 63 ± 2 | 65 ± 1 | 58 ± 1 | 55 ± 1 | 56 ± 2 | 55 ± 6 | 59 ± 1 |
| shuffled | 10 ± 1 | 11 ± 1 | 9 ± 1 | 8 ± 1 | 7 ± 2 | 27 ± 2 | 8 ± 1 |
| amnesia | 64 ± 2 | 68 ± 2 | 63 ± 2 | 62 ± 2 | 61 ± 4 | 70 ± 2 | 66 ± 3 |
| wsls | 65 ± 2 | 68 ± 2 | 64 ± 1 | 63 ± 2 | 61 ± 4 | 72 ± 4 | 62 ± 2 |
| random | 63 ± 2 | 65 ± 1 | 58 ± 1 | 55 ± 2 | 57 ± 2 | 56 ± 7 | 59 ± 2 |
| home | 23 ± 4 | 31 ± 7 | 29 ± 8 | 27 ± 5 | 21 ± 6 | 41 ± 6 | 37 ± 8 |
| jitter | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 54 ± 1 | 59 ± 1 | 54 ± 1 | 52 ± 1 | 52 ± 2 | 51 ± 3 | 53 ± 1 |
| shuffled | 9 ± 1 | 9 ± 0 | 8 ± 0 | 7 ± 1 | 7 ± 1 | 21 ± 1 | 7 ± 1 |
| amnesia | 59 ± 1 | 62 ± 1 | 59 ± 1 | 57 ± 2 | 57 ± 4 | 62 ± 2 | 60 ± 2 |
| wsls | 59 ± 1 | 63 ± 1 | 61 ± 1 | 60 ± 1 | 59 ± 3 | 67 ± 3 | 59 ± 2 |
| random | 55 ± 1 | 59 ± 1 | 54 ± 1 | 52 ± 1 | 52 ± 2 | 51 ± 5 | 54 ± 1 |
| home | 22 ± 2 | 23 ± 2 | 23 ± 3 | 23 ± 3 | 20 ± 6 | 39 ± 5 | 37 ± 6 |
| jitter | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 42 ± 1 | 44 ± 0 | 40 ± 1 | 39 ± 1 | 38 ± 1 | 36 ± 1 | 39 ± 1 |
| shuffled | 6 ± 0 | 6 ± 0 | 6 ± 0 | 5 ± 0 | 4 ± 0 | 11 ± 1 | 5 ± 0 |
| amnesia | 39 ± 1 | 39 ± 1 | 37 ± 1 | 35 ± 1 | 35 ± 2 | 36 ± 1 | 39 ± 1 |
| wsls | 61 ± 1 | 64 ± 1 | 62 ± 1 | 62 ± 1 | 61 ± 2 | 65 ± 2 | 61 ± 1 |
| random | 42 ± 1 | 44 ± 1 | 40 ± 1 | 39 ± 1 | 38 ± 1 | 36 ± 1 | 39 ± 1 |
| home | 28 ± 2 | 27 ± 2 | 26 ± 2 | 26 ± 1 | 24 ± 2 | 38 ± 3 | 29 ± 1 |
| jitter | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 | 35 ± 0 |

Cells walked per person per period differ by at most 3 between `value`,
`wsls` and `random` in every cell (script output, "steps").

### B. Prediction, time in rich patches, food lost

Prediction score (1 = chance, 4 = all right), 8 and 64 persons:

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 1.00 ± 0.00 | 0.99 ± 0.05 | 1.24 ± 0.13 | 1.64 ± 0.22 | 1.76 ± 0.43 | 2.00 ± 0.22 | 1.44 ± 0.13 |
| keeper | 1.00 ± 0.00 | 1.01 ± 0.03 | 1.30 ± 0.05 | 1.60 ± 0.11 | 1.55 ± 0.40 | 1.88 ± 0.17 | 1.62 ± 0.10 |
| seeker | 1.00 ± 0.00 | 0.99 ± 0.04 | 1.26 ± 0.11 | 1.79 ± 0.25 | 2.50 ± 0.31 | 2.00 ± 0.16 | 1.64 ± 0.15 |
| both | 1.00 ± 0.00 | 0.99 ± 0.04 | 1.31 ± 0.08 | 1.78 ± 0.17 | 1.90 ± 0.39 | 1.91 ± 0.13 | 1.65 ± 0.09 |
| home | 1.00 ± 0.01 | 1.00 ± 0.02 | 1.17 ± 0.08 | 1.38 ± 0.19 | 1.52 ± 0.53 | 1.28 ± 0.26 | 1.40 ± 0.18 |
| jitter | 1.00 ± 0.01 | 0.98 ± 0.03 | 1.32 ± 0.08 | 1.80 ± 0.20 | 2.46 ± 0.29 | 2.01 ± 0.26 | 1.69 ± 0.25 |
| value | 1.00 ± 0.00 | 0.99 ± 0.03 | 1.23 ± 0.04 | 1.40 ± 0.06 | 1.47 ± 0.16 | 1.71 ± 0.10 | 1.35 ± 0.08 |
| shuffled | 1.00 ± 0.01 | 1.00 ± 0.04 | 1.02 ± 0.06 | 0.95 ± 0.10 | 0.94 ± 0.17 | 1.02 ± 0.06 | 0.96 ± 0.12 |
| amnesia | 1.00 ± 0.00 | 0.99 ± 0.03 | 1.24 ± 0.05 | 1.43 ± 0.15 | 1.44 ± 0.32 | 1.60 ± 0.08 | 1.36 ± 0.13 |
| wsls | 1.00 ± 0.00 | 0.99 ± 0.03 | 1.38 ± 0.10 | 2.02 ± 0.21 | 2.40 ± 0.22 | 1.99 ± 0.15 | 1.95 ± 0.14 |
| random | 1.00 ± 0.00 | 0.98 ± 0.04 | 1.47 ± 0.16 | 2.45 ± 0.23 | 3.18 ± 0.11 | 2.07 ± 0.19 | 2.36 ± 0.27 |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 1.00 ± 0.00 | 1.00 ± 0.03 | 1.20 ± 0.07 | 1.46 ± 0.11 | 1.68 ± 0.27 | 1.63 ± 0.14 | 1.37 ± 0.10 |
| keeper | 1.00 ± 0.00 | 1.00 ± 0.03 | 1.28 ± 0.07 | 1.65 ± 0.14 | 1.57 ± 0.35 | 1.60 ± 0.10 | 1.53 ± 0.11 |
| seeker | 1.00 ± 0.00 | 1.01 ± 0.02 | 1.24 ± 0.06 | 1.74 ± 0.19 | 2.25 ± 0.15 | 1.71 ± 0.09 | 1.65 ± 0.15 |
| both | 1.00 ± 0.00 | 1.01 ± 0.03 | 1.27 ± 0.06 | 1.72 ± 0.12 | 1.84 ± 0.32 | 1.66 ± 0.12 | 1.62 ± 0.14 |
| home | 1.00 ± 0.00 | 0.99 ± 0.04 | 1.19 ± 0.10 | 1.45 ± 0.17 | 1.49 ± 0.40 | 1.45 ± 0.12 | 1.35 ± 0.11 |
| jitter | 1.00 ± 0.00 | 1.00 ± 0.02 | 1.23 ± 0.08 | 1.66 ± 0.17 | 2.11 ± 0.21 | 1.66 ± 0.09 | 1.60 ± 0.18 |
| value | 1.00 ± 0.00 | 0.99 ± 0.02 | 1.21 ± 0.09 | 1.37 ± 0.05 | 1.49 ± 0.10 | 1.46 ± 0.03 | 1.37 ± 0.04 |
| shuffled | 1.00 ± 0.00 | 1.01 ± 0.02 | 1.10 ± 0.04 | 1.11 ± 0.05 | 1.19 ± 0.13 | 1.07 ± 0.07 | 1.15 ± 0.04 |
| amnesia | 1.00 ± 0.01 | 1.01 ± 0.05 | 1.23 ± 0.09 | 1.40 ± 0.20 | 1.50 ± 0.37 | 1.50 ± 0.13 | 1.38 ± 0.16 |
| wsls | 1.00 ± 0.00 | 0.99 ± 0.03 | 1.31 ± 0.10 | 1.75 ± 0.13 | 2.03 ± 0.08 | 1.75 ± 0.11 | 1.71 ± 0.12 |
| random | 1.00 ± 0.00 | 0.99 ± 0.02 | 1.35 ± 0.11 | 2.11 ± 0.22 | 2.67 ± 0.06 | 1.83 ± 0.12 | 2.05 ± 0.20 |

Time shuffled, 8 persons:

| predict, 8 persons | in order | shuffled in time | in order - shuffled |
| --- | --- | --- | --- |
| s75 value | 1.23 ± 0.04 | 1.01 ± 0.04 | +0.22 ± 0.05 (10↑ 0↓) ** |
| s75 random | 1.47 ± 0.16 | 1.08 ± 0.03 | +0.39 ± 0.15 (10↑ 0↓) ** |
| s75 wsls | 1.38 ± 0.10 | 1.08 ± 0.05 | +0.31 ± 0.08 (10↑ 0↓) ** |
| s75 value - random | -0.24 ± 0.15 (0↑ 10↓) ** | -0.07 ± 0.03 (0↑ 10↓) ** |  |
| s95 value | 1.40 ± 0.06 | 1.09 ± 0.04 | +0.31 ± 0.08 (10↑ 0↓) ** |
| s95 random | 2.45 ± 0.23 | 1.56 ± 0.23 | +0.90 ± 0.15 (10↑ 0↓) ** |
| s95 wsls | 2.02 ± 0.21 | 1.39 ± 0.18 | +0.63 ± 0.13 (10↑ 0↓) ** |
| s95 value - random | -1.06 ± 0.27 (0↑ 10↓) ** | -0.47 ± 0.19 (0↑ 10↓) ** |  |

After the shuffle the score at s95 stays above 1 for the movers: with a
stay of 0.95 a run has only a handful of different rich sets, so a patch
that is often rich remains a better guess. The shuffle destroys "the next
block is like this one", not "some patches are rich more often".

Share of person-ticks spent in a rich patch (%; 19 = where a random point
is), 8 and 64 persons:

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 19 ± 0 | 26 ± 1 | 44 ± 2 | 53 ± 2 | 53 ± 3 | 50 ± 4 | 48 ± 2 |
| shuffled | 19 ± 0 | 23 ± 1 | 22 ± 2 | 19 ± 2 | 21 ± 8 | 43 ± 3 | 21 ± 2 |
| amnesia | 19 ± 0 | 26 ± 2 | 41 ± 2 | 46 ± 4 | 49 ± 8 | 47 ± 3 | 43 ± 4 |
| wsls | 19 ± 0 | 26 ± 1 | 35 ± 2 | 39 ± 2 | 41 ± 2 | 45 ± 2 | 38 ± 2 |
| random | 19 ± 0 | 24 ± 1 | 26 ± 1 | 26 ± 1 | 26 ± 4 | 43 ± 2 | 26 ± 2 |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| value | 19 ± 0 | 22 ± 0 | 33 ± 1 | 38 ± 1 | 39 ± 1 | 39 ± 2 | 38 ± 1 |
| shuffled | 19 ± 0 | 20 ± 1 | 17 ± 1 | 12 ± 1 | 11 ± 3 | 32 ± 2 | 12 ± 1 |
| amnesia | 19 ± 0 | 21 ± 1 | 29 ± 3 | 33 ± 6 | 33 ± 11 | 37 ± 2 | 32 ± 5 |
| wsls | 19 ± 0 | 21 ± 0 | 27 ± 1 | 30 ± 1 | 32 ± 3 | 35 ± 3 | 30 ± 1 |
| random | 19 ± 0 | 20 ± 0 | 20 ± 1 | 20 ± 1 | 20 ± 3 | 33 ± 3 | 20 ± 1 |

Food that perished, % of food spawned:

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 62 ± 7 | 61 ± 5 | 54 ± 8 | 46 ± 10 | 39 ± 8 | 13 ± 13 | 0 ± 0 |
| value | 26 ± 1 | 22 ± 2 | 19 ± 2 | 16 ± 1 | 16 ± 2 | 4 ± 1 | 0 ± 0 |
| shuffled | 33 ± 2 | 26 ± 2 | 32 ± 3 | 34 ± 5 | 31 ± 9 | 5 ± 1 | 0 ± 0 |
| amnesia | 34 ± 2 | 30 ± 3 | 27 ± 3 | 26 ± 3 | 23 ± 7 | 4 ± 1 | 0 ± 0 |
| wsls | 26 ± 1 | 20 ± 1 | 18 ± 2 | 16 ± 2 | 16 ± 3 | 5 ± 1 | 0 ± 0 |
| random | 26 ± 1 | 21 ± 2 | 21 ± 1 | 20 ± 2 | 20 ± 5 | 5 ± 1 | 0 ± 0 |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 43 ± 7 | 40 ± 8 | 38 ± 13 | 29 ± 6 | 23 ± 5 | 5 ± 9 | 0 ± 0 |
| value | 9 ± 1 | 8 ± 1 | 7 ± 1 | 6 ± 1 | 7 ± 1 | 1 ± 0 | 0 ± 0 |
| shuffled | 15 ± 2 | 12 ± 2 | 15 ± 2 | 17 ± 2 | 15 ± 5 | 1 ± 0 | 0 ± 0 |
| amnesia | 18 ± 1 | 18 ± 2 | 15 ± 2 | 13 ± 2 | 14 ± 4 | 1 ± 0 | 0 ± 0 |
| wsls | 10 ± 1 | 8 ± 1 | 7 ± 1 | 6 ± 1 | 6 ± 1 | 1 ± 0 | 0 ± 0 |
| random | 11 ± 1 | 8 ± 1 | 9 ± 1 | 8 ± 1 | 9 ± 2 | 1 ± 0 | 0 ± 0 |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 36 ± 2 | 33 ± 5 | 27 ± 2 | 18 ± 2 | 16 ± 1 | 2 ± 1 | 0 ± 0 |
| value | 5 ± 0 | 4 ± 1 | 4 ± 1 | 3 ± 0 | 3 ± 0 | 0 ± 0 | 0 ± 0 |
| shuffled | 7 ± 0 | 7 ± 1 | 8 ± 2 | 10 ± 2 | 10 ± 5 | 0 ± 0 | 0 ± 0 |
| amnesia | 16 ± 2 | 16 ± 2 | 14 ± 1 | 11 ± 1 | 10 ± 2 | 0 ± 0 | 0 ± 0 |
| wsls | 7 ± 0 | 6 ± 0 | 5 ± 1 | 4 ± 1 | 4 ± 0 | 0 ± 0 | 0 ± 0 |
| random | 7 ± 1 | 5 ± 0 | 5 ± 1 | 5 ± 1 | 5 ± 1 | 0 ± 0 | 0 ± 0 |

- Prediction follows mobility, not use: `random` best, then `wsls`, then
  `value`; the genome-driven arms that move more (`seeker`, `jitter`) know
  more than the bare genome (`brain`).
- `value` is in a rich patch about twice as often as `random` and eats 0 to
  6% more.

### C. Reflexes of phase 19 against a random override and home attraction

Frozen evolved genomes; `keeper`, `seeker`, `both` are the temperament
reflexes on top, `home` and `jitter` the comparisons. 8 and 16 persons:

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 6.79 ± 1.21 | 7.05 ± 0.91 | 8.07 ± 1.43 | 9.42 ± 1.77 | 10.74 ± 1.31 | 15.49 ± 2.35 | 7.08 ± 2.72 |
| keeper | 7.67 ± 1.64 | 7.58 ± 1.03 | 6.97 ± 1.15 | 7.27 ± 1.55 | 12.37 ± 1.48 | 12.14 ± 2.67 | 6.96 ± 3.85 |
| seeker | 7.22 ± 1.27 | 7.89 ± 0.99 | 7.93 ± 1.32 | 8.10 ± 1.38 | 8.95 ± 1.30 | 15.71 ± 2.29 | 9.32 ± 3.72 |
| both | 8.17 ± 1.14 | 7.67 ± 1.13 | 7.39 ± 1.18 | 7.58 ± 1.88 | 11.60 ± 1.42 | 12.22 ± 2.64 | 9.82 ± 5.07 |
| home | 3.91 ± 0.88 | 4.34 ± 0.62 | 4.15 ± 0.83 | 4.86 ± 1.25 | 9.48 ± 1.81 | 4.05 ± 1.29 | 1.29 ± 0.41 |
| jitter | 8.45 ± 1.47 | 8.37 ± 1.35 | 9.29 ± 1.36 | 9.74 ± 1.72 | 10.91 ± 1.25 | 15.08 ± 2.34 | 11.77 ± 4.66 |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 5.03 ± 0.70 | 5.27 ± 0.73 | 6.52 ± 3.68 | 6.38 ± 0.65 | 6.79 ± 0.42 | 8.43 ± 0.77 | 8.78 ± 0.20 |
| keeper | 7.09 ± 3.90 | 5.63 ± 0.70 | 6.63 ± 4.05 | 5.45 ± 0.42 | 7.10 ± 0.47 | 8.04 ± 1.24 | 8.68 ± 0.73 |
| seeker | 5.27 ± 0.59 | 5.75 ± 0.81 | 6.52 ± 3.55 | 5.70 ± 0.74 | 5.43 ± 0.88 | 8.55 ± 0.59 | 8.68 ± 0.28 |
| both | 6.13 ± 0.49 | 5.82 ± 0.75 | 6.61 ± 3.86 | 5.77 ± 0.31 | 7.86 ± 2.32 | 7.50 ± 0.63 | 8.78 ± 0.41 |
| home | 3.61 ± 0.43 | 3.52 ± 0.49 | 4.60 ± 4.10 | 3.68 ± 0.75 | 6.98 ± 3.57 | 4.31 ± 1.10 | 3.57 ± 0.97 |
| jitter | 5.99 ± 0.68 | 5.90 ± 0.83 | 7.41 ± 4.20 | 6.68 ± 0.60 | 6.82 ± 0.90 | 8.95 ± 0.98 | 8.85 ± 0.24 |

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| keeper - brain | +0.88 ± 0.95 (8↑ 2↓) | +0.53 ± 0.78 (6↑ 4↓) | -1.10 ± 0.68 (0↑ 10↓) ** | -2.15 ± 2.23 (1↑ 9↓) ** | +1.63 ± 1.27 (9↑ 1↓) ** | -3.35 ± 0.57 (0↑ 10↓) ** | -0.12 ± 2.74 (4↑ 6↓) |
| seeker - brain | +0.43 ± 0.50 (9↑ 1↓) ** | +0.85 ± 0.64 (9↑ 1↓) ** | -0.14 ± 0.77 (4↑ 6↓) | -1.32 ± 1.59 (2↑ 8↓) | -1.79 ± 0.63 (0↑ 10↓) ** | +0.23 ± 0.34 (8↑ 2↓) | +2.24 ± 2.04 (9↑ 1↓) ** |
| both - brain | +1.38 ± 0.57 (10↑ 0↓) ** | +0.62 ± 0.57 (9↑ 1↓) ** | -0.68 ± 0.76 (3↑ 7↓) | -1.84 ± 2.21 (3↑ 7↓) | +0.86 ± 1.25 (7↑ 3↓) | -3.26 ± 0.73 (0↑ 10↓) ** | +2.74 ± 3.22 (8↑ 1↓) |
| home - brain | -2.88 ± 0.94 (0↑ 10↓) ** | -2.71 ± 0.81 (0↑ 10↓) ** | -3.91 ± 1.24 (0↑ 10↓) ** | -4.56 ± 1.92 (0↑ 10↓) ** | -1.26 ± 1.66 (3↑ 7↓) | -11.44 ± 2.38 (0↑ 10↓) ** | -5.79 ± 2.77 (0↑ 10↓) ** |
| jitter - brain | +1.66 ± 0.60 (10↑ 0↓) ** | +1.32 ± 0.72 (10↑ 0↓) ** | +1.22 ± 1.40 (8↑ 2↓) | +0.32 ± 1.74 (6↑ 4↓) | +0.17 ± 0.73 (6↑ 4↓) | -0.41 ± 0.26 (1↑ 9↓) ** | +4.69 ± 3.21 (9↑ 1↓) ** |
| keeper - home | +3.76 ± 1.16 (10↑ 0↓) ** | +3.24 ± 0.78 (10↑ 0↓) ** | +2.81 ± 1.16 (10↑ 0↓) ** | +2.41 ± 1.35 (10↑ 0↓) ** | +2.88 ± 1.32 (10↑ 0↓) ** | +8.09 ± 2.68 (10↑ 0↓) ** | +5.67 ± 3.96 (10↑ 0↓) ** |
| keeper - jitter | -0.78 ± 0.98 (3↑ 7↓) | -0.79 ± 0.94 (2↑ 8↓) | -2.32 ± 1.61 (0↑ 10↓) ** | -2.47 ± 1.66 (1↑ 9↓) ** | +1.46 ± 1.44 (9↑ 1↓) ** | -2.94 ± 0.68 (0↑ 10↓) ** | -4.81 ± 2.91 (0↑ 10↓) ** |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| keeper - brain | +2.06 ± 4.16 (9↑ 1↓) ** | +0.36 ± 0.29 (9↑ 1↓) ** | +0.11 ± 0.94 (5↑ 5↓) | -0.92 ± 0.69 (1↑ 9↓) ** | +0.31 ± 0.38 (8↑ 2↓) | -0.39 ± 1.98 (1↑ 9↓) ** | -0.11 ± 0.69 (6↑ 4↓) |
| seeker - brain | +0.24 ± 0.31 (7↑ 3↓) | +0.48 ± 0.50 (9↑ 1↓) ** | -0.00 ± 0.57 (6↑ 4↓) | -0.68 ± 0.75 (1↑ 9↓) ** | -1.36 ± 0.70 (0↑ 10↓) ** | +0.12 ± 0.20 (8↑ 2↓) | -0.10 ± 0.21 (3↑ 7↓) |
| both - brain | +1.09 ± 0.84 (10↑ 0↓) ** | +0.54 ± 0.38 (10↑ 0↓) ** | +0.09 ± 0.76 (5↑ 5↓) | -0.61 ± 0.53 (1↑ 9↓) ** | +1.07 ± 2.55 (8↑ 2↓) | -0.93 ± 0.35 (0↑ 10↓) ** | -0.00 ± 0.37 (6↑ 3↓) |
| home - brain | -1.42 ± 0.65 (0↑ 10↓) ** | -1.76 ± 0.47 (0↑ 10↓) ** | -1.92 ± 1.00 (0↑ 10↓) ** | -2.70 ± 0.91 (0↑ 10↓) ** | +0.19 ± 3.47 (2↑ 8↓) | -4.13 ± 1.19 (0↑ 10↓) ** | -5.21 ± 0.94 (0↑ 10↓) ** |
| jitter - brain | +0.96 ± 0.44 (10↑ 0↓) ** | +0.63 ± 0.33 (10↑ 0↓) ** | +0.89 ± 0.98 (8↑ 2↓) | +0.30 ± 0.37 (8↑ 2↓) | +0.03 ± 0.80 (4↑ 6↓) | +0.52 ± 1.73 (5↑ 5↓) | +0.06 ± 0.14 (8↑ 2↓) |
| keeper - home | +3.48 ± 3.67 (10↑ 0↓) ** | +2.11 ± 0.42 (10↑ 0↓) ** | +2.03 ± 0.22 (10↑ 0↓) ** | +1.78 ± 0.53 (10↑ 0↓) ** | +0.12 ± 3.41 (9↑ 1↓) ** | +3.74 ± 1.77 (10↑ 0↓) ** | +5.10 ± 1.25 (10↑ 0↓) ** |
| keeper - jitter | +1.10 ± 3.95 (6↑ 4↓) | -0.27 ± 0.40 (2↑ 8↓) | -0.79 ± 0.45 (0↑ 10↓) ** | -1.22 ± 0.58 (0↑ 10↓) ** | +0.29 ± 0.74 (7↑ 3↓) | -0.91 ± 0.37 (0↑ 10↓) ** | -0.17 ± 0.61 (5↑ 5↓) |

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 70.2 ± 12.2 | 58.2 ± 6.8 | 54.8 ± 8.4 | 59.8 ± 8.2 | 65.6 ± 9.8 | 77.7 ± 9.5 | 49.2 ± 15.7 |
| keeper | 78.5 ± 13.4 | 71.4 ± 6.8 | 60.5 ± 6.0 | 57.7 ± 8.4 | 77.2 ± 6.0 | 76.0 ± 9.6 | 56.1 ± 20.6 |
| seeker | 74.2 ± 13.3 | 64.8 ± 6.3 | 55.8 ± 7.8 | 58.0 ± 7.8 | 61.1 ± 7.7 | 77.4 ± 8.5 | 62.1 ± 16.8 |
| both | 82.4 ± 9.2 | 72.0 ± 5.7 | 65.3 ± 7.9 | 64.3 ± 8.9 | 78.6 ± 6.1 | 79.0 ± 8.3 | 67.1 ± 22.2 |
| home | 54.4 ± 11.4 | 48.7 ± 6.0 | 42.4 ± 7.4 | 41.0 ± 7.9 | 64.5 ± 10.7 | 40.6 ± 8.8 | 16.9 ± 5.2 |
| jitter | 78.0 ± 12.4 | 65.2 ± 7.6 | 62.9 ± 7.8 | 63.7 ± 8.9 | 67.1 ± 8.8 | 78.2 ± 11.2 | 65.3 ± 17.0 |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 56.7 ± 10.8 | 46.9 ± 9.2 | 44.1 ± 11.5 | 45.1 ± 7.0 | 49.6 ± 7.9 | 61.3 ± 11.2 | 61.8 ± 4.3 |
| keeper | 67.4 ± 6.0 | 59.2 ± 7.5 | 50.4 ± 7.8 | 50.1 ± 4.1 | 54.6 ± 5.2 | 59.4 ± 7.0 | 65.5 ± 5.1 |
| seeker | 60.0 ± 8.7 | 52.1 ± 10.0 | 46.2 ± 10.3 | 43.0 ± 7.5 | 41.0 ± 9.8 | 60.1 ± 8.3 | 63.0 ± 4.1 |
| both | 70.8 ± 4.3 | 61.1 ± 7.2 | 55.0 ± 7.3 | 52.9 ± 4.4 | 58.0 ± 6.4 | 63.5 ± 6.3 | 69.7 ± 5.2 |
| home | 50.8 ± 7.0 | 42.5 ± 6.4 | 35.4 ± 8.1 | 34.4 ± 5.7 | 45.6 ± 8.5 | 40.7 ± 7.3 | 37.1 ± 7.0 |
| jitter | 65.5 ± 8.3 | 54.3 ± 8.6 | 51.1 ± 9.4 | 51.1 ± 6.3 | 49.5 ± 7.9 | 64.1 ± 9.0 | 64.5 ± 5.1 |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 21.2 ± 1.3 | 20.3 ± 3.8 | 20.2 ± 3.4 | 20.3 ± 1.1 | 19.9 ± 1.0 | 24.2 ± 3.7 | 24.7 ± 1.2 |
| keeper | 21.6 ± 2.0 | 21.0 ± 3.0 | 20.6 ± 3.8 | 19.3 ± 1.9 | 20.2 ± 1.5 | 23.1 ± 3.8 | 26.0 ± 1.9 |
| seeker | 22.0 ± 1.8 | 21.7 ± 3.0 | 20.5 ± 2.8 | 19.1 ± 1.4 | 20.1 ± 1.4 | 24.1 ± 2.8 | 25.5 ± 1.1 |
| both | 21.6 ± 1.1 | 21.9 ± 3.1 | 21.0 ± 3.1 | 19.7 ± 2.0 | 21.2 ± 1.7 | 23.6 ± 2.7 | 26.9 ± 2.4 |
| home | 16.2 ± 1.5 | 17.5 ± 3.4 | 16.7 ± 4.2 | 15.3 ± 1.6 | 18.6 ± 1.6 | 18.6 ± 5.2 | 25.9 ± 1.6 |
| jitter | 24.2 ± 1.5 | 22.9 ± 3.1 | 21.7 ± 2.8 | 21.8 ± 1.5 | 22.0 ± 1.3 | 24.9 ± 2.9 | 26.5 ± 2.0 |

| 8 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| keeper - brain | +8.20 ± 5.82 (9↑ 1↓) ** | +13.20 ± 6.18 (10↑ 0↓) ** | +5.65 ± 3.96 (8↑ 1↓) | -2.10 ± 10.71 (4↑ 5↓) | +11.65 ± 5.76 (10↑ 0↓) ** | -1.75 ± 4.06 (4↑ 5↓) | +6.95 ± 13.76 (7↑ 3↓) |
| seeker - brain | +3.95 ± 3.69 (7↑ 1↓) | +6.55 ± 3.30 (9↑ 1↓) ** | +1.00 ± 3.21 (5↑ 4↓) | -1.75 ± 5.28 (4↑ 5↓) | -4.50 ± 7.09 (3↑ 7↓) | -0.30 ± 2.75 (3↑ 5↓) | +12.95 ± 7.65 (10↑ 0↓) ** |
| both - brain | +12.15 ± 4.52 (10↑ 0↓) ** | +13.75 ± 4.33 (10↑ 0↓) ** | +10.50 ± 3.85 (10↑ 0↓) ** | +4.55 ± 12.50 (6↑ 4↓) | +13.00 ± 7.49 (9↑ 1↓) ** | +1.25 ± 4.63 (7↑ 3↓) | +17.90 ± 16.52 (9↑ 1↓) ** |
| home - brain | -15.90 ± 9.17 (0↑ 10↓) ** | -9.50 ± 4.96 (0↑ 10↓) ** | -12.40 ± 5.55 (0↑ 10↓) ** | -18.85 ± 12.36 (1↑ 9↓) ** | -1.15 ± 9.42 (6↑ 4↓) | -37.10 ± 11.23 (0↑ 10↓) ** | -32.35 ± 15.21 (0↑ 10↓) ** |
| jitter - brain | +7.75 ± 2.87 (10↑ 0↓) ** | +7.00 ± 3.61 (10↑ 0↓) ** | +8.10 ± 4.67 (9↑ 1↓) ** | +3.90 ± 6.62 (8↑ 2↓) | +1.50 ± 3.83 (6↑ 2↓) | +0.45 ± 2.30 (7↑ 3↓) | +16.10 ± 11.79 (9↑ 1↓) ** |
| keeper - home | +24.10 ± 7.50 (10↑ 0↓) ** | +22.70 ± 6.13 (10↑ 0↓) ** | +18.05 ± 3.80 (10↑ 0↓) ** | +16.75 ± 10.15 (10↑ 0↓) ** | +12.80 ± 7.52 (10↑ 0↓) ** | +35.35 ± 12.15 (10↑ 0↓) ** | +39.30 ± 20.88 (10↑ 0↓) ** |
| keeper - jitter | +0.45 ± 6.26 (7↑ 3↓) | +6.20 ± 6.13 (8↑ 1↓) | -2.45 ± 5.12 (3↑ 6↓) | -6.00 ± 9.38 (2↑ 7↓) | +10.15 ± 6.50 (10↑ 0↓) ** | -2.20 ± 4.34 (4↑ 6↓) | -9.15 ± 8.66 (2↑ 8↓) |

| 16 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| keeper - brain | +10.72 ± 8.32 (9↑ 1↓) ** | +12.28 ± 3.37 (10↑ 0↓) ** | +6.25 ± 6.29 (8↑ 2↓) | +5.03 ± 6.99 (7↑ 3↓) | +4.97 ± 7.07 (7↑ 3↓) | -1.88 ± 6.29 (3↑ 7↓) | +3.73 ± 6.23 (7↑ 3↓) |
| seeker - brain | +3.38 ± 4.42 (7↑ 3↓) | +5.17 ± 4.50 (9↑ 1↓) ** | +2.05 ± 4.45 (7↑ 2↓) | -2.10 ± 7.01 (5↑ 5↓) | -8.60 ± 6.14 (1↑ 9↓) ** | -1.20 ± 3.79 (3↑ 7↓) | +1.23 ± 5.09 (6↑ 4↓) |
| both - brain | +14.10 ± 11.44 (10↑ 0↓) ** | +14.15 ± 3.57 (10↑ 0↓) ** | +10.85 ± 5.23 (10↑ 0↓) ** | +7.85 ± 5.55 (9↑ 1↓) ** | +8.32 ± 7.16 (9↑ 1↓) ** | +2.25 ± 7.28 (6↑ 4↓) | +7.88 ± 7.03 (9↑ 1↓) ** |
| home - brain | -5.85 ± 10.26 (2↑ 8↓) | -4.47 ± 4.97 (1↑ 9↓) ** | -8.75 ± 7.24 (1↑ 9↓) ** | -10.65 ± 7.82 (1↑ 9↓) ** | -3.98 ± 9.67 (4↑ 6↓) | -20.57 ± 12.32 (1↑ 9↓) ** | -24.70 ± 9.38 (0↑ 10↓) ** |
| jitter - brain | +8.78 ± 4.23 (10↑ 0↓) ** | +7.35 ± 1.84 (10↑ 0↓) ** | +6.95 ± 5.42 (9↑ 1↓) ** | +6.08 ± 3.23 (10↑ 0↓) ** | -0.12 ± 4.34 (4↑ 6↓) | +2.83 ± 4.01 (8↑ 1↓) | +2.65 ± 3.13 (9↑ 1↓) ** |
| keeper - home | +16.57 ± 4.33 (10↑ 0↓) ** | +16.75 ± 4.40 (10↑ 0↓) ** | +15.00 ± 2.22 (10↑ 0↓) ** | +15.68 ± 5.35 (10↑ 0↓) ** | +8.95 ± 4.32 (10↑ 0↓) ** | +18.70 ± 8.20 (10↑ 0↓) ** | +28.43 ± 9.08 (10↑ 0↓) ** |
| keeper - jitter | +1.95 ± 4.55 (7↑ 3↓) | +4.92 ± 2.62 (9↑ 1↓) ** | -0.70 ± 3.54 (4↑ 6↓) | -1.05 ± 6.44 (5↑ 5↓) | +5.10 ± 6.16 (8↑ 1↓) | -4.70 ± 5.59 (2↑ 8↓) | +1.07 ± 4.32 (5↑ 5↓) |

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| keeper - brain | +0.35 ± 1.89 (5↑ 5↓) | +0.76 ± 1.71 (7↑ 3↓) | +0.43 ± 1.49 (6↑ 4↓) | -1.04 ± 1.54 (2↑ 8↓) | +0.32 ± 1.78 (6↑ 4↓) | -1.09 ± 1.83 (3↑ 7↓) | +1.29 ± 1.18 (9↑ 1↓) ** |
| seeker - brain | +0.79 ± 2.00 (6↑ 4↓) | +1.46 ± 2.19 (6↑ 4↓) | +0.39 ± 1.77 (6↑ 4↓) | -1.16 ± 1.26 (1↑ 9↓) ** | +0.23 ± 1.44 (6↑ 3↓) | -0.10 ± 1.94 (5↑ 5↓) | +0.72 ± 1.19 (6↑ 4↓) |
| both - brain | +0.41 ± 1.31 (6↑ 3↓) | +1.69 ± 2.42 (7↑ 3↓) | +0.88 ± 1.95 (7↑ 3↓) | -0.57 ± 1.97 (5↑ 5↓) | +1.30 ± 2.08 (7↑ 3↓) | -0.58 ± 2.56 (3↑ 6↓) | +2.12 ± 1.95 (8↑ 2↓) |
| home - brain | -4.99 ± 1.07 (0↑ 10↓) ** | -2.76 ± 1.73 (1↑ 9↓) ** | -3.49 ± 2.09 (0↑ 10↓) ** | -4.98 ± 1.30 (0↑ 10↓) ** | -1.29 ± 1.18 (2↑ 8↓) | -5.61 ± 2.79 (0↑ 10↓) ** | +1.16 ± 1.17 (9↑ 1↓) ** |
| jitter - brain | +3.00 ± 1.48 (10↑ 0↓) ** | +2.59 ± 2.03 (9↑ 1↓) ** | +1.54 ± 2.00 (8↑ 2↓) | +1.46 ± 1.27 (9↑ 1↓) ** | +2.09 ± 1.34 (9↑ 0↓) ** | +0.75 ± 1.54 (6↑ 4↓) | +1.77 ± 1.74 (8↑ 2↓) |
| keeper - home | +5.34 ± 1.82 (10↑ 0↓) ** | +3.52 ± 1.69 (10↑ 0↓) ** | +3.92 ± 1.38 (10↑ 0↓) ** | +3.94 ± 1.76 (10↑ 0↓) ** | +1.61 ± 2.05 (8↑ 2↓) | +4.52 ± 1.87 (10↑ 0↓) ** | +0.13 ± 1.05 (5↑ 4↓) |
| keeper - jitter | -2.65 ± 1.92 (2↑ 8↓) | -1.84 ± 1.65 (2↑ 8↓) | -1.11 ± 2.78 (4↑ 6↓) | -2.49 ± 2.11 (1↑ 8↓) | -1.77 ± 2.06 (1↑ 9↓) ** | -1.84 ± 2.19 (3↑ 7↓) | -0.49 ± 1.52 (4↑ 6↓) |

**64 persons are not usable for this family.** Genomes can plant food (the
terraform action), and in some seeds a farming genome is in the population
at tick 1001: food per person then exceeds what the world spawns and the
spread between seeds swamps everything (below). The hand-written
controllers never plant. For the same reason food of the genome-driven
arms is not comparable with food of the hand-written ones at any size;
survival is, with that caveat.

| 64 persons | iid | s0 | s75 | s95 | s1 | vis | last |
| --- | --- | --- | --- | --- | --- | --- | --- |
| brain | 4.09 ± 2.92 | 7.03 ± 10.74 | 5.14 ± 6.63 | 2.26 ± 0.98 | 2.00 ± 0.37 | 9.08 ± 13.53 | 5.26 ± 4.43 |
| keeper | 5.01 ± 3.94 | 7.77 ± 9.86 | 5.28 ± 6.74 | 2.54 ± 1.92 | 3.43 ± 1.36 | 8.93 ± 12.46 | 5.14 ± 4.29 |
| seeker | 3.94 ± 3.24 | 7.59 ± 11.03 | 4.64 ± 5.66 | 2.60 ± 1.19 | 2.11 ± 0.96 | 8.77 ± 12.88 | 4.61 ± 3.38 |
| both | 4.23 ± 3.19 | 8.60 ± 11.75 | 4.87 ± 6.14 | 2.86 ± 1.81 | 3.43 ± 1.72 | 9.51 ± 12.24 | 6.34 ± 6.07 |
| home | 4.31 ± 2.48 | 7.24 ± 10.49 | 4.43 ± 7.15 | 2.41 ± 1.26 | 2.13 ± 0.98 | 8.48 ± 13.51 | 5.31 ± 5.06 |
| jitter | 4.65 ± 3.50 | 6.61 ± 8.81 | 3.79 ± 4.69 | 2.79 ± 1.50 | 2.71 ± 1.27 | 10.38 ± 13.55 | 5.45 ± 4.98 |

The hand-written `value` forager beats the bare genome by 4 to 11 food and
26 to 46 points of survival at 8 persons in the worlds with local sight
(where food is seen from anywhere: +1.5 food, 8 of 10 seeds, and +17
points). That says the genomes, after 1000
ticks of evolution, forage badly; `random` beats them as well.

## Flags off

With none of the new flags the sandbox behaves as before: on the base commit
(83622c1) and on this branch `TestE2E50kTickSimulation` ends with the same
final line (alive=10 trades=1 gold=0 bestFit=5260), and the loop and
temperament tests pass unchanged.

## Tests

`go test ./pkg/sandbox -run 'Yield|Forag|FoodSight'` (9 tests). Each of
them was run against mutations of the code and has to fail: 16 mutations,
16 caught (controller acting more than once per tick; `shuffled` not
reading through its permutation; sight not limited; food lifetime off by
one; schedule ignored when placing food; time shuffle disabled; stay
probability halved; no forgetting; no learning; win-stay-lose-shift
inverted; hop rate ignored; no home pull; jitter rate halved; prediction
scored on the wrong patch; food not recorded; controller's random stream
unseeded).

`go test -short ./...`: one failure, `TestE2E50kTickSimulation` ("expected
at least 5 trades over 50k ticks, got 1"). It fails identically on the base
commit; not caused here, not fixed here. Without `-short` the package runs
into go's 10-minute limit in `TestEvalBrainSizeMultiSeed` (also there
before).

## Checked by running again

After the last code change (removal of an unused field) the binary was
rebuilt and 12 of the 270 cells, drawn at random, were run again with all
their arms (124 runs of 2490): every lap record came out the same, number
for number, as in the measurement. The other 258 cells were run once.

## Not verified, not done, does not work

- One hand-written value policy with constants set by hand on one seed. A
  better learner (one that samples other patches on purpose, or reads
  standing food instead of its own intake) might gain more. The result
  rejects *this* controller's place memory, not place memory.
- Seed 1 was used for the first two smoke passes, before the learning rate
  was changed; it is one of the ten measured seeds.
- `shuffled` and `amnesia` are confounded with mobility (see above). A
  shuffled control that keeps the patch-changing rate was not built.
- Mixtures of controllers (who gains when rare) were not run: every run is
  one controller for everybody.
- No evolution in any run: genomes are frozen after tick 1001.
- Transfer (learn in one schedule, be tested in another) was not measured.
- Patches are squares of 8 or 11 cells and food is seen 5 cells away, so a
  person in a patch sees most of it; smaller sight was not tried.
- Total food is constant only as a process: with perishable food the amount
  that is eaten differs by controller (that is the "lost" table).
