package sandbox

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"

	"github.com/psilLang/psil/pkg/micro"
)

// loopRun is what loopSim hands back: the loop, and for every lap a trace
// built by the test itself (every person's cell, health, energy, item and
// gold after every tick), so that "the lap replayed" is checked by content
// and not by the loop's own digest.
type loopRun struct {
	lp     *Loop
	s      *Scheduler
	traces []string
	chron  string
}

// loopSim warms a small evolving world up for 150 ticks, starts a loop and
// lives the given number of laps. hook, if set, runs after every tick with
// (lap, tick of the lap), before the loop's own bookkeeping.
func loopSim(seed int64, cfg LoopConfig, laps int, hook func(r *loopRun, lap, tick int)) *loopRun {
	rng := rand.New(rand.NewSource(seed))
	w := NewWorld(24, rng)
	w.FoodRate, w.MaxFood = 1.0, 150
	for i := 0; i < 100; i++ {
		w.SetTile(rng.Intn(24), rng.Intn(24), MakeTile(TileFood))
	}
	ga := NewGA(rng)
	s := NewScheduler(w, 200, io.Discard)
	var buf bytes.Buffer
	s.Wit = NewWitness(w, &buf)
	ga.OnReplace = s.Wit.Rebrain
	trade := []byte{0x93, 0x06, micro.OpActTrade, 0x00, micro.OpHalt}
	fight := []byte{0x93, 0x06, micro.OpActAttack, 0x00, micro.OpHalt}
	forage := []byte{0x93, 0x05, micro.OpActEat, 0x00, micro.OpHalt}
	for i := 0; i < 30; i++ {
		var g []byte
		switch i % 6 {
		case 1:
			g = trade
		case 2:
			g = fight
		case 3:
			g = forage
		default:
			g = ga.RandomGenome(24)
		}
		npc := NewNPC(g)
		npc.X, npc.Y = rng.Intn(24), rng.Intn(24)
		npc.Item = byte(ItemTool + i%3)
		npc.Gold = i
		w.Spawn(npc)
	}
	for tick := 0; tick < 150; tick++ {
		s.Tick()
		if tick > 0 && tick%50 == 0 {
			ga.Evolve(w.NPCs)
		}
	}
	cfg.Seed = seed
	r := &loopRun{s: s}
	r.lp = NewLoop(s, ga, cfg)
	for lap := 0; lap < laps; lap++ {
		var tr strings.Builder
		for tick := 0; tick < cfg.L; tick++ {
			s.Tick()
			fmt.Fprintf(&tr, "t%d food=%d rate=%g:", w.Tick, w.FoodCount(), w.FoodRate)
			for _, p := range r.lp.People {
				fmt.Fprintf(&tr, " %d@%d,%d h%d e%d i%d g%d", p.ID, p.X, p.Y, p.Health, p.Energy, p.Item, p.Gold)
			}
			tr.WriteString("\n")
			if hook != nil {
				hook(r, lap, tick)
			}
			r.lp.AfterTick()
		}
		r.traces = append(r.traces, tr.String())
	}
	s.Wit.Finish()
	r.chron = buf.String()
	return r
}

// A. All loopers: every lap is lap 1 again.
func TestLoopAllLoopersReplayLapOne(t *testing.T) {
	for seed := int64(1); seed <= 3; seed++ {
		r := loopSim(seed, LoopConfig{L: 120}, 6, nil)
		recs := r.lp.Records
		if len(recs) != 6 {
			t.Fatalf("seed %d: %d lap records, want 6", seed, len(recs))
		}
		first := recs[0].Castes["looper"]
		// the lap must contain something that could go differently
		if first.N < 8 || first.Alive == first.N || first.Acts[ActionAttack] == 0 || first.Acts[ActionEat] == 0 ||
			!strings.Contains(r.traces[0], " h0 ") {
			t.Fatalf("seed %d: lap 1 is too quiet to prove a replay: %+v", seed, first)
		}
		for k, rec := range recs {
			if r.traces[k] != r.traces[0] {
				t.Fatalf("seed %d: lap %d is not lap 1:\n%s", seed, k+1, firstDiffLine(r.traces[0], r.traces[k]))
			}
			if rec.Digest != recs[0].Digest {
				t.Fatalf("seed %d: lap %d digest %s, lap 1 %s", seed, k+1, rec.Digest, recs[0].Digest)
			}
			l := rec.Castes["looper"]
			if l.SameDay != l.N || len(l.FirstDiff) != 0 || l.FitMean != first.FitMean {
				t.Fatalf("seed %d lap %d: loopers changed their day: %+v", seed, k+1, l)
			}
		}
		if strings.Count(r.chron, `"t":"lap"`) != 6 || !strings.Contains(r.chron, `"t":"loop"`) {
			t.Fatalf("seed %d: chronicle lacks the lap records", seed)
		}
		if strings.Contains(r.chron[strings.Index(r.chron, `"t":"loop"`):], `"t":"event"`) {
			t.Fatalf("seed %d: event lines after the loop began", seed)
		}
	}
}

func firstDiffLine(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range la {
		if i >= len(lb) || la[i] != lb[i] {
			other := ""
			if i < len(lb) {
				other = lb[i]
			}
			return fmt.Sprintf("line %d\n lap 1: %s\n   now: %s", i, la[i], other)
		}
	}
	return "(no difference found)"
}

// What each caste keeps: checked right after a reset, against marks the
// test itself put on every person during the lap.
func TestLoopCastesKeepWhatTheyShould(t *testing.T) {
	mark := Fact{Tick: 100000, Kind: FactTheft, Actor: 7777, Target: 8888, Item: ItemTool}
	markGenome := []byte{micro.OpActEat, 0x00, micro.OpActEat, 0x00, micro.OpActEat, 0x00, micro.OpActEat, 0x00,
		micro.OpActEat, 0x00, micro.OpActEat, 0x00, micro.OpActEat, 0x00, micro.OpNop, micro.OpHalt}
	type body struct {
		x, y, health, energy, gold, age int
		item                            byte
	}
	var before []body
	var genomes []string
	var grid string
	var victim *NPC
	hook := func(r *loopRun, lap, tick int) {
		lp, w := r.lp, r.s.World
		if lap == 0 && tick == 0 {
			// the snapshot was taken one tick ago; the saved bodies are in lp.saved
			for i := range lp.People {
				sv := lp.saved[i]
				before = append(before, body{sv.X, sv.Y, sv.Health, sv.Energy, sv.Gold, sv.Age, sv.Item})
				genomes = append(genomes, string(sv.Genome))
			}
			grid = fmt.Sprint(lp.grid)
			for i, p := range lp.People {
				if lp.Caste[i] == CasteLooper && p.Alive() {
					victim = p
				}
			}
			victim.Health = 0 // dies this lap
		}
		if lap == 0 && tick == 59 { // last tick of lap 1: mark everybody
			for _, p := range lp.People {
				p.Mem.Remember(mark)
				p.Genome = markGenome
				p.Gold += 1000
			}
			w.SetTile(0, 0, MakeTile(TileWall))
		}
	}
	r := loopSim(2, LoopConfig{L: 60, Remember: 0.25, Develop: 0.3, Both: 0.15}, 1, hook)
	lp, w := r.lp, r.s.World
	if w.Tick != 150 {
		t.Fatalf("world clock is %d after the reset, want 150", w.Tick)
	}
	if fmt.Sprint(w.Grid) != grid {
		t.Fatalf("tiles were not restored")
	}
	if victim == nil || !victim.Alive() || w.NPCByID(victim.ID) != victim || len(w.NPCs) != len(lp.People) {
		t.Fatalf("the dead did not come back: %d of %d in the world", len(w.NPCs), len(lp.People))
	}
	count := [numCastes]int{}
	rewritten := 0
	for i, p := range lp.People {
		c := lp.Caste[i]
		count[c]++
		b := before[i]
		if got := (body{p.X, p.Y, p.Health, p.Energy, p.Gold, p.Age, p.Item}); got != b {
			t.Fatalf("%s %d: body %+v, snapshot %+v", CasteName(c), p.ID, got, b)
		}
		if w.OccAt(p.X, p.Y) != p.ID {
			t.Fatalf("%s %d: occupancy not restored", CasteName(c), p.ID)
		}
		hasMark := p.Mem.Recalls(FactTheft, 7777, 8888, 100000)
		if hasMark != remembers(c) {
			t.Fatalf("%s %d: remembers the mark = %v", CasteName(c), p.ID, hasMark)
		}
		if develops(c) {
			if string(p.Genome) == genomes[i] {
				t.Fatalf("%s %d: genome was restored", CasteName(c), p.ID)
			}
			if string(p.Genome) != string(markGenome) {
				rewritten++
			}
		} else if string(p.Genome) != genomes[i] {
			t.Fatalf("%s %d: genome was not restored", CasteName(c), p.ID)
		}
	}
	for c, n := range count {
		if n < 2 {
			t.Fatalf("only %d %ss in the test world", n, CasteName(byte(c)))
		}
	}
	devs := count[CasteDeveloper] + count[CasteBoth]
	if rewritten == 0 || rewritten > devs/2 {
		t.Fatalf("GA rewrote %d of %d developer genomes; want the worst quarter (some, not most)", rewritten, devs)
	}
	rec := lp.Records[0]
	if got := rec.Castes["developer"].Rewritten + rec.Castes["both"].Rewritten; got != rewritten {
		t.Fatalf("lap record says %d rewritten, counted %d", got, rewritten)
	}
}

// B/C. Rememberers act the same every lap (memory is passive) while their
// memory grows; developers change, and the world with them.
func TestLoopRememberersActAlikeDevelopersDoNot(t *testing.T) {
	r := loopSim(1, LoopConfig{L: 120, Remember: 0.5, Window: 2}, 5, nil)
	recs := r.lp.Records
	for k, rec := range recs {
		if r.traces[k] != r.traces[0] || rec.Digest != recs[0].Digest {
			t.Fatalf("lap %d differs from lap 1 although nobody develops:\n%s", k+1, firstDiffLine(r.traces[0], r.traces[k]))
		}
		rm, l := rec.Castes["rememberer"], rec.Castes["looper"]
		if rm.SameDay != rm.N || l.SameDay != l.N {
			t.Fatalf("lap %d: somebody changed their day: %+v %+v", k+1, rm, l)
		}
		if rm.SawEvent < 2 || rm.SawEvent > rm.N-rm.NoMemory || l.SawEvent != recs[0].Castes["looper"].SawEvent {
			t.Fatalf("lap %d: saw_event %d of %d rememberers (%d with no memory), loopers %d", k+1, rm.SawEvent, rm.N, rm.NoMemory, l.SawEvent)
		}
		if k+1 >= 3 && rm.NoticedPhase != rm.SawEvent {
			// an exact replay shows every witness the same events at the same ticks
			t.Fatalf("lap %d: %d rememberers saw an event, %d noticed", k+1, rm.SawEvent, rm.NoticedPhase)
		}
		if rm.MaxLaps != k+1 {
			t.Fatalf("lap %d: rememberers' best lap stamp is %d, want %d", k+1, rm.MaxLaps, k+1)
		}
		if l.MaxLaps > 1 || l.NoticedPhase != 0 || l.NoticedPlain != 0 {
			t.Fatalf("lap %d: loopers' memories were not restored: %+v", k+1, l)
		}
		if (rm.NoticedPhase > 0) != (k+1 >= 3) {
			t.Fatalf("lap %d: %d rememberers noticed (phase); want none before lap 3 and some from lap 3", k+1, rm.NoticedPhase)
		}
	}

	d := loopSim(1, LoopConfig{L: 120, Develop: 0.5}, 5, nil)
	if d.traces[0] != r.traces[0] {
		t.Fatalf("lap 1 depends on the castes; it must not")
	}
	changed, rewritten, loopersMoved := 0, 0, 0
	for k, rec := range d.lp.Records {
		if d.traces[k] != d.traces[0] {
			changed++
		}
		rewritten += rec.Castes["developer"].Rewritten
		l := rec.Castes["looper"]
		loopersMoved += l.N - l.SameDay
		if len(l.FirstDiff) != l.N-l.SameDay {
			t.Fatalf("lap %d: %d loopers differ but %d first-difference ticks", k+1, l.N-l.SameDay, len(l.FirstDiff))
		}
	}
	if rewritten == 0 || changed == 0 || loopersMoved == 0 {
		t.Fatalf("developers: %d genomes rewritten, %d laps changed, %d looper-days changed; want all > 0", rewritten, changed, loopersMoved)
	}
	for i, p := range d.lp.People {
		if d.lp.Caste[i] == CasteLooper && string(p.Genome) != string(d.lp.saved[i].Genome) {
			t.Fatalf("looper %d does not wake up with its snapshot genome", p.ID)
		}
	}
}

// The two detectors on hand-made memories.
func TestLoopDetectors(t *testing.T) {
	const L, t0 = 200, 1000
	fact := func(tick int) Fact { return Fact{Tick: tick, Kind: FactAttack, Actor: 1, Target: 2} }
	mem := func(window int, ticks ...int) *Memory {
		m := &Memory{Period: L, Origin: t0, Window: window}
		for _, tk := range ticks {
			m.Remember(fact(tk))
		}
		return m
	}
	cases := []struct {
		name         string
		window       int
		ticks        []int
		plain, phase bool
	}{
		{"once per lap, two laps", 0, []int{1005, 1205}, false, false},
		{"once per lap, three laps", 0, []int{1005, 1205, 1405}, true, true},
		{"five per lap, three laps", 0, []int{1005, 1006, 1007, 1050, 1090, 1205, 1206, 1207, 1250, 1290, 1405}, false, true},
		{"three times in one lap", 0, []int{1005, 1006, 1007}, false, false},
		{"no period", 2, []int{1005, 1255, 1495}, false, false},
		{"off by 2, window 2", 2, []int{1005, 1207, 1403}, true, true},
		{"off by 2, window 0", 0, []int{1005, 1207, 1403}, false, false},
		{"phase wraps around the lap end", 2, []int{1199, 1400, 1601}, true, true},
		{"same phase, a lap skipped", 0, []int{1005, 1405, 1605}, false, true},
	}
	for _, c := range cases {
		m := mem(c.window, c.ticks...)
		if got := m.NoticesPlain(L, c.window); got != c.plain {
			t.Errorf("%s: plain = %v, want %v (%+v)", c.name, got, c.plain, m.Facts[0])
		}
		if got := m.NoticesPhase(3); got != c.phase {
			t.Errorf("%s: phase = %v, want %v (%+v)", c.name, got, c.phase, m.Facts[0])
		}
	}
	// without a period the stamps stay off
	plainMem := &Memory{}
	for _, tk := range []int{1005, 1205, 1405} {
		plainMem.Remember(fact(tk))
	}
	if plainMem.Facts[0].Laps != 0 || plainMem.NoticesPhase(1) {
		t.Errorf("lap stamps written without a period: %+v", plainMem.Facts[0])
	}
	if !plainMem.NoticesPlain(L, 0) {
		t.Errorf("the plain detector must work on an unstamped memory")
	}
	// a fact remembered before the stamps were switched on is anchored at
	// its first stamped occurrence
	old := &Memory{}
	old.Remember(fact(700))
	old.Period, old.Origin = L, t0
	for _, tk := range []int{1005, 1205, 1405} {
		old.Remember(fact(tk))
	}
	if e := old.Facts[0]; e.Laps != 3 || e.Phase != 5 || e.Count != 4 {
		t.Errorf("warm-up entry stamped wrongly: %+v", e)
	}
	if old.NoticesPlain(L, 0) {
		t.Errorf("plain detector fired on an entry whose count includes the warm-up")
	}
}

// Control: with NoReset the clock runs on, nothing replays, the dead are
// given new bodies, and the developers' GA still runs.
func TestLoopNoResetControl(t *testing.T) {
	r := loopSim(1, LoopConfig{L: 120, Develop: 0.5, NoReset: true}, 4, nil)
	w := r.s.World
	if w.Tick != 150+4*120 || r.s.Wit.Shift != 0 {
		t.Fatalf("control run: clock %d shift %d, want %d and 0", w.Tick, r.s.Wit.Shift, 150+4*120)
	}
	rewritten := 0
	for k, rec := range r.lp.Records {
		if rec.Reset || rec.Time != 150+(k+1)*120 {
			t.Fatalf("lap record %d: %+v", k+1, rec)
		}
		if k > 0 && (rec.Digest == r.lp.Records[0].Digest || r.traces[k] == r.traces[0]) {
			t.Fatalf("control run replayed lap 1 in lap %d", k+1)
		}
		rewritten += rec.Castes["developer"].Rewritten
	}
	if rewritten == 0 {
		t.Fatalf("no developer genome rewritten in the control run")
	}
	if !strings.Contains(r.traces[0], " h0 ") {
		t.Fatalf("nobody died in window 1; the revive check proves nothing")
	}
	if len(w.NPCs) != len(r.lp.People) {
		t.Fatalf("%d of %d persons in the world after the last boundary", len(w.NPCs), len(r.lp.People))
	}
	// the same world with a reset: same lap 1, then it parts ways
	l := loopSim(1, LoopConfig{L: 120, Develop: 0.5}, 2, nil)
	if l.traces[0] != r.traces[0] || l.traces[1] == r.traces[1] {
		t.Fatalf("loop and control must share lap 1 and differ in lap 2")
	}
}

// D. The deja vu sensor. A hitter strikes its neighbour at the first tick of
// every lap. In lap 1 nobody has seen that before. From lap 2 on both
// remember it from an earlier lap: each reads the sensor during exactly one
// think, and the victim, whose brain walks east while the sensor is
// non-zero, takes exactly one step, out of the hitter's reach.
func TestLoopDejaVuSensor(t *testing.T) {
	// walks east while sensor 17 (deja vu) is non-zero
	walker := []byte{micro.OpRing0R, Ring0NearTrust, micro.OpRing1W, Ring1Emotion,
		micro.OpRing0R, Ring0NearTrust, micro.OpJumpZ, 0x02, micro.OpActMove, DirEast, micro.OpHalt}
	hitter := []byte{micro.OpActAttack, 0x00, micro.OpHalt}
	run := func(dejaVu bool, remember float64) (*Loop, *NPC, []int) {
		w := emptyWorld(16)
		s := NewScheduler(w, 200, io.Discard)
		s.Wit = NewWitness(w, nil)
		a := placeNPC(t, w, hitter, 5, 5) // acts first: its victim thinks after being hit
		v := placeNPC(t, w, walker, 6, 5)
		a.Energy, v.Energy = 200, 200
		lp := NewLoop(s, NewGA(testRng()), LoopConfig{L: 10, Remember: remember, DejaVu: dejaVu, Seed: 1})
		var xs []int
		for lap := 0; lap < 4; lap++ {
			for tick := 0; tick < 10; tick++ {
				s.Tick()
				lp.AfterTick()
				if tick == 8 {
					xs = append(xs, v.X)
				}
			}
		}
		return lp, v, xs
	}
	lp, v, xs := run(true, 1)
	if lp.Caste[lp.index[v.ID]] != CasteRememberer {
		t.Fatalf("victim is not a rememberer")
	}
	var seen []int
	for _, rec := range lp.Records {
		seen = append(seen, rec.Castes["rememberer"].DejaVu)
	}
	// the hitter runs out of range once the victim walks away, so only the
	// first laps' pattern is fixed: nothing in lap 1, something from lap 2
	if fmt.Sprint(seen) != "[0 2 2 2]" {
		t.Fatalf("deja vu thinks per lap = %v, want [0 2 2 2]", seen)
	}
	if fmt.Sprint(xs) != "[6 7 7 7]" {
		t.Fatalf("victim x at tick 8 of each lap = %v, want [6 7 7 7]", xs)
	}
	if got := lp.Records[1].Castes["rememberer"].SameDay; got != 1 {
		// the hitter's brain does the same thing every tick; the victim's day changed
		t.Fatalf("lap 2: %d rememberers on their lap-1 day, want 1 of 2", got)
	}
	// sensor off: same memory, no walk
	lp, _, xs = run(false, 1)
	for k, rec := range lp.Records {
		if rec.Castes["rememberer"].DejaVu != 0 || xs[k] != 6 || rec.Castes["rememberer"].SameDay != 2 {
			t.Fatalf("sensor off, lap %d: deja vu %d, x %d", k+1, rec.Castes["rememberer"].DejaVu, xs[k])
		}
	}
	// loopers with the sensor on: memory is restored, so never
	lp, _, xs = run(true, 0)
	for k, rec := range lp.Records {
		if rec.Castes["looper"].DejaVu != 0 || xs[k] != 6 {
			t.Fatalf("looper, lap %d: deja vu %d, x %d", k+1, rec.Castes["looper"].DejaVu, xs[k])
		}
	}
}

// Developers are ranked by the fitness gained in the lap, not by the fitness
// they carry from before the snapshot.
func TestLoopDevelopersRankedByLapGain(t *testing.T) {
	w := emptyWorld(16)
	s := NewScheduler(w, 200, io.Discard)
	s.Wit = NewWitness(w, nil)
	var people []*NPC
	for i := 0; i < 8; i++ {
		g := append([]byte{micro.OpNum0 + byte(i), micro.OpDrop}, bytes.Repeat([]byte{micro.OpNop}, 14)...)
		p := placeNPC(t, w, append(g, micro.OpHalt), 2*i, 3)
		p.Gold = 100 * i // person 7 starts richest: highest fitness before and after
		people = append(people, p)
	}
	s.Tick()
	lp := NewLoop(s, NewGA(testRng()), LoopConfig{L: 5, Develop: 1, Seed: 1})
	for tick := 0; tick < 5; tick++ {
		s.Tick()
		if tick == 4 {
			for i, p := range people {
				p.Fitness = lp.base[lp.index[p.ID]] + 10*(8-i) // person 7 gains least
			}
		}
		lp.AfterTick()
	}
	for i, p := range people {
		if want := map[bool]int{true: 1, false: 0}[i >= 6]; p.BrainSwaps != want {
			t.Errorf("person %d (gain %d, gold %d): %d brain swaps, want %d", i, 10*(8-i), p.Gold, p.BrainSwaps, want)
		}
	}
	d := lp.Records[0].Castes["developer"]
	if d.FitMean != 45 || d.FitBest != 80 || d.Rewritten != 2 || d.Genomes != 8 {
		t.Errorf("lap record: %+v, want mean 45 best 80 rewritten 2 genomes 8", d)
	}
}

// State that is easy to forget in a snapshot: the VM's memory and locals
// (one VM serves every brain and is never cleared), harvest cooldowns and
// the poison timers. Each case is a one-person world whose lap is 7 ticks.
func TestLoopRestoresHiddenState(t *testing.T) {
	// count thinks in a place that outlives the think; walk east on odd counts
	// (slot 31 is the first one the sensors do not overwrite)
	memCounter := []byte{micro.OpNum31, micro.OpLoad, micro.OpInc, micro.OpDup, micro.OpNum31, micro.OpStore,
		0x22, micro.OpMod, micro.OpJumpZ, 0x02, micro.OpActMove, DirEast, micro.OpHalt}
	localCounter := []byte{micro.OpLocal, 0, micro.OpInc, micro.OpDup, micro.OpSetLocal, 0,
		0x22, micro.OpMod, micro.OpJumpZ, 0x02, micro.OpActMove, DirEast, micro.OpHalt}
	harvester := []byte{micro.OpActHarvest, 0x00, micro.OpHalt}
	cases := []struct {
		name   string
		genome []byte
		want   string // what lap 1 must contain for the case to mean anything
	}{
		{"vm memory", memCounter, "x=5 "},
		{"vm locals", localCounter, "x=5 "},
		{"cooldowns", harvester, "eaten=2 "},
		{"poison timers", idleGenome, "tile=0 "},
	}
	for _, c := range cases {
		w := emptyWorld(16)
		s := NewScheduler(w, 200, io.Discard)
		s.Wit = NewWitness(w, nil)
		p := placeNPC(t, w, c.genome, 2, 2)
		w.SetTile(9, 9, MakeTile(TilePoison))
		w.PoisonTTL[w.idx(9, 9)] = -195 // gone at the end of tick 5
		lp := NewLoop(s, NewGA(testRng()), LoopConfig{L: 7, Seed: 1})
		var laps []string
		for lap := 0; lap < 3; lap++ {
			tr := ""
			for tick := 0; tick < 7; tick++ {
				s.Tick()
				tr += fmt.Sprintf("x=%d e=%d eaten=%d tile=%d \n", p.X, p.Energy, p.FoodEaten, w.TileAt(9, 9).Type())
				lp.AfterTick()
			}
			laps = append(laps, tr)
		}
		if !strings.Contains(laps[0], c.want) || !strings.Contains(laps[0], "tile=9 ") {
			t.Errorf("%s: lap 1 never reaches %q:\n%s", c.name, c.want, laps[0])
		}
		for k := range laps {
			if laps[k] != laps[0] {
				t.Errorf("%s: lap %d is not lap 1:\n%s", c.name, k+1, firstDiffLine(laps[0], laps[k]))
			}
		}
	}
}

// The per-person comparison with lap 1 sees a change in move, action or
// target and reports the tick; the digest also covers the end state.
func TestLoopComparesActionsAndState(t *testing.T) {
	w := emptyWorld(16)
	s := NewScheduler(w, 200, io.Discard)
	s.Wit = NewWitness(w, nil)
	p := placeNPC(t, w, idleGenome, 2, 2)
	lp := NewLoop(s, NewGA(testRng()), LoopConfig{L: 5, Seed: 1})
	extra := [][]int{{1, 0, 0}, {1, 0, 0}, {2, 0, 0}, {1, 1, 0}, {1, 0, 7}, nil, {1, 0, 0}}
	for lap, e := range extra {
		for tick := 0; tick < 5; tick++ {
			s.Tick()
			if tick == 3 && e != nil {
				lp.acted(p, e[0], e[1], int16(e[2])) // one more action this tick
			}
			if tick == 4 && lap == 6 {
				p.Gold++ // same actions as lap 1, different end state
			}
			lp.AfterTick()
		}
	}
	for k, rec := range lp.Records {
		l := rec.Castes["looper"]
		same := k == 0 || k == 1 || k == 6
		if (l.SameDay == 1) != same || (!same && (len(l.FirstDiff) != 1 || l.FirstDiff[0] != 3)) {
			t.Errorf("lap %d: same_day %d first_diff %v, want same=%v, first difference at tick 3", k+1, l.SameDay, l.FirstDiff, same)
		}
		if (rec.Digest == lp.Records[0].Digest) != (k <= 1) {
			t.Errorf("lap %d: digest %s vs lap 1 %s", k+1, rec.Digest, lp.Records[0].Digest)
		}
	}
}
