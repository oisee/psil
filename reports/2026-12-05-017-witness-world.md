# Phase 17 — Witness World: persons, memory, theft, chronicle (Go sandbox)

Goal: make the Go sandbox usable as a world where crimes happen and can be
investigated later by questioning the inhabitants. Go only; the Z80 sandbox
is untouched and does not know the new opcode.

## What was added

| | What | Where |
|---|---|---|
| Person | A person is an NPC slot. `NPC.ID` is assigned once, never reused, and `GA.Evolve` overwrites the genome in place, so the ID already survives brain replacement. New: `NPC.BrainSwaps` (replacement counter), `PersonName(id)` (unique pronounceable name, e.g. `Lifube`). | `pkg/sandbox/npc.go`, `ga.go`, `witness.go` |
| Memory | `NPC.Mem`: 24 facts `(first, tick, count, kind, actor, target, item, place)`. Repeats of the same (kind, actor, target, item) fold into one entry; when full, the entry refreshed longest ago is overwritten. Written for actor, target and everyone alive within the sight radius (Manhattan, default 8). | `pkg/sandbox/witness.go` |
| Theft | `ActionSteal = 10` via `r1!`, and opcode `act.steal = 0x9C` (targets the nearest NPC, like `act.attack`). Adjacent living victim, costs 5 energy: takes the item if the thief's hands are free, else up to 5 gold; victim stress +10. No RNG. Ignored unless `Scheduler.Theft` is set. | `pkg/micro/vm.go`, `opcodes.go`, `pkg/sandbox/scheduler.go` |
| Chronicle | `Scheduler.Wit` (nil by default): passive observer, JSON lines. | `pkg/sandbox/witness.go` |
| CLI | `--theft`, `--thieves F` (default 0.125, seeded thief genome), `--memory`, `--chronicle FILE`, `--sight N`. All off by default. | `cmd/sandbox/main.go` |

Place = the map cut 3x3: `northwest north northeast west center east
southwest south southeast`.

### Chronicle lines (`"t"` field)

- `person` — id, name, tick of first appearance.
- `event` — `kind` theft/attack/kill/trade, tick, actor, target, item, x, y, place, `witnesses` (names; actor and target are not listed).
- `fact` — `rel`/`s`/`o`:
  - at each theft (with `case`): `owns(victim, item)`, `lay(item, place)`, `was(person, place)` for every living person;
  - when a stolen item changes hands: `got(receiver, giver)` with `item` and `via` trade/loot/theft;
  - `lay(item, place)` with `via: dropped` when its holder dies;
  - at the end: `has(person, item)` for stolen items still held.
- `death`, `rebrain` (with `lost` if the GA wiped a stolen item).
- `memory` — at the end, every living person's facts.
- `summary` — the counters used below.

A stolen item gets an identity (`tool_7`) at its first theft and keeps it
through trades, loot, re-theft and crafting. Gold has none (`gold_c<case>`).

## Measurements

5000 ticks, seeds 1..5, sight 8. Commands:

```
go build -o /tmp/sandbox ./cmd/sandbox
python3 tools/witness_measure.py /tmp/sandbox
# which runs, for N in 16 32 128 and S in 1..5:
#   sandbox --npcs N --ticks 5000 --seed S --chronicle F                              (no theft)
#   sandbox --npcs N --ticks 5000 --seed S --chronicle F --theft --thieves 0          (theft, none seeded)
#   sandbox --npcs N --ticks 5000 --seed S --chronicle F --theft                      (theft, 1/8 seeded)
#   sandbox --npcs N --ticks 5000 --seed S --chronicle F --wfc-genome                 (wfc, no theft)
#   sandbox --npcs N --ticks 5000 --seed S --chronicle F --theft --thieves 0 --wfc-genome
```

Shares are pooled over the five seeds. "recalled +200" = of thefts at least
200 ticks old, those with a witness (not thief, not victim) who is still alive
and still holds the fact 200 ticks later; unwitnessed thefts count as not
recalled.

| npcs | mode | thefts/1000 ticks (min..max by seed) | thefts in last 1000 ticks | item/gold | witnessed | recalled +200 | recalled +1000 |
|---|---|---|---|---|---|---|---|
| 16 | theft, none seeded | 0.0 (0.0..0.0) | 0 | 0/0 | 0/0 (n/a) | 0/0 (n/a) | 0/0 (n/a) |
| 16 | theft, 1/8 seeded | 9.8 (0.4..23.8) | 0 | 39/206 | 194/245 (79%) | 145/245 (59%) | 127/245 (52%) |
| 16 | wfc, theft, none seeded | 5.7 (0.0..19.0) | 25 | 51/91 | 55/142 (39%) | 18/142 (13%) | 9/117 (8%) |
| 32 | theft, none seeded | 0.0 (0.0..0.0) | 0 | 0/0 | 0/0 (n/a) | 0/0 (n/a) | 0/0 (n/a) |
| 32 | theft, 1/8 seeded | 5.8 (2.8..13.8) | 0 | 41/105 | 131/146 (90%) | 116/146 (79%) | 54/146 (37%) |
| 32 | wfc, theft, none seeded | 14.8 (0.0..39.4) | 142 | 95/276 | 258/371 (70%) | 226/289 (78%) | 161/229 (70%) |
| 128 | theft, none seeded | 0.0 (0.0..0.0) | 0 | 0/0 | 0/0 (n/a) | 0/0 (n/a) | 0/0 (n/a) |
| 128 | theft, 1/8 seeded | 39.9 (27.8..61.8) | 43 | 367/630 | 949/997 (95%) | 822/990 (83%) | 225/954 (24%) |
| 128 | wfc, theft, none seeded | 702.0 (0.0..3495.6) | 5840 | 1223/16327 | 17334/17550 (99%) | 12094/16412 (74%) | 1686/11710 (14%) |

| npcs | mode | alive at end (by seed) | mean | trades (by seed) | mean | attacks | kills | same person after 1000 ticks, from tick 0 | from ticks 1000..4000 | of those, same brain |
|---|---|---|---|---|---|---|---|---|---|---|
| 16 | no theft | 8 6 5 5 6 | 6.0 | 241 111 0 93 85 | 106.0 | 43 | 0 | 25/80 (31%) | 136/159 (86%) | 103/136 (76%) |
| 16 | theft, none seeded | 8 6 5 5 6 | 6.0 | 241 111 0 93 85 | 106.0 | 43 | 0 | 25/80 (31%) | 136/159 (86%) | 103/136 (76%) |
| 16 | theft, 1/8 seeded | 5 7 6 6 6 | 6.0 | 31 954 139 116 39 | 255.8 | 72 | 0 | 26/80 (32%) | 126/157 (80%) | 93/126 (74%) |
| 16 | wfc, no theft | 6 7 6 6 6 | 6.2 | 139 111 0 138 85 | 94.6 | 1521 | 12 | 28/80 (35%) | 120/156 (77%) | 91/120 (76%) |
| 16 | wfc, theft, none seeded | 5 7 6 8 6 | 6.4 | 143 111 0 94 85 | 86.6 | 253 | 3 | 28/80 (35%) | 116/154 (75%) | 92/116 (79%) |
| 32 | no theft | 14 16 14 13 15 | 14.4 | 230 1233 78 212 260 | 402.6 | 186 | 2 | 29/160 (18%) | 147/295 (50%) | 115/147 (78%) |
| 32 | theft, none seeded | 14 16 14 13 15 | 14.4 | 230 1233 78 212 260 | 402.6 | 186 | 2 | 29/160 (18%) | 147/295 (50%) | 115/147 (78%) |
| 32 | theft, 1/8 seeded | 15 14 12 14 14 | 13.8 | 204 118 114 200 138 | 154.8 | 147 | 0 | 26/160 (16%) | 152/295 (52%) | 132/152 (87%) |
| 32 | wfc, no theft | 14 10 13 15 13 | 13.0 | 230 110 78 212 260 | 178.0 | 4566 | 78 | 25/160 (16%) | 150/294 (51%) | 125/150 (83%) |
| 32 | wfc, theft, none seeded | 14 13 14 16 14 | 14.2 | 230 132 78 212 260 | 182.4 | 1144 | 10 | 29/160 (18%) | 210/304 (69%) | 161/210 (77%) |
| 128 | no theft | 59 43 58 51 64 | 55.0 | 764 546 630 823 406 | 633.8 | 909 | 4 | 1/640 (0%) | 406/1023 (40%) | 353/406 (87%) |
| 128 | theft, none seeded | 59 43 58 51 64 | 55.0 | 764 546 630 823 406 | 633.8 | 909 | 4 | 1/640 (0%) | 406/1023 (40%) | 353/406 (87%) |
| 128 | theft, 1/8 seeded | 55 57 51 51 52 | 53.2 | 568 583 390 516 698 | 551.0 | 1152 | 6 | 5/640 (1%) | 229/979 (23%) | 213/229 (93%) |
| 128 | wfc, no theft | 64 64 64 64 61 | 63.4 | 6115 374 606 768 2595 | 2091.6 | 7643 | 64 | 10/640 (2%) | 1074/1224 (88%) | 772/1074 (72%) |
| 128 | wfc, theft, none seeded | 64 63 63 64 64 | 63.6 | 774 1219 606 3684 330 | 1322.6 | 4298 | 19 | 9/640 (1%) | 1163/1253 (93%) | 766/1163 (66%) |

"same person after 1000 ticks": persons alive at tick T that are alive (same
ID) at T+1000, pooled over T = 1000, 2000, 3000, 4000 and, separately, T = 0.
"same brain": of the survivors, those whose genome the GA did not replace in
that window.

## What the numbers say

1. **Theft does not evolve in the default mode.** `--theft --thieves 0`: zero
   thefts in all 15 runs, and the runs are identical to the runs without
   `--theft`. Random genomes and mutation never emit action opcodes
   (`randomOpcode` produces only `r0@`/`r1!` above 0x7F), so the only route is
   `push 10, r1! 1` plus a valid target in `r1! 2` next to a victim that has
   something. It did not happen in 75 000 ticks.
2. **With `--wfc-genome` it appears on its own** (WFC renders `act.steal` as
   one of nine action opcodes): 0 to 3496 thefts per 1000 ticks depending on
   the seed. In 5 of the 15 runs there was still no theft; in one (npcs 128,
   seed 2) it took over: 17 478 thefts, 94 MB chronicle.
3. **Seeded thieves steal, then mostly die out.** 6–40 thefts per 1000 ticks
   on average, but at npcs 16 and 32 no theft at all in the last 1000 ticks;
   at 128 about 9 per run. Example (128, seed 3): 88 thefts in ticks 0–499,
   then about 5 per 500 ticks.
4. **Witnesses exist.** 79–95% of seeded thefts have at least one witness
   within 8 cells (39–99% in WFC mode). Most thefts are gold, not items.
5. **Memory holds for 200 ticks, less for 1000.** 59–83% of seeded thefts are
   still recalled by a living witness after 200 ticks, 24–52% after 1000. In
   the seeded runs the loss is witnesses dying, not forgetting: of 1146 thefts
   that had a witness still alive at +200 or +1000, one was forgotten. Where
   theft is frequent the 24-entry memory overflows: in WFC mode at npcs 128,
   11 513 thefts had a living witness after 1000 ticks and 1686 were recalled.
6. **Persons are short-lived.** Of the initial population 0–35% are alive
   1000 ticks later (0–2% at npcs 128). Later, 23–93% of persons survive a
   1000-tick window. Survivors mostly keep their brain (66–93%): the GA
   replaces the unfit, and the unfit are also the ones that die.
7. **No collapse.** Alive at the end: 6.0 vs 6.0, 13.8 vs 14.4, 53.2 vs 55.0
   (seeded theft vs none). Trades vary 0–1233 between seeds of the same
   configuration without theft, so the trade means (256 vs 106, 155 vs 403,
   551 vs 634) do not show an effect in either direction with five seeds.
8. **Stolen items are rarely fenced.** Seeded runs: no stolen item was ever
   traded on (0 `got ... via trade`); 108 were re-stolen; 4 were still held at
   the end. 143 were wiped by the GA when their holder's brain was replaced
   (`GA.Evolve` sets `Item = ItemNone`) and 150 were dropped at death. In WFC
   mode 453 `got via trade` facts, 447 of them from the npcs-128 runs.

## Tests

`go test -count=1 -run 'TestSteal|TestPersonName|TestPlaceOf|TestMemory|TestScriptedTheft|TestGoldTheft|TestTheft|TestStolenItem|TestRecall|TestWitness' -timeout 120s ./pkg/sandbox/`

Each was seen failing against a deliberately broken build:

| Break | Test that failed |
|---|---|
| GA sets `Mem = nil` on replacement / does not count `BrainSwaps` | `TestMemorySurvivesBrainReplacement` |
| sight radius ignored | `TestScriptedTheft`, `TestRecallAndSurvivalStats` |
| witness draws from the world RNG | `TestWitnessIsPassive` |
| `Scheduler.Theft` gate removed | `TestTheftOffByDefault` |
| `act.steal` not gated in the VM | `TestStealOpcodeInertWhenOff` |
| item tag not swapped on trade | `TestStolenItemIsFollowed` |
| trades emitted in map order | `TestTheftFlagChangesRunAndChronicleIsReproducible` |
| memory eviction overwrites slot 0 | `TestMemoryBoundedAndFolds` |
| victim keeps the item modifier; `owns` names the thief | `TestScriptedTheft` |

Flags off: stdout+stderr of this branch and of the parent commit (3644394)
are byte-identical for seeds 1, 2, 3 with `--npcs 32 --ticks 3000`,
`--npcs 16 --ticks 5000 --csv` and
`--npcs 64 --ticks 2000 --biomes --wfc-genome --snap-every 500`.
`--memory` alone adds one `witness:` line to stderr and changes nothing else.
With `--theft --chronicle`, two runs of the same seed give identical stderr
and identical chronicle files (seeds 1, 2, 3).

## Not done, not verified

- No rule engine has consumed the facts; only their presence and content were checked.
- Stolen items lose their identity when dropped on death (tiles are anonymous) and vanish on brain replacement. Gold is not followed at all.
- Folding: repeated thefts by the same thief from the same victim of the same item kind are one memory entry with a count and a tick span.
- Sight is a Manhattan radius, not line of sight; 8 is an arbitrary default.
- `ClassifyOpcode` (WFC constraint mining) still treats `act.steal` as a push token; changing it would alter existing `--wfc-genome` seeds.
- `--ab` mode ignores the new flags; the recorder/replay format does not include thefts.
- The chronicle writes `was` for every living person at every theft, so it grows as thefts x population.
- Five seeds per cell; trade counts are too noisy to rank the modes.
- The whole `pkg/sandbox` suite was not run (it does not finish in 10 minutes); `TestE2E50kTickSimulation` fails on this branch as it does before it.
