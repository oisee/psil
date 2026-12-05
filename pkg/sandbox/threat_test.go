package sandbox

import (
	"bytes"
	"io"
	"math/rand"
	"testing"
)

// threatSim: a 32x32 world without food, one rich patch with the nest, n
// persons standing in that patch, a loop of 60 ticks with the event at
// tick 20. Nobody starves: energy is topped up every tick.
type threatSim struct {
	w  *World
	s  *Scheduler
	lp *Loop
	t  *Threat
}

func newThreatSim(n int, noReset bool, mut func(*ThreatConfig)) *threatSim {
	rng := rand.New(rand.NewSource(2))
	w := NewWorld(32, rng)
	for i := range w.Grid {
		w.Grid[i] = MakeTile(TileEmpty)
	}
	w.FoodRate, w.FoodSight = 0, 5
	w.Yield = NewYield(4, 1, 0.5, 50, 1, 10, false, 2)
	s := NewScheduler(w, 200, io.Discard)
	s.Wit = NewWitness(w, &bytes.Buffer{})
	x0, y0, _, _ := w.patchBounds(int(w.Yield.Sched[0][0]))
	for i := 0; i < n; i++ {
		p := NewNPC(haltGenome)
		p.X, p.Y = x0+1+i%3, y0+1+i/3
		w.Spawn(p)
	}
	fc := DefaultForageConfig()
	fc.Kind = ForageRandom
	fc.Hop = 0 // they stay in the patch they are in unless the event moves them
	tc := DefaultThreatConfig()
	tc.Phase, tc.Lead, tc.Work = 20, 8, 30
	if mut != nil {
		mut(&tc)
	}
	lp := NewLoop(s, NewGA(rng), LoopConfig{L: 60, NoReset: noReset, Remember: 1, Seed: 2, Forage: &fc, Threat: &tc})
	return &threatSim{w, s, lp, s.Threat}
}

// laps lives k periods and returns their threat records.
func (ts *threatSim) laps(k int) []*ThreatLap {
	var out []*ThreatLap
	for len(out) < k {
		for _, p := range ts.w.NPCs {
			p.Energy = 100
		}
		ts.s.Tick()
		if rec := ts.lp.AfterTick(); rec != nil {
			out = append(out, rec.Threat)
		}
	}
	return out
}

func TestThreatStrikesWhoIsInThePatch(t *testing.T) {
	ts := newThreatSim(4, true, nil) // plan ignore
	out := NewNPC(haltGenome)        // a fifth person far away
	out.X, out.Y = (ts.t.X+16)%32, (ts.t.Y+16)%32
	ts.w.Spawn(out)
	out.Fg = NewForager(*ts.s.Forage, 16, out.X, out.Y, 99)
	out.Fg.Kind = ForageBrain
	if ts.w.PatchOf(out.X, out.Y) == ts.t.Patch {
		t.Fatal("test setup: the outsider is in the nest's patch")
	}
	for i := 0; i < 20; i++ {
		ts.s.Tick()
		ts.lp.AfterTick()
	}
	for _, p := range ts.lp.People {
		if p.Health != 100 {
			t.Fatalf("person %d has health %d before the event", p.ID, p.Health)
		}
	}
	ts.s.Tick()
	ts.lp.AfterTick() // tick 20 of the period: the event
	for _, p := range ts.lp.People {
		if p.Health != 50 || !p.Fg.Thr.Known {
			t.Fatalf("person %d in the patch: health %d known %v, want 50 and true", p.ID, p.Health, p.Fg.Thr.Known)
		}
	}
	if out.Health != 100 || out.Fg.Thr.Known {
		t.Fatalf("the outsider: health %d known %v", out.Health, out.Fg.Thr.Known)
	}

	none := newThreatSim(4, true, func(c *ThreatConfig) { c.NoNest = true })
	if r := none.laps(2); r[0].Struck+r[1].Struck != 0 || r[0].Nest || r[0].AtRisk != 4 {
		t.Fatalf("no nest: %+v", r[0])
	}
}

// Who remembers the event is out of the patch when it comes; who forgets it
// every period, or remembers it at another phase and place, is struck again.
func TestThreatDodgeNeedsTheRightMemory(t *testing.T) {
	for _, noReset := range []bool{false, true} {
		struck := func(mut func(*ThreatConfig)) (first, later int) {
			ts := newThreatSim(4, noReset, mut)
			r := ts.laps(6)
			for _, x := range r[1:] {
				later += x.Struck
			}
			return r[0].Struck, later
		}
		dodge := func(c *ThreatConfig) { c.Plan, c.Damage = PlanDodge, 10 }
		if a, b := struck(dodge); a != 4 || b != 0 {
			t.Fatalf("noReset=%v dodge: %d struck in period 1, %d later; want 4 and 0", noReset, a, b)
		}
		if a, b := struck(func(c *ThreatConfig) { dodge(c); c.Amnesia = true }); a != 4 || b != 20 {
			t.Fatalf("noReset=%v amnesia: %d struck in period 1, %d later; want 4 and 20", noReset, a, b)
		}
		if a, b := struck(func(c *ThreatConfig) { dodge(c); c.Scramble = true }); a != 4 || b < 15 {
			t.Fatalf("noReset=%v scrambled: %d struck in period 1, %d later; want 4 and nearly 20", noReset, a, b)
		}
		if a, b := struck(func(c *ThreatConfig) { c.Plan, c.Damage = PlanIgnore, 10 }); a != 4 || b != 20 {
			t.Fatalf("noReset=%v ignore: %d and %d", noReset, a, b)
		}
	}
	ts := newThreatSim(4, true, func(c *ThreatConfig) { c.Plan, c.Scramble, c.Damage = PlanDodge, true, 10 })
	ts.laps(1)
	for _, p := range ts.lp.People {
		if m := p.Fg.Thr; !m.Known || m.Phase == ts.t.Cfg.Phase || m.Patch == ts.t.Patch {
			t.Fatalf("scrambled memory holds the true event: %+v", m)
		}
	}
}

// Work removes the nest. In the periodic world it stays removed; in the
// loop it is back the next period, with all the work to do again.
func TestThreatFixLastsOnlyWithoutReset(t *testing.T) {
	fix := func(c *ThreatConfig) { c.Plan, c.Damage = PlanFix, 10 }
	per := newThreatSim(4, true, fix)
	r := per.laps(5)
	if !r[0].Nest || r[0].Struck != 4 {
		t.Fatalf("periodic, period 1: %+v", r[0])
	}
	work := 0
	for i, x := range r {
		work += x.Work
		if i >= 2 && (x.Nest || x.Struck != 0 || x.Work != 0) {
			t.Fatalf("periodic, period %d: the nest should be gone for good: %+v", i+1, x)
		}
	}
	if work != 30 || per.t.stands(per.w) || per.t.Removed == 0 {
		t.Fatalf("periodic: %d units of work (want 30), nest stands %v", work, per.t.stands(per.w))
	}

	loop := newThreatSim(4, false, fix)
	r = loop.laps(5)
	for i, x := range r {
		if !x.Nest {
			t.Fatalf("loop, period %d: the nest was not there at the event", i+1)
		}
		if i >= 1 && x.Work != 30 {
			t.Fatalf("loop, period %d: %d units of work, want 30 (all of it again)", i+1, x.Work)
		}
	}
	if !loop.t.stands(loop.w) || loop.t.HP != 30 {
		t.Fatalf("loop: after a reset the nest stands %v with hp %d", loop.t.stands(loop.w), loop.t.HP)
	}
}

// The probe: a mark that is still there a period later reads periodic, a
// mark that is gone reads reset; diag then fixes or dodges accordingly, and
// flipped does the opposite.
func TestThreatProbeTellsResetFromPeriodic(t *testing.T) {
	for _, c := range []struct {
		noReset  bool
		plan     byte
		diag     byte
		fixes    bool
		nestGone bool // after 6 periods
	}{
		{true, PlanDiag, DiagPeriodic, true, true},
		{false, PlanDiag, DiagReset, false, false},
		{true, PlanFlipped, DiagPeriodic, false, false},
		{false, PlanFlipped, DiagReset, true, false}, // works every period; the nest is back every period
	} {
		ts := newThreatSim(4, c.noReset, func(tc *ThreatConfig) { tc.Plan, tc.Damage = c.plan, 10 })
		r := ts.laps(6)
		marks, wrong, work := 0, 0, 0
		for _, x := range r {
			marks += x.Marks
			wrong += x.WrongDiag
			work += x.Work
		}
		for _, p := range ts.lp.People {
			if p.Fg.Thr.Diag != c.diag || ts.t.fixes(p.Fg) != c.fixes {
				t.Fatalf("noReset=%v plan %s: person %d reads %d and fixes=%v, want %d and %v", c.noReset, planNames[c.plan], p.ID,
					p.Fg.Thr.Diag, ts.t.fixes(p.Fg), c.diag, c.fixes)
			}
		}
		if marks != 4 || wrong != 0 {
			t.Fatalf("noReset=%v plan %s: %d marks, %d wrong readings", c.noReset, planNames[c.plan], marks, wrong)
		}
		if gone := !ts.t.stands(ts.w); gone != c.nestGone {
			t.Fatalf("noReset=%v plan %s: nest gone %v, want %v", c.noReset, planNames[c.plan], gone, c.nestGone)
		}
		if (work > 0) != c.fixes {
			t.Fatalf("noReset=%v plan %s: %d units of work", c.noReset, planNames[c.plan], work)
		}
	}

	// a mark that somebody removes in a world without reset reads "reset": the probe can be fooled
	ts := newThreatSim(1, true, func(tc *ThreatConfig) { tc.Plan, tc.Damage = PlanDiag, 10 })
	ts.laps(1)
	m := ts.lp.People[0].Fg.Thr
	if !m.Marked || ts.w.TileAt(m.MarkX, m.MarkY).Type() != TileMark {
		t.Fatalf("no mark on the ground after period 1: %+v", m)
	}
	ts.w.SetTile(m.MarkX, m.MarkY, MakeTile(TileEmpty))
	r := ts.laps(2)
	if ts.lp.People[0].Fg.Thr.Diag != DiagReset || r[0].WrongDiag+r[1].WrongDiag != 1 {
		t.Fatalf("a removed mark should read reset and be counted as wrong: diag %d, records %+v %+v", ts.lp.People[0].Fg.Thr.Diag, r[0], r[1])
	}
}

func TestThreatNestOutlivesDeathOnIt(t *testing.T) {
	ts := newThreatSim(1, true, nil)
	p := ts.lp.People[0]
	ts.w.ClearOcc(p.X, p.Y)
	p.X, p.Y = ts.t.X, ts.t.Y
	ts.w.SetOcc(p.X, p.Y, p.ID)
	p.Item, p.Health = ItemTool, 0
	ts.s.Tick()
	if !ts.t.stands(ts.w) {
		t.Fatal("the nest is gone because somebody died on it")
	}
}
