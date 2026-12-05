package sandbox

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/psilLang/psil/pkg/micro"
)

// temperSim is an empty world without a loop: an ordinary world whose
// persons are kept fed. Period 64 gives 32 bins of 2 ticks.
type temperSim struct {
	w *World
	s *Scheduler
}

func newTemperSim(size int, cfg TemperConfig) *temperSim {
	w := emptyWorld(size)
	s := NewScheduler(w, 200, io.Discard)
	s.Temper = &Temper{Cfg: cfg, Period: 64, Origin: 0}
	return &temperSim{w, s}
}

func (ts *temperSim) person(t *testing.T, temper byte, genome []byte, x, y int) *NPC {
	p := placeNPC(t, ts.w, genome, x, y)
	p.Habit = NewHabit(temper, ts.s.Temper.Cfg)
	return p
}

// until runs ticks up to, not including, the given world tick.
func (ts *temperSim) until(tick int, each func()) {
	for ts.w.Tick < tick {
		for _, p := range ts.w.NPCs {
			p.Energy, p.Health, p.Stress = 200, 100, 0
		}
		ts.s.Tick()
		if each != nil {
			each()
		}
	}
}

func (ts *temperSim) teleport(p *NPC, x, y int) {
	ts.w.ClearOcc(p.X, p.Y)
	p.X, p.Y = x, y
	ts.w.SetOcc(x, y, p.ID)
}

func reflexCfg() TemperConfig {
	cfg := DefaultTemperConfig()
	cfg.Reflex = true
	return cfg
}

// The two signals, on a person that stands still in an ordinary world.
func TestTemperSignals(t *testing.T) {
	ts := newTemperSim(32, DefaultTemperConfig())
	p := ts.person(t, TemperPlain, idleGenome, 10, 10)
	h := p.Habit

	// period 1 builds the trace: nothing is expected yet, nothing is familiar
	ts.until(64, func() {
		if h.Surprise != 0 || h.Familiarity != 0 {
			t.Fatalf("tick %d of period 1: surprise %d familiarity %d, want 0 0", ts.w.Tick, h.Surprise, h.Familiarity)
		}
	})
	// three matching periods saturate familiarity: 33, 66, 100, and it stays
	for k, want := range []int{33, 66, 100, 100} {
		ts.until(64*(k+2), nil)
		if h.Familiarity != want || h.Surprise != 0 {
			t.Fatalf("after %d matching periods: familiarity %d surprise %d, want %d 0", k+1, h.Familiarity, h.Surprise, want)
		}
	}
	if h.Thinks != 320 || h.SumSurprise != 0 {
		t.Fatalf("thinks %d, summed surprise %d; want 320 and 0", h.Thinks, h.SumSurprise)
	}

	// three cells from the habitual cell: 10 per cell, in every bin, and
	// every such bin costs 2 of the 96 familiarity steps
	ts.teleport(p, 13, 10)
	sum := h.SumSurprise
	ts.until(64*6, func() {
		if h.Surprise != 30 {
			t.Fatalf("tick %d, 3 cells off: surprise %d, want 30", ts.w.Tick, h.Surprise)
		}
	})
	if h.SumSurprise-sum != 64*30 {
		t.Fatalf("summed surprise grew by %d, want %d", h.SumSurprise-sum, 64*30)
	}
	if want := (96 - 2*32) * 100 / 96; h.Familiarity != want {
		t.Fatalf("after a period elsewhere: familiarity %d, want %d", h.Familiarity, want)
	}
	// the old cell is expected for three periods (it had three votes), then
	// the new one is
	ts.until(64*8, nil)
	if h.Surprise != 30 || h.Familiarity != 0 {
		t.Fatalf("third period elsewhere: surprise %d familiarity %d, want 30 0", h.Surprise, h.Familiarity)
	}
	ts.until(64*9, func() {
		if h.Surprise != 0 {
			t.Fatalf("tick %d: the new place still surprises (%d)", ts.w.Tick, h.Surprise)
		}
	})
	if h.Familiarity != 33 {
		t.Fatalf("first matching period at the new place: familiarity %d, want 33", h.Familiarity)
	}
	// distance counts up to 8 cells
	ts.teleport(p, 13, 25)
	ts.until(64*9+2, nil)
	if h.Surprise != 80 {
		t.Fatalf("15 cells off: surprise %d, want 80", h.Surprise)
	}

	// a person that was away for a whole period (dead, say) comes back in
	// the bin it left in: the bin is entered again all the same
	ts = newTemperSim(32, DefaultTemperConfig())
	p = ts.person(t, TemperPlain, idleGenome, 10, 10)
	ts.until(1, nil)
	ts.w.Tick = 64
	ts.teleport(p, 12, 10)
	ts.until(65, nil)
	if p.Habit.Surprise != 20 || p.Habit.Bins[0].Seen != 1 {
		t.Fatalf("back after a period away, 2 cells off: surprise %d, bin 0 lived %d times; want 20 and 1", p.Habit.Surprise, p.Habit.Bins[0].Seen)
	}
}

// Facts in the trace: one that is expected and does not occur, and one that
// occurs unexpected, each surprise by 20 in the bin after; an expectation
// fades when the fact stays away.
func TestTemperFactSurprise(t *testing.T) {
	ts := newTemperSim(32, DefaultTemperConfig())
	p := ts.person(t, TemperPlain, idleGenome, 10, 10)
	h := p.Habit
	// what happens to p, per period: an attack in bin 5 (tick 10) in
	// periods 1 and 2 only; a theft in bin 9 (tick 18) in period 3 only;
	// in period 6 both in bin 20 (tick 40)
	atBin6, atBin10, atBin21 := []int{}, []int{}, []int{}
	fams := []int{}
	ts.until(64*6, func() {
		period, tick := (ts.w.Tick-1)/64+1, (ts.w.Tick-1)%64
		switch {
		case tick == 10 && period <= 2:
			h.saw(FactAttack)
		case tick == 18 && period == 3:
			h.saw(FactTheft)
		case tick == 40 && period == 6:
			h.saw(FactAttack)
			h.saw(FactTheft)
		case tick == 12:
			atBin6 = append(atBin6, h.Surprise)
		case tick == 20:
			atBin10 = append(atBin10, h.Surprise)
		case tick == 42:
			atBin21 = append(atBin21, h.Surprise)
			if period == 6 && h.fam != 94 {
				t.Errorf("familiarity steps after a bin with unexpected facts: %d, want 96 - 2", h.fam)
			}
		case tick == 63:
			fams = append(fams, h.fam)
		}
	})
	// bin 6 follows the attack bin: fine in periods 1-2, missed in 3 and 4
	// (seen in 2 of 2, then 2 of 3 periods), no longer expected in 5 (2 of 4)
	if got := fmt.Sprint(atBin6); got != "[0 0 20 20 0 0]" {
		t.Errorf("surprise after the attack bin, per period: %s, want [0 0 20 20 0 0]", got)
	}
	if got := fmt.Sprint(atBin10); got != "[0 0 20 0 0 0]" {
		t.Errorf("surprise after the theft bin, per period: %s, want [0 0 20 0 0 0]", got)
	}
	if got := fmt.Sprint(atBin21); got != "[0 0 0 0 0 40]" {
		t.Errorf("surprise after the bin with two unexpected facts: %s, want [0 0 0 0 0 40]", got)
	}
	// familiarity steps: 0, 32, then a period with two mismatching bins
	// (30 - 4), one with one (31 - 2), then the cap of 96
	if got := fmt.Sprint(fams); got != "[0 32 58 87 96 96]" {
		t.Errorf("familiarity steps at the end of each period: %s, want [0 32 58 87 96 96]", got)
	}
	// only its own bin moved
	if h.Bins[5].Fact[FactAttack] != 2 || h.Bins[5].Seen != 6 || h.Bins[4].Fact[FactAttack] != 0 {
		t.Errorf("fact counts: bin 5 %+v, bin 4 %+v", h.Bins[5], h.Bins[4])
	}
}

// What a person does is part of the trace: a bin with unusual actions is
// not familiar. And facts reach the habit through the witness layer.
func TestTemperActionsAndWitnessedFacts(t *testing.T) {
	ts := newTemperSim(32, DefaultTemperConfig())
	ts.s.Wit = NewWitness(ts.w, nil)
	hitter := []byte{micro.OpActAttack, 0x00, micro.OpHalt}
	a := ts.person(t, TemperPlain, hitter, 10, 10)
	v := ts.person(t, TemperPlain, idleGenome, 11, 10)
	far := ts.person(t, TemperPlain, idleGenome, 30, 30)
	eater := ts.person(t, TemperPlain, []byte{micro.OpActEat, 0x00, micro.OpHalt}, 30, 5) // eats air: an action, no fact
	ts.until(128, nil)
	if eater.Habit.Bins[3].Acts != 1<<ActionEat || eater.Habit.fam != 32 {
		t.Fatalf("eater: habitual actions %b, familiarity steps %d", eater.Habit.Bins[3].Acts, eater.Habit.fam)
	}
	if a.Habit.Bins[3].Acts != 1<<ActionAttack || v.Habit.Bins[3].Acts != 0 {
		t.Fatalf("habitual actions: hitter %b, victim %b", a.Habit.Bins[3].Acts, v.Habit.Bins[3].Acts)
	}
	for _, p := range []*NPC{a, v} {
		if p.Habit.Bins[3].Fact[FactAttack] != 2 || p.Habit.Surprise != 0 || p.Habit.fam != 32 {
			t.Fatalf("person %d: attack seen in %d of 2 periods, surprise %d, familiarity steps %d",
				p.ID, p.Habit.Bins[3].Fact[FactAttack], p.Habit.Surprise, p.Habit.fam)
		}
	}
	if far.Habit.Bins[3].Fact[FactAttack] != 0 {
		t.Fatalf("a person out of sight has the attack in its trace")
	}
	// the hitter stops hitting: its own actions and the missing fact make
	// every bin unfamiliar for both; the far one is not touched
	a.Genome = idleGenome
	eater.Genome = idleGenome
	ts.until(192, nil)
	if eater.Habit.fam != 0 || eater.Habit.Surprise != 0 {
		t.Fatalf("eater stopped eating: familiarity steps %d, surprise %d; want 0 0 (unusual actions are unfamiliar, not surprising)", eater.Habit.fam, eater.Habit.Surprise)
	}
	if a.Habit.fam != 0 || v.Habit.fam != 0 || far.Habit.fam != 64 {
		t.Fatalf("familiarity steps after the change: hitter %d victim %d far %d, want 0 0 64", a.Habit.fam, v.Habit.fam, far.Habit.fam)
	}
	if a.Habit.Surprise != 20 || v.Habit.Surprise != 20 {
		t.Fatalf("surprise at the missing attack: hitter %d victim %d, want 20 20", a.Habit.Surprise, v.Habit.Surprise)
	}
	// two votes for "attack" are outvoted after two periods without
	ts.until(64*4+8, nil)
	if a.Habit.Bins[3].Acts != 0 || eater.Habit.Bins[3].Acts != 0 {
		t.Fatalf("habitual actions two periods after stopping: hitter %b, eater %b; want none", a.Habit.Bins[3].Acts, eater.Habit.Bins[3].Acts)
	}
}

// The rule that turns signals into a reflex.
func TestTemperDecide(t *testing.T) {
	tm := &Temper{Cfg: reflexCfg()}
	cases := []struct {
		name                  string
		sameness, novelty     int
		surprise, familiarity int
		inForce               byte
		want                  byte
	}{
		{"calm", 100, 100, 40, 40, ReflexNone, ReflexNone},
		{"high sameness, surprise 41", 100, 50, 41, 0, ReflexNone, ReflexKeep},
		{"low sameness, surprise 80", 50, 50, 80, 0, ReflexNone, ReflexNone},
		{"low sameness, surprise 82", 50, 50, 82, 0, ReflexNone, ReflexKeep},
		{"high novelty, familiarity 41", 50, 100, 0, 41, ReflexNone, ReflexSeek},
		{"low novelty, familiarity 80", 100, 50, 0, 80, ReflexNone, ReflexNone},
		{"low novelty, familiarity 82", 100, 50, 0, 82, ReflexNone, ReflexSeek},
		{"both above, seek larger", 100, 100, 50, 60, ReflexNone, ReflexSeek},
		{"both above, keep larger", 100, 100, 70, 60, ReflexNone, ReflexKeep},
		{"both above, tie", 100, 100, 60, 60, ReflexNone, ReflexKeep},
		{"keep holds down to the release", 100, 100, 21, 0, ReflexKeep, ReflexKeep},
		{"keep lets go at the release", 100, 100, 20, 0, ReflexKeep, ReflexNone},
		{"seek holds down to the release", 100, 100, 0, 21, ReflexSeek, ReflexSeek},
		{"seek lets go at the release", 100, 100, 0, 20, ReflexSeek, ReflexNone},
		{"holding does not carry over to the other", 100, 100, 30, 0, ReflexSeek, ReflexNone},
		{"held seek against starting keep, keep larger", 100, 100, 50, 30, ReflexSeek, ReflexKeep},
		{"held seek against weak keep", 100, 100, 30, 35, ReflexSeek, ReflexSeek},
	}
	for _, c := range cases {
		h := &Habit{Sameness: c.sameness, Novelty: c.novelty, Surprise: c.surprise, Familiarity: c.familiarity, Reflex: c.inForce}
		if got := tm.decide(h); got != c.want {
			t.Errorf("%s: reflex %d, want %d", c.name, got, c.want)
		}
		tm.Cfg.Reflex = false
		if got := tm.decide(h); got != ReflexNone {
			t.Errorf("%s: reflex %d although reflexes are off", c.name, got)
		}
		tm.Cfg.Reflex = true
	}
}

// Sameness: a keeper that is moved six cells away walks back until it is
// within two cells (surprise 20 = the release); a plain person and a keeper
// without the reflex flag stay where they were put.
func TestTemperKeeperWalksBack(t *testing.T) {
	run := func(cfg TemperConfig) (k, p *NPC, xs []int) {
		ts := newTemperSim(32, cfg)
		k = ts.person(t, TemperKeeper, idleGenome, 10, 10)
		p = ts.person(t, TemperPlain, idleGenome, 10, 20)
		ts.until(128, nil)
		ts.teleport(k, 16, 10)
		ts.teleport(p, 16, 20)
		ts.until(140, func() { xs = append(xs, k.X) })
		return
	}
	k, p, xs := run(reflexCfg())
	if got := fmt.Sprint(xs); got != "[15 14 13 12 12 12 12 12 12 12 12 12]" {
		t.Errorf("keeper's x after being moved to 16: %s, want one step a tick back to 12", got)
	}
	if k.Y != 10 || k.Habit.KeepFires != 4 || k.Habit.KeepBins != 2 || k.Habit.SeekFires != 0 {
		t.Errorf("keeper: y %d, keep fires %d in %d bins, seek fires %d; want 10, 4, 2, 0", k.Y, k.Habit.KeepFires, k.Habit.KeepBins, k.Habit.SeekFires)
	}
	if p.X != 16 || p.Habit.KeepFires != 0 || p.Habit.Surprise != 60 {
		t.Errorf("plain person: x %d, keep fires %d, surprise %d; want 16, 0, 60", p.X, p.Habit.KeepFires, p.Habit.Surprise)
	}
	k, _, _ = run(DefaultTemperConfig())
	if k.X != 16 || k.Habit.KeepFires != 0 || k.Habit.Surprise != 60 {
		t.Errorf("keeper without the reflex flag: x %d, keep fires %d, surprise %d; want 16, 0, 60", k.X, k.Habit.KeepFires, k.Habit.Surprise)
	}
	// a wall in the way: the step goes around it
	ts := newTemperSim(32, reflexCfg())
	k = ts.person(t, TemperKeeper, idleGenome, 10, 10)
	ts.until(128, nil)
	ts.teleport(k, 14, 11)
	ts.w.SetTile(14, 10, MakeTile(TileWall))
	ts.w.SetTile(13, 11, MakeTile(TileWall))
	if dir := ts.w.stepToward(14, 11, 10, 10); dir != DirWest {
		t.Fatalf("first choice toward (10,10) from (14,11) is %d, want west", dir)
	}
	ts.w.SetTile(14, 10, MakeTile(TileEmpty))
	if dir := ts.w.stepToward(14, 11, 10, 10); dir != DirNorth {
		t.Fatalf("west is walled: step %d, want north", dir)
	}

	// the target is where the person usually is when the next bin begins;
	// only if that is unknown, where it usually is in this one
	ts = newTemperSim(32, reflexCfg())
	k = ts.person(t, TemperKeeper, idleGenome, 12, 12)
	h := k.Habit
	h.bin, h.Reflex = 3, ReflexKeep
	h.Bins[3] = habitBin{X: 10, Y: 10, CellN: 1}
	h.Bins[4] = habitBin{X: 10, Y: 14, CellN: 1}
	if dir := ts.s.Temper.reflex(ts.w, k, DirEast); dir != DirSouth {
		t.Fatalf("keep steps %d, want south, toward the next bin's cell", dir)
	}
	if dir := ts.s.Temper.reflex(ts.w, k, DirEast); dir != DirNone {
		t.Fatalf("second move in the same tick: %d, want none", dir)
	}
	h.stepped, h.Bins[4].CellN = false, 0
	if dir := ts.s.Temper.reflex(ts.w, k, DirEast); dir != DirNorth {
		t.Fatalf("keep steps %d, want north, toward this bin's cell when the next is unknown", dir)
	}

	// a brain that asks for two moves a tick still gets one reflex step
	twice := []byte{micro.OpActMove, DirNorth, micro.OpActMove, DirNorth, micro.OpHalt}
	ts = newTemperSim(32, reflexCfg())
	k = ts.person(t, TemperKeeper, twice, 10, 4)
	ts.until(128, nil)
	if k.Y != 0 {
		t.Fatalf("the double mover is at y %d, want 0", k.Y)
	}
	ts.teleport(k, 16, 0)
	ts.until(130, nil)
	if k.X != 14 || k.Y != 0 || k.Habit.KeepFires != 2 {
		t.Fatalf("double mover two ticks after being moved to 16: x %d y %d, %d keep fires; want 14, 0, 2", k.X, k.Y, k.Habit.KeepFires)
	}
}

// Novelty: a seeker that stands still leaves when it has matched its trace
// for 40 bins (familiarity 41 of 100, above 40): bin 7 of period 3, tick
// 142. It walks while familiarity is above 20: 10 bins, 20 cells. A plain
// person needs familiarity above 80: bin 14 of period 4, tick 220.
func TestTemperSeekerLeaves(t *testing.T) {
	ts := newTemperSim(64, reflexCfg())
	s := ts.person(t, TemperSeeker, idleGenome, 30, 20)
	p := ts.person(t, TemperPlain, idleGenome, 30, 40)
	ts.until(142, nil)
	if s.X != 30 || s.Y != 20 || s.Habit.SeekFires != 0 {
		t.Fatalf("seeker moved before tick 142: at %d,%d", s.X, s.Y)
	}
	ts.until(143, nil)
	if d := abs(s.X-30) + abs(s.Y-20); d != 1 || s.Habit.SeekFires != 1 {
		t.Fatalf("seeker at tick 142: %d cells from home, %d seek fires; want 1 and 1", d, s.Habit.SeekFires)
	}
	ts.until(219, nil)
	if d := abs(s.X-30) + abs(s.Y-20); d != 20 || s.Habit.SeekFires != 20 || s.Habit.SeekBins != 10 || s.Habit.Reflex != ReflexNone {
		t.Fatalf("seeker's walk: %d cells in %d ticks over %d bins, reflex now %d; want 20, 20, 10, none", d, s.Habit.SeekFires, s.Habit.SeekBins, s.Habit.Reflex)
	}
	if s.X != 30 && s.Y != 20 {
		t.Fatalf("seeker did not keep its direction: at %d,%d", s.X, s.Y)
	}
	ts.until(220, nil)
	if p.X != 30 || p.Y != 40 || p.Habit.SeekFires != 0 {
		t.Fatalf("plain person moved before tick 220: at %d,%d", p.X, p.Y)
	}
	ts.until(224, nil)
	if d := abs(p.X-30) + abs(p.Y-40); d != 4 || p.Habit.KeepFires != 0 {
		t.Fatalf("plain person at tick 223: %d cells from home, want 4", d)
	}
}

// The seek reflex goes where the person has been least.
func TestTemperLeastVisited(t *testing.T) {
	w := emptyWorld(64) // regions of 8x8 cells
	p := placeNPC(t, w, idleGenome, 28, 28)
	h := NewHabit(TemperSeeker, reflexCfg())
	region := func(x, y int) *uint16 { return &h.Visits[y/8*8+x/8] }
	*region(28, 20), *region(36, 28), *region(28, 36), *region(20, 28) = 5, 7, 2, 9 // N E S W
	if dir := h.leastVisited(w, p); dir != DirSouth {
		t.Fatalf("least visited is south; got %d", dir)
	}
	w.SetTile(28, 29, MakeTile(TileWall))
	if dir := h.leastVisited(w, p); dir != DirNorth {
		t.Fatalf("south is walled, north is next; got %d", dir)
	}
	// ties: the direction last moved in, else a fixed order per person
	*region(28, 20), *region(36, 28), *region(20, 28) = 3, 3, 3
	first := h.leastVisited(w, p)
	p.LastDir = DirWest
	if dir := h.leastVisited(w, p); dir != DirWest || first == DirSouth || first == DirNone {
		t.Fatalf("tie: got %d with last direction west, %d without", dir, first)
	}
	// at the edge of the map there is no region beyond
	w2 := emptyWorld(64)
	q := placeNPC(t, w2, idleGenome, 60, 3)
	for i := 0; i < 20; i++ {
		if dir := h.leastVisited(w2, q); dir == DirNorth || dir == DirEast {
			t.Fatalf("seek heads off the map: %d", dir)
		}
		h.Visits[i]++
	}
	// the map is filled in by living: 3 ticks at (28,28)
	ts := newTemperSim(64, DefaultTemperConfig())
	r := ts.person(t, TemperPlain, idleGenome, 28, 28)
	ts.until(3, nil)
	if got := r.Habit.Visits[3*8+3]; got != 3 {
		t.Fatalf("visit count of the home region after 3 ticks: %d", got)
	}
	ts.until(66, nil) // and kept across periods
	if got := r.Habit.Visits[3*8+3]; got != 66 {
		t.Fatalf("visit count of the home region after 66 ticks: %d", got)
	}
}

// Both drives high: the walk away is cut short by the pull back. Out for 6
// ticks, back for 4, one switch; a seeker in the same spot walks 20 cells.
func TestTemperBothGoesOutAndComesBack(t *testing.T) {
	ts := newTemperSim(64, reflexCfg())
	b := ts.person(t, TemperBoth, idleGenome, 30, 20)
	far := 0
	ts.until(219, func() {
		if d := abs(b.X-30) + abs(b.Y-20); d > far {
			far = d
		}
	})
	h := b.Habit
	if d := abs(b.X-30) + abs(b.Y-20); far != 6 || d != 2 {
		t.Errorf("both: farthest %d cells, ends %d cells from home; want 6 and 2", far, d)
	}
	if h.SeekFires != 6 || h.KeepFires != 4 || h.Switches != 1 {
		t.Errorf("both: %d seek fires, %d keep fires, %d switches; want 6, 4, 1", h.SeekFires, h.KeepFires, h.Switches)
	}
}

// In a loop. Without the reflex flag the bookkeeping changes nothing. With
// it nobody can act before lap 3 (familiarity needs 40 matching bins, lap 1
// has none to match), in lap 3 the seek reflex of the high-novelty persons
// fires and the day stops replaying. Pure keepers with no novelty drive
// leave the day alone.
func TestTemperInLoop(t *testing.T) {
	mix := DefaultTemperConfig()
	base := loopSim(1, LoopConfig{L: 120, Remember: 1}, 5, nil)
	off := loopSim(1, LoopConfig{L: 120, Remember: 1, Temper: &mix}, 5, nil)
	for k := range base.traces {
		if off.traces[k] != base.traces[k] || off.lp.Records[k].Digest != base.lp.Records[k].Digest {
			t.Fatalf("lap %d: habit traces alone changed the run:\n%s", k+1, firstDiffLine(base.traces[k], off.traces[k]))
		}
	}
	if base.lp.Records[0].Tempers != nil || strings.Contains(base.chron, "tempers") {
		t.Fatalf("temperament records without temperaments")
	}
	famLast := 0.0
	for k, rec := range off.lp.Records {
		n, fam, thinks := 0, 0.0, 0
		for name, tl := range rec.Tempers {
			n += tl.N
			fam += tl.Familiar * float64(tl.Thinks)
			thinks += tl.Thinks
			if tl.Fired+tl.KeepFires+tl.SeekFires+tl.EverDiff != 0 || tl.SameDay != tl.N {
				t.Fatalf("lap %d, %s: something fired or changed with reflexes off: %+v", k+1, name, tl)
			}
			if k > 0 && (tl.SameAct != tl.Ticks || tl.SameCell != tl.BothAlive || tl.Dist != 0 || tl.Ticks == 0) {
				t.Fatalf("lap %d, %s: an exact replay must match lap 1 tick for tick: %+v", k+1, name, tl)
			}
			if tl.Cells != off.lp.Records[0].Tempers[name].Cells || tl.Cells < tl.N || tl.Food != off.lp.Records[0].Tempers[name].Food {
				t.Fatalf("lap %d, %s: cells %d food %d", k+1, name, tl.Cells, tl.Food)
			}
			if tl.Surprise != 0 || tl.Thinks != off.lp.Records[0].Tempers[name].Thinks || tl.Thinks < tl.N {
				t.Fatalf("lap %d, %s: surprise %g, %d ticks lived in an exact replay", k+1, name, tl.Surprise, tl.Thinks)
			}
		}
		fam /= float64(thinks)
		if n != len(off.lp.People) || len(rec.Tempers) != 4 {
			t.Fatalf("lap %d: %d persons in %d temperaments, want %d in 4", k+1, n, len(rec.Tempers), len(off.lp.People))
		}
		if (k == 0 && fam != 0) || (k > 0 && fam <= famLast) {
			t.Fatalf("lap %d: mean familiarity %g after %g; want 0 in lap 1, then rising", k+1, fam, famLast)
		}
		famLast = fam
	}
	food := 0
	for _, tl := range off.lp.Records[0].Tempers {
		food += tl.Food
	}
	if food == 0 {
		t.Fatalf("nobody ate in lap 1: the food count proves nothing")
	}

	cfg := reflexCfg()
	on := loopSim(1, LoopConfig{L: 120, Remember: 1, Temper: &cfg}, 5, nil)
	for k := 0; k < 2; k++ {
		if on.traces[k] != base.traces[k] {
			t.Fatalf("lap %d changed although no reflex can fire before lap 3:\n%s", k+1, firstDiffLine(base.traces[k], on.traces[k]))
		}
	}
	r3 := on.lp.Records[2].Tempers
	if on.traces[2] == base.traces[2] || r3["seeker"].SeekFires+r3["both"].SeekFires == 0 {
		t.Fatalf("lap 3: nobody sought: %+v %+v", r3["seeker"], r3["both"])
	}
	if r3["plain"].SeekFires+r3["keeper"].SeekFires != 0 {
		t.Fatalf("lap 3: low-novelty persons sought (they need familiarity above 80, lap 4)")
	}
	ff := r3["seeker"].FirstFire
	if r3["both"].FirstFire >= 0 && (ff < 0 || r3["both"].FirstFire < ff) {
		ff = r3["both"].FirstFire
	}
	if ff != 27 { // bin 7 of 32 begins at tick ceil(7*120/32) = 27
		t.Fatalf("lap 3: first reflex at tick %d, want 27", ff)
	}
	fired, diff, moved := 0, 0, 0
	for _, tl := range r3 {
		fired += tl.Fired
		diff += tl.N - tl.SameDay
		moved += tl.BothAlive - tl.SameCell
		if tl.EverFired != tl.Fired || tl.EverDiff != tl.N-tl.SameDay || len(tl.FirstDiff) != tl.N-tl.SameDay {
			t.Fatalf("lap 3: cumulative counts: %+v", tl)
		}
		for _, d := range tl.FirstDiff {
			if d < 27 {
				t.Fatalf("lap 3: somebody differed from lap 1 at tick %d, before the first reflex", d)
			}
		}
	}
	if fired == 0 || diff < fired || moved == 0 {
		t.Fatalf("lap 3: %d persons fired, %d differ from lap 1, %d person-ticks in another cell", fired, diff, moved)
	}
	ticks, sameAct, dist := 0, 0, 0
	for _, tl := range r3 {
		ticks, sameAct, dist = ticks+tl.Ticks, sameAct+tl.SameAct, dist+tl.Dist
	}
	if sameAct >= ticks || sameAct < ticks/4 || dist < moved {
		t.Fatalf("lap 3: %d of %d person-ticks with the lap-1 action, distance %d over %d displaced ticks", sameAct, ticks, dist, moved)
	}
	last := on.lp.Records[4].Tempers
	for name, tl := range last {
		if tl.EverFired < r3[name].EverFired || tl.EverDiff < r3[name].EverDiff {
			t.Fatalf("lap 5, %s: cumulative counts went down", name)
		}
	}

	pure := reflexCfg()
	pure.Mix = [numTempers]float64{TemperKeeper: 1}
	pure.Low = 0
	keep := loopSim(1, LoopConfig{L: 120, Remember: 1, Temper: &pure}, 5, nil)
	for k := range keep.traces {
		if keep.traces[k] != base.traces[k] {
			t.Fatalf("lap %d: keepers without a novelty drive changed a day that replays", k+1)
		}
	}
	if tl := keep.lp.Records[4].Tempers["keeper"]; tl.N != len(keep.lp.People) || tl.EverFired != 0 {
		t.Fatalf("pure keepers: %+v", tl)
	}
}

// The per-lap counts start again every lap, also where nothing is reset.
func TestTemperLapCounts(t *testing.T) {
	w := emptyWorld(32)
	s := NewScheduler(w, 200, io.Discard)
	s.Wit = NewWitness(w, nil)
	p := placeNPC(t, w, idleGenome, 5, 5)
	cfg := DefaultTemperConfig()
	cfg.Mix = [numTempers]float64{TemperPlain: 1}
	lp := NewLoop(s, NewGA(testRng()), LoopConfig{L: 8, Remember: 1, NoReset: true, Seed: 1, Temper: &cfg})
	for lap := 0; lap < 3; lap++ {
		if lap == 1 { // lap 2 is lived three cells away
			w.ClearOcc(p.X, p.Y)
			p.X = 8
			w.SetOcc(p.X, p.Y, p.ID)
		}
		for tick := 0; tick < 8; tick++ {
			s.Tick()
			lp.AfterTick()
		}
	}
	for k, rec := range lp.Records {
		tl := rec.Tempers["plain"]
		want := TemperLap{N: 1, Alive: 1, SameDay: 1, FirstFire: -1, Thinks: 8, Cells: 1, FitMean: tl.FitMean, Surprise: tl.Surprise, Familiar: tl.Familiar}
		if k > 0 {
			want.Ticks, want.SameAct, want.BothAlive, want.Dist = 8, 8, 8, 24
		}
		if got := fmt.Sprintf("%+v", *tl); got != fmt.Sprintf("%+v", want) {
			t.Errorf("lap %d:\n got  %s\n want %s", k+1, got, fmt.Sprintf("%+v", want))
		}
		// one vote for the first cell: lap 2 surprises, lap 3 is at home again
		if wantS := []float64{0, 30, 0}[k]; tl.Surprise != wantS || (tl.Familiar > 0) != (k == 2) {
			t.Errorf("lap %d: mean surprise %g (want %g), mean familiarity %g", k+1, tl.Surprise, wantS, tl.Familiar)
		}
	}
}

// Who gets a temperament: the persons that remember, in the shares of the
// mix, the same ones whether reflexes are on or not; castes are untouched.
func TestTemperAssignment(t *testing.T) {
	mix := DefaultTemperConfig()
	on := reflexCfg()
	cfgs := []LoopConfig{
		{L: 30, Remember: 0.5, Develop: 0.25},
		{L: 30, Remember: 0.5, Develop: 0.25, Temper: &mix},
		{L: 30, Remember: 0.5, Develop: 0.25, Temper: &on},
	}
	var runs []*loopRun
	for _, c := range cfgs {
		runs = append(runs, loopSim(3, c, 3, nil))
	}
	for k := range runs[0].traces {
		// the developers' GA draws what it draws without temperaments
		if runs[1].traces[k] != runs[0].traces[k] {
			t.Fatalf("lap %d: assigning temperaments changed the run:\n%s", k+1, firstDiffLine(runs[0].traces[k], runs[1].traces[k]))
		}
	}
	count := map[byte]int{}
	for i, p := range runs[1].lp.People {
		if runs[1].lp.Caste[i] != runs[0].lp.Caste[i] {
			t.Fatalf("person %d: caste changed with temperaments", p.ID)
		}
		q := runs[2].lp.People[i]
		if (p.Habit != nil) != remembers(runs[1].lp.Caste[i]) {
			t.Fatalf("person %d (%s): has a habit = %v", p.ID, CasteName(runs[1].lp.Caste[i]), p.Habit != nil)
		}
		if p.Habit == nil {
			continue
		}
		if q.Habit == nil || q.Habit.Temper != p.Habit.Temper {
			t.Fatalf("person %d: temperament depends on the reflex flag", p.ID)
		}
		count[p.Habit.Temper]++
		wantS, wantN := 50, 50
		if p.Habit.Temper == TemperKeeper || p.Habit.Temper == TemperBoth {
			wantS = 100
		}
		if p.Habit.Temper == TemperSeeker || p.Habit.Temper == TemperBoth {
			wantN = 100
		}
		if p.Habit.Sameness != wantS || p.Habit.Novelty != wantN {
			t.Fatalf("%s: drives %d/%d", TemperName(p.Habit.Temper), p.Habit.Sameness, p.Habit.Novelty)
		}
	}
	total := 0
	for tp := TemperPlain; tp < numTempers; tp++ {
		total += count[byte(tp)]
		if d := count[byte(tp)] - count[TemperPlain]; d < -1 || d > 1 || count[byte(tp)] == 0 {
			t.Fatalf("shares are not equal: %v", count)
		}
	}
	if total < 8 || count[TemperNone] != 0 {
		t.Fatalf("%d persons with a temperament: %v", total, count)
	}
	if !strings.Contains(runs[1].chron, `"tempers":["`) || strings.Contains(runs[0].chron, "tempers") {
		t.Fatalf("the loop line must list temperaments exactly when they are on")
	}
	one := reflexCfg()
	one.Mix, _ = ParseTemperMix("seeker:3, keeper:1")
	r := loopSim(3, LoopConfig{L: 30, Remember: 1, Temper: &one}, 1, nil)
	tl := r.lp.Records[0].Tempers
	if len(tl) != 2 || tl["seeker"].N < 2*tl["keeper"].N || tl["keeper"].N == 0 {
		t.Fatalf("mix seeker:3,keeper:1 gave %d temperaments, seeker %+v", len(tl), tl["seeker"])
	}
	if _, err := ParseTemperMix("dreamer:1"); err == nil {
		t.Fatalf("unknown temperament accepted")
	}
}

// Mechanism (b): the sensors exist only with Reward, and the drive term
// decides which developers the GA rewrites.
func TestTemperRewardSensorsAndDrive(t *testing.T) {
	// walks east while sensor 32 (familiarity) is non-zero
	walker := []byte{micro.OpRing0R, Ring0Familiar, micro.OpJumpZ, 0x02, micro.OpActMove, DirEast, micro.OpHalt}
	for _, reward := range []bool{true, false} {
		cfg := DefaultTemperConfig()
		cfg.Reward = reward
		ts := newTemperSim(32, cfg)
		p := ts.person(t, TemperPlain, walker, 5, 5)
		bare := placeNPC(t, ts.w, walker, 5, 9) // no habit: its sensors read 0
		ts.until(64, nil)
		if p.X != 5 {
			t.Fatalf("reward %v: walked in period 1, nothing is familiar yet", reward)
		}
		ts.until(66, nil)
		if want := map[bool]int{true: 7, false: 5}[reward]; p.X != want || bare.X != 5 {
			t.Fatalf("reward %v: x %d (person without a habit: %d), want %d and 5", reward, p.X, bare.X, want)
		}
		ts.teleport(p, 20, 20)
		ts.w.NPCs = ts.w.NPCs[:1] // p thinks last: the VM keeps its sensors
		ts.until(68, nil)
		if want := map[bool]int16{true: 80, false: 0}[reward]; ts.s.vm.MemRead(Ring0Surprise) != want {
			t.Fatalf("reward %v: sensor 31 reads %d, want %d", reward, ts.s.vm.MemRead(Ring0Surprise), want)
		}
	}

	// eight developers that remember; the two with the highest gain are
	// the only ones surprised all lap
	for _, reward := range []bool{true, false} {
		w := emptyWorld(16)
		s := NewScheduler(w, 200, io.Discard)
		s.Wit = NewWitness(w, nil)
		var people []*NPC
		for i := 0; i < 8; i++ {
			g := append([]byte{micro.OpNum0 + byte(i), micro.OpDrop}, make([]byte, 14)...)
			people = append(people, placeNPC(t, w, append(g, micro.OpHalt), 2*i, 3))
		}
		s.Tick()
		cfg := DefaultTemperConfig()
		cfg.Mix = [numTempers]float64{TemperKeeper: 1}
		cfg.Reward = reward
		lp := NewLoop(s, NewGA(testRng()), LoopConfig{L: 5, Both: 1, Seed: 1, Temper: &cfg})
		for tick := 0; tick < 5; tick++ {
			s.Tick()
			if tick == 4 {
				for i, p := range people {
					p.Fitness = lp.base[lp.index[p.ID]] + 100 + i
					if i >= 6 {
						p.Habit.SumSurprise += 100 * p.Habit.Thinks
					}
				}
			}
			lp.AfterTick()
		}
		for i, p := range people {
			rewritten := i < 2
			if reward {
				rewritten = i >= 6
			}
			if (p.BrainSwaps == 1) != rewritten {
				t.Errorf("reward %v: person %d (gain %d) has %d brain swaps", reward, i, 100+i, p.BrainSwaps)
			}
		}
		k := lp.Records[0].Tempers["keeper"]
		if want := map[bool]float64{true: -75, false: 0}[reward]; k.Drive != want || k.N != 8 || k.FitMean != 103.5 {
			t.Errorf("reward %v: record %+v, want drive %g", reward, k, want)
		}
	}
}

// The food patch: new food falls only in the chosen quarter, and the loop
// moves it every K laps.
func TestFoodPatch(t *testing.T) {
	corners := [][2]int{{0, 0}, {16, 16}, {16, 0}, {0, 16}}
	for q, c := range corners {
		w := emptyWorld(32)
		w.FoodRate, w.MaxFood = 1, 400
		w.SetFoodPatch(q)
		for i := 0; i < 150; i++ {
			w.RespawnFood()
		}
		in, out := 0, 0
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				if w.TileAt(x, y).Type() != TileFood {
					continue
				}
				if x >= c[0] && x < c[0]+16 && y >= c[1] && y < c[1]+16 {
					in++
				} else {
					out++
				}
			}
		}
		if in < 100 || out != 0 {
			t.Fatalf("patch %d: %d food tiles inside, %d outside", q, in, out)
		}
		w.SetFoodPatch(-1)
		for i := 0; i < 150; i++ {
			w.RespawnFood()
		}
		if w.FoodCount() <= in || w.PatchSide != 0 {
			t.Fatalf("patch lifted: food %d after %d", w.FoodCount(), in)
		}
	}
	for _, c := range []struct {
		k    int
		want string
	}{{2, "[0 0 1 1 2 2 3 3 0]"}, {-1, "[0 0 0 0 0 0 0 0 0]"}, {1, "[0 1 2 3 0 1 2 3 0]"}} {
		var got, real []int
		hook := func(r *loopRun, lap, tick int) {
			if tick == 0 {
				w := r.s.World
				real = append(real, map[[2]int]int{{0, 0}: 0, {12, 12}: 1, {12, 0}: 2, {0, 12}: 3}[[2]int{w.PatchX, w.PatchY}])
				if w.PatchSide != 12 {
					t.Fatalf("K=%d lap %d: patch side %d, want 12", c.k, lap+1, w.PatchSide)
				}
			}
		}
		r := loopSim(1, LoopConfig{L: 20, Patch: c.k, NoReset: true}, 9, hook)
		for _, rec := range r.lp.Records {
			got = append(got, *rec.Patch)
		}
		if fmt.Sprint(got) != c.want || fmt.Sprint(real) != c.want {
			t.Fatalf("K=%d: recorded %v, in the world %v, want %s", c.k, got, real, c.want)
		}
	}
	if r := loopSim(1, LoopConfig{L: 20}, 2, nil); r.lp.Records[0].Patch != nil || r.s.World.PatchSide != 0 {
		t.Fatalf("patch on without being asked for")
	}
}

// Variants of the familiarity signal. Near: a bin that begins within that
// many cells of the habitual cell is still familiar. Place: familiarity is
// the time recently spent in the current region, whatever the phase.
func TestTemperNearAndPlace(t *testing.T) {
	for _, near := range []int{0, 2, 3} {
		cfg := DefaultTemperConfig()
		cfg.Near = near
		ts := newTemperSim(32, cfg)
		p := ts.person(t, TemperPlain, idleGenome, 10, 10)
		ts.until(128, nil)
		ts.teleport(p, 13, 10)
		ts.until(192, nil)
		// 32 steps after two periods; a third period three cells away adds
		// 32 if that is near enough and takes 64 away if not
		if want := map[bool]int{true: 64, false: 0}[near >= 3]; p.Habit.fam != want || p.Habit.Surprise != 30 {
			t.Errorf("near %d: familiarity steps %d (want %d), surprise %d (want 30)", near, p.Habit.fam, want, p.Habit.Surprise)
		}
	}

	cfg := reflexCfg()
	cfg.Place = true
	ts := newTemperSim(64, cfg) // regions of 8x8 cells, period 64
	s := ts.person(t, TemperSeeker, idleGenome, 30, 20)
	p := ts.person(t, TemperPlain, idleGenome, 30, 40)
	// the seeker has spent 27 of 64 ticks here when tick 26 begins (42 > 40)
	ts.until(26, nil)
	if s.X != 30 || s.Habit.Familiarity != 39 {
		t.Fatalf("seeker before tick 26: x %d, place familiarity %d; want 30 and 39", s.X, s.Habit.Familiarity)
	}
	// it crosses into the next region (x 32) and is released there
	ts.until(30, nil)
	if d := abs(s.X-30) + abs(s.Y-20); d != 2 || s.Habit.SeekFires != 2 || s.Habit.Reflex != ReflexNone || s.Habit.Familiarity > 5 {
		t.Fatalf("seeker at tick 30: %d cells away after %d seek steps, reflex %d, familiarity %d; want 2, 2, none, small",
			d, s.Habit.SeekFires, s.Habit.Reflex, s.Habit.Familiarity)
	}
	// the plain person needs 53 of 64 ticks (82 > 80): tick 52
	ts.until(52, nil)
	if p.X != 30 || p.Y != 40 {
		t.Fatalf("plain person moved before tick 52")
	}
	ts.until(54, nil)
	if d := abs(p.X-30) + abs(p.Y-40); d != 2 {
		t.Fatalf("plain person at tick 54: %d cells away, want 2", d)
	}
	// every turn of the period halves the visit counts
	q := ts.person(t, TemperKeeper, idleGenome, 5, 5)
	q.Habit.Novelty = 0 // stays put
	ts.w.Tick = 64 * 3
	ts.until(64*3+64, nil)
	home := q.Habit.Visits[0]
	ts.until(64*3+65, nil)
	if home != 64 || q.Habit.Visits[0] != 32 {
		t.Fatalf("visits of the home region: %d at the end of a period, %d one tick later; want 64 and 32", home, q.Habit.Visits[0])
	}
	ts.until(64*3+127, nil)
	if q.Habit.Visits[0] != 94 || q.Habit.Familiarity != 100 {
		t.Fatalf("after two periods at home: %d visits, place familiarity %d; want 94 and 100", q.Habit.Visits[0], q.Habit.Familiarity)
	}
	// the seeker went on, a region at a time
	regions := 0
	for _, v := range s.Habit.Visits {
		if v > 0 {
			regions++
		}
	}
	if regions < 4 {
		t.Fatalf("seeker has been in %d regions, want at least 4", regions)
	}
}
