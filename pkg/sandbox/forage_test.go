package sandbox

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"math/rand"
	"reflect"
	"testing"

	"github.com/psilLang/psil/pkg/micro"
)

// A schedule with stay = 1 never changes, with stay = 0 it does; the
// shuffled schedule holds the same blocks in another order; the weights of
// the patches always sum to 1.
func TestYieldSchedule(t *testing.T) {
	fixed := NewYield(4, 3, 0.75, 50, 1, 200, false, 7)
	for b := range fixed.Sched {
		if !reflect.DeepEqual(fixed.Sched[b], fixed.Sched[0]) {
			t.Fatalf("stay=1: block %d differs from block 0", b)
		}
	}
	moving := NewYield(4, 3, 0.75, 50, 0, 200, false, 7)
	changes := 0
	for b := 1; b < len(moving.Sched); b++ {
		if !reflect.DeepEqual(moving.Sched[b], moving.Sched[b-1]) {
			changes++
		}
	}
	if changes < 150 {
		t.Fatalf("stay=0: only %d of 199 blocks changed", changes)
	}

	runs := func(y *Yield) (n int) { // blocks equal to their predecessor
		for b := 1; b < len(y.Sched); b++ {
			if reflect.DeepEqual(y.Sched[b], y.Sched[b-1]) {
				n++
			}
		}
		return
	}
	count := func(y *Yield) map[string]int {
		m := map[string]int{}
		for _, b := range y.Sched {
			m[string(b)]++
		}
		return m
	}
	a, b := NewYield(4, 3, 0.75, 50, 0.9, 400, false, 3), NewYield(4, 3, 0.75, 50, 0.9, 400, true, 3)
	if !reflect.DeepEqual(count(a), count(b)) {
		t.Fatal("the shuffled schedule does not hold the same blocks")
	}
	if ra, rb := runs(a), runs(b); ra < 300 || rb > ra/2 {
		t.Fatalf("persistence: %d of 399 blocks repeat in order, %d shuffled; the shuffle should destroy most of it", ra, rb)
	}
	for _, tick := range []int{0, 49, 50, 12345} {
		sum := 0.0
		for p := 0; p < 16; p++ {
			sum += a.Weight(tick, p)
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Fatalf("weights at tick %d sum to %v", tick, sum)
		}
	}
}

// New food falls where the schedule says, and how much falls does not
// depend on the schedule's share (to within the items that find their cell taken).
func TestYieldPlacesFood(t *testing.T) {
	spawn := func(share float64) (inRich, total int) {
		w := NewWorld(64, rand.New(rand.NewSource(5)))
		w.FoodRate, w.MaxFood = 1, 1<<30
		w.Yield = NewYield(4, 3, share, 50, 1, 10, false, 5)
		rich := map[int]bool{}
		for _, r := range w.Yield.Sched[0] {
			rich[int(r)] = true
		}
		for w.Tick = 0; w.Tick < 150; w.Tick++ {
			w.RespawnFood()
		}
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				if w.TileAt(x, y).Type() == TileFood {
					total++
					if rich[w.PatchOf(x, y)] {
						inRich++
					}
				}
			}
		}
		return
	}
	in75, n75 := spawn(0.75)
	if f := float64(in75) / float64(n75); n75 < 200 || f < 0.68 || f > 0.82 {
		t.Fatalf("share 0.75: %d of %d food items in the rich patches (%.2f)", in75, n75, f)
	}
	in0, n0 := spawn(3.0 / 16) // rich patches no richer than the others
	if f := float64(in0) / float64(n0); f < 0.12 || f > 0.26 {
		t.Fatalf("flat share: %d of %d in the 'rich' patches (%.2f), want about 3/16", in0, n0, f)
	}
	// the same spawn process; only collisions with food already lying there differ
	if d := n75 - n0; d > n0/20 || -d > n0/20 {
		t.Fatalf("the amount of food depends on where it falls: %d vs %d", n75, n0)
	}
}

func TestFoodSightAndTTL(t *testing.T) {
	w := NewWorld(32, rand.New(rand.NewSource(1)))
	w.FoodRate = 0
	w.SetTile(20, 10, MakeTile(TileFood))
	if d := w.NearestFoodDir(10, 10); d != DirEast {
		t.Fatalf("unlimited sight: direction %d, want east", d)
	}
	w.FoodSight = 5
	if d, n := w.NearestFoodDir(10, 10), w.NearestFood(10, 10); d != DirNone || n != maxSearchRadius {
		t.Fatalf("sight 5, food 10 away: direction %d distance %d, want none and %d", d, n, maxSearchRadius)
	}
	if d := w.NearestFoodDir(15, 10); d != DirEast {
		t.Fatalf("sight 5, food 5 away: direction %d, want east", d)
	}

	w.FoodTTL = 3
	for i := 0; i < 3; i++ {
		w.ageFood()
		if w.TileAt(20, 10).Type() != TileFood {
			t.Fatalf("food gone after %d ticks, ttl is 3", i+1)
		}
	}
	w.ageFood()
	if w.TileAt(20, 10).Type() != TileEmpty || w.FoodLost != 1 || w.FoodCount() != 0 {
		t.Fatalf("food not removed after ttl: tile %d lost %d count %d", w.TileAt(20, 10).Type(), w.FoodLost, w.FoodCount())
	}
	w.FoodTTL = 0
	w.SetTile(3, 3, MakeTile(TileFood))
	for i := 0; i < 100; i++ {
		w.ageFood()
	}
	if w.TileAt(3, 3).Type() != TileFood {
		t.Fatal("ttl 0 must keep food for ever")
	}
}

// forageSim: an empty 32x32 world with yield patches and persons whose
// genome does nothing (or yields three times, to check that a forager still
// acts once per tick).
type forageSim struct {
	w *World
	s *Scheduler
}

func newForageSim(kind byte, mut func(*ForageConfig)) *forageSim {
	w := NewWorld(32, rand.New(rand.NewSource(1)))
	for i := range w.Grid { // no forges in the way
		w.Grid[i] = MakeTile(TileEmpty)
	}
	w.FoodRate, w.FoodSight = 0, 5
	w.Yield = NewYield(4, 3, 0.75, 50, 1, 10, false, 1)
	s := NewScheduler(w, 200, io.Discard)
	cfg := DefaultForageConfig()
	cfg.Kind = kind
	if mut != nil {
		mut(&cfg)
	}
	s.Forage = &cfg
	return &forageSim{w, s}
}

func (fs *forageSim) person(x, y int, genome []byte) *NPC {
	p := NewNPC(genome)
	p.X, p.Y = x, y
	fs.w.Spawn(p)
	p.Fg = NewForager(*fs.s.Forage, 16, x, y, int64(p.ID))
	return p
}

var haltGenome = []byte{micro.OpHalt}

func TestForagerValueGoesWhereMemorySays(t *testing.T) {
	// the person stands in patch 0 and remembers patch 15 as rich
	for _, c := range []struct {
		kind byte
		want int // patch it should be heading for; -1: anything but 15
	}{{ForageValue, 15}, {ForageShuffled, -1}} {
		fs := newForageSim(c.kind, nil)
		p := fs.person(2, 2, haltGenome)
		p.Fg.Est[15] = 0.5
		if c.kind == ForageShuffled {
			p.Fg.Perm = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 0} // belief(14) = est[15]
		}
		for i := 0; i < 30; i++ {
			fs.s.Tick()
		}
		switch {
		case c.want >= 0 && p.Fg.Target != c.want:
			t.Fatalf("%s: target %d, want %d", forageNames[c.kind], p.Fg.Target, c.want)
		case c.want < 0 && p.Fg.Target != 14:
			t.Fatalf("shuffled: target %d, want 14 (the patch whose belief reads the rich estimate)", p.Fg.Target)
		}
		for i := 0; i < 60; i++ {
			fs.s.Tick()
		}
		if got := fs.w.PatchOf(p.X, p.Y); got != p.Fg.Target {
			t.Fatalf("%s: after 90 ticks in patch %d, target %d", forageNames[c.kind], got, p.Fg.Target)
		}
		if p.Fg.Switches != 1 {
			t.Fatalf("%s: %d switches, want 1", forageNames[c.kind], p.Fg.Switches)
		}
	}
}

func TestForagerLearnsIntakeAndForgets(t *testing.T) {
	fs := newForageSim(ForageValue, func(c *ForageConfig) { c.Dwell = 1 << 30 }) // never decides: stays in patch 0
	p := fs.person(2, 2, haltGenome)
	p.Fg.Est[9] = 0.5
	for i := 0; i < 600; i++ { // food next to the person every third tick
		if i%3 == 0 {
			for d := 1; d <= 4; d++ {
				if x, y := p.X+dirDelta[d][0], p.Y+dirDelta[d][1]; fs.w.InBounds(x, y) && fs.w.PatchOf(x, y) == 0 && fs.w.OccAt(x, y) == 0 {
					fs.w.SetTile(x, y, MakeTile(TileFood))
					break
				}
			}
		}
		p.Energy = 100
		fs.s.Tick()
	}
	if p.Fg.Ate < 150 {
		t.Fatalf("ate %d of 200 offered", p.Fg.Ate)
	}
	if e := p.Fg.Est[0]; e < 0.2 || e > 0.45 {
		t.Fatalf("estimate of the own patch %.3f, intake is about 1/3", e)
	}
	if e := p.Fg.Est[9]; math.Abs(e-p.Fg.Mean) > 0.05 {
		t.Fatalf("estimate of a patch not visited for 600 ticks is %.3f (was 0.5, own mean %.3f): it should have returned most of the way", e, p.Fg.Mean)
	}
	if fs.w.PatchOf(p.X, p.Y) != 0 {
		t.Fatal("left the patch without a decision")
	}
}

func TestForagerWSLSAndRandom(t *testing.T) {
	// win-stay, lose-shift: no food, so the estimate falls under the mean and it shifts
	fs := newForageSim(ForageWSLS, nil)
	p := fs.person(2, 2, haltGenome)
	for i := 0; i < 60; i++ {
		p.Energy = 100
		fs.s.Tick()
	}
	if p.Fg.Switches == 0 {
		t.Fatal("wsls did not shift from an empty patch")
	}
	// ... and stays while it eats
	fs = newForageSim(ForageWSLS, nil)
	p = fs.person(2, 2, haltGenome)
	for i := 0; i < 200; i++ {
		for d := 1; d <= 4; d++ {
			if x, y := p.X+dirDelta[d][0], p.Y+dirDelta[d][1]; fs.w.InBounds(x, y) && fs.w.PatchOf(x, y) == 0 {
				fs.w.SetTile(x, y, MakeTile(TileFood))
				break
			}
		}
		p.Energy = 100
		fs.s.Tick()
	}
	if p.Fg.Switches != 0 || p.Fg.Decisions == 0 {
		t.Fatalf("wsls: %d switches in %d decisions while eating every tick", p.Fg.Switches, p.Fg.Decisions)
	}

	for _, hop := range []float64{0, 1} {
		fs := newForageSim(ForageRandom, func(c *ForageConfig) { c.Hop = hop })
		p := fs.person(2, 2, haltGenome)
		for i := 0; i < 400; i++ {
			p.Energy = 100
			fs.s.Tick()
		}
		if hop == 0 && (p.Fg.Switches != 0 || p.Fg.Decisions < 10) {
			t.Fatalf("hop 0: %d switches in %d decisions", p.Fg.Switches, p.Fg.Decisions)
		}
		if hop == 1 && (p.Fg.Switches != p.Fg.Decisions || p.Fg.Decisions < 3) {
			t.Fatalf("hop 1: %d switches in %d decisions", p.Fg.Switches, p.Fg.Decisions)
		}
	}
}

// A genome that yields acts several times per tick; a forager moves once.
func TestForagerActsOncePerTick(t *testing.T) {
	yields := []byte{micro.OpYield, micro.OpYield, micro.OpYield, micro.OpHalt}
	fs := newForageSim(ForageValue, nil)
	p := fs.person(2, 2, yields)
	p.Fg.Est[15] = 0.5
	for i := 0; i < 100; i++ {
		fs.s.Tick()
	}
	if p.Fg.Steps > 100 || p.Fg.Ticks != 100 {
		t.Fatalf("%d steps and %d forager ticks in 100 ticks", p.Fg.Steps, p.Fg.Ticks)
	}
	if p.Fg.Steps < 30 {
		t.Fatalf("only %d steps: the forager did not walk to patch 15", p.Fg.Steps)
	}
}

func TestForagerHomeAndJitter(t *testing.T) {
	east := []byte{micro.SmallNumOp(2), micro.OpRing1W, Ring1Move, micro.OpHalt}
	fs := newForageSim(ForageBrain, nil)
	free := fs.person(2, 10, east)
	for i := 0; i < 25; i++ {
		fs.s.Tick()
	}
	if free.X != 27 {
		t.Skipf("the test genome does not walk east (x=%d); opcodes changed?", free.X)
	}
	fs = newForageSim(ForageHome, nil)
	p := fs.person(2, 10, east)
	far := 0
	for i := 0; i < 100; i++ {
		fs.s.Tick()
		if d := abs(p.X-2) + abs(p.Y-10); d > far {
			far = d
		}
	}
	if far > 5 || p.Fg.Overrides == 0 {
		t.Fatalf("home: got %d cells from home with radius 4 (%d overrides)", far, p.Fg.Overrides)
	}
	fs = newForageSim(ForageJitter, func(c *ForageConfig) { c.Jitter = 0.35 })
	p = fs.person(2, 10, east)
	for i := 0; i < 1000; i++ {
		p.Energy = 100
		fs.s.Tick()
	}
	if p.Fg.Overrides < 300 || p.Fg.Overrides > 400 {
		t.Fatalf("jitter 0.35: %d overrides in 1000 ticks", p.Fg.Overrides)
	}
}

// The lap record: sums are those of the persons, prediction is 1 for
// beliefs that know nothing in particular and Share*G*G/Rich when the
// believed-best patches are the rich ones; two runs of one seed agree.
func TestForageLapRecord(t *testing.T) {
	run := func(kind byte, seed int64, know bool) ([]LapRecord, string) {
		rng := rand.New(rand.NewSource(seed))
		w := NewWorld(32, rng)
		w.FoodRate, w.MaxFood, w.FoodSight, w.FoodTTL = 0.5, 96, 5, 30
		w.Yield = NewYield(4, 3, 0.75, 50, 1, 100, false, seed)
		s := NewScheduler(w, 200, io.Discard)
		var buf bytes.Buffer
		s.Wit = NewWitness(w, &buf)
		for i := 0; i < 12; i++ {
			p := NewNPC(haltGenome)
			p.X, p.Y = rng.Intn(32), rng.Intn(32)
			w.Spawn(p)
		}
		cfg := DefaultForageConfig()
		cfg.Kind = kind
		lp := NewLoop(s, NewGA(rng), LoopConfig{L: 100, NoReset: true, Remember: 1, Seed: seed, Forage: &cfg})
		if know {
			for _, p := range lp.People {
				for _, r := range w.Yield.Sched[0] {
					p.Fg.Est[r] = 0.9
				}
				p.Fg.Kind = ForageBrain // they stand still and keep what they were told
			}
		}
		for i := 0; i < 500; i++ {
			s.Tick()
			lp.AfterTick()
		}
		return lp.Records, buf.String()
	}
	recs, chron := run(ForageValue, 3, false)
	if len(recs) != 5 {
		t.Fatalf("%d lap records, want 5", len(recs))
	}
	food, steps := 0, 0
	for _, r := range recs {
		f := r.Forage
		if f == nil || f.Kind != "value" || f.N != 12 || f.Alive > f.N || f.PredN != f.Alive || f.Ticks > 12*100 || f.RichTicks > f.Ticks {
			t.Fatalf("bad forage record: %+v", f)
		}
		food += f.Food
		steps += f.Steps
	}
	if food == 0 || steps == 0 {
		t.Fatalf("nothing happened: food %d steps %d", food, steps)
	}
	var first struct {
		Forage *ForageLap `json:"forage"`
	}
	for _, line := range bytes.Split([]byte(chron), []byte("\n")) {
		if bytes.Contains(line, []byte(`"t":"lap"`)) {
			if err := json.Unmarshal(line, &first); err != nil || first.Forage == nil || *first.Forage != *recs[0].Forage {
				t.Fatalf("the chronicle's first lap line does not carry the record: %v %s", err, line)
			}
			break
		}
	}
	if first.Forage == nil {
		t.Fatal("no lap line in the chronicle")
	}

	again, _ := run(ForageValue, 3, false)
	other, _ := run(ForageValue, 4, false)
	if !reflect.DeepEqual(recs, again) {
		t.Fatal("two runs of seed 3 differ")
	}
	if reflect.DeepEqual(recs, other) {
		t.Fatal("seeds 3 and 4 give the same records: the comparison above shows nothing")
	}

	told, _ := run(ForageValue, 3, true)
	f := told[0].Forage
	if got, want := f.PredTop/float64(f.PredN), 0.75*16/3; math.Abs(got-want) > 1e-9 {
		t.Fatalf("persons that know the rich patches: prediction %.3f, want %.3f", got, want)
	}
	blind, _ := run(ForageBrain, 3, false) // halt genomes: nobody moves, nobody learns where food is
	sum, n := 0.0, 0
	for _, r := range blind {
		sum += r.Forage.PredTop
		n += r.Forage.PredN
	}
	if n == 0 || sum/float64(n) > 2.5 {
		t.Fatalf("persons that never move predict %.2f times chance", sum/float64(n))
	}
}
