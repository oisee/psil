package sandbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/psilLang/psil/pkg/micro"
)

var idleGenome = []byte{micro.OpHalt}

// placeNPC puts an NPC on an exact cell (the cell must be free).
func placeNPC(t *testing.T, w *World, genome []byte, x, y int) *NPC {
	t.Helper()
	npc := NewNPC(genome)
	npc.X, npc.Y = x, y
	w.Spawn(npc)
	if npc.X != x || npc.Y != y {
		t.Fatalf("NPC landed on (%d,%d), wanted (%d,%d)", npc.X, npc.Y, x, y)
	}
	return npc
}

// emptyWorld is a world with no forges, food or item spawns.
func emptyWorld(size int) *World {
	w := NewWorld(size, testRng())
	for i := range w.Grid {
		w.Grid[i] = MakeTile(TileEmpty)
	}
	w.FoodRate = 0
	w.ItemRate = 0
	return w
}

func chronicleLines(t *testing.T, buf *bytes.Buffer) []map[string]interface{} {
	t.Helper()
	var out []map[string]interface{}
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("bad chronicle line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func hasFact(lines []map[string]interface{}, rel, s, o string) bool {
	for _, m := range lines {
		if m["t"] == "fact" && m["rel"] == rel && m["s"] == s && m["o"] == o {
			return true
		}
	}
	return false
}

func TestPersonNameUnique(t *testing.T) {
	seen := make(map[string]uint16)
	for id := 0; id < 65536; id++ {
		n := PersonName(uint16(id))
		if prev, dup := seen[n]; dup {
			t.Fatalf("name %q for both %d and %d", n, prev, id)
		}
		seen[n] = uint16(id)
		if len(n) < 4 || len(n) > 6 {
			t.Fatalf("name %q for %d has odd length", n, id)
		}
	}
}

func TestPlaceOf(t *testing.T) {
	w := emptyWorld(32)
	cases := []struct {
		x, y int
		want string
	}{{0, 0, "northwest"}, {16, 0, "north"}, {31, 0, "northeast"}, {0, 16, "west"},
		{16, 16, "center"}, {31, 31, "southeast"}, {10, 31, "southwest"}, {11, 31, "south"}}
	for _, c := range cases {
		if got := PlaceName(w.PlaceOf(c.x, c.y)); got != c.want {
			t.Errorf("(%d,%d): got %s want %s", c.x, c.y, got, c.want)
		}
	}
}

func TestMemoryBoundedAndFolds(t *testing.T) {
	var m Memory
	// the same event repeated folds into one entry
	for tick := 10; tick < 15; tick++ {
		m.Remember(Fact{Tick: tick, Kind: FactAttack, Actor: 1, Target: 2})
	}
	if m.N != 1 || m.Facts[0].Count != 5 || m.Facts[0].First != 10 || m.Facts[0].Tick != 14 {
		t.Fatalf("fold: N=%d fact=%+v", m.N, m.Facts[0])
	}
	// fill past capacity with distinct facts
	for i := 0; i < MemorySize+5; i++ {
		m.Remember(Fact{Tick: 100 + i, Kind: FactTheft, Actor: uint16(10 + i), Target: 3, Item: ItemTool})
	}
	if m.N != MemorySize {
		t.Fatalf("N=%d, want %d", m.N, MemorySize)
	}
	if m.Recalls(FactAttack, 1, 2, 12) {
		t.Error("oldest entry (the attack) should have been overwritten")
	}
	if m.Recalls(FactTheft, 10, 3, 100) {
		t.Error("second-oldest theft should have been overwritten")
	}
	last := uint16(10 + MemorySize + 4)
	if !m.Recalls(FactTheft, last, 3, 100+MemorySize+4) {
		t.Error("latest theft not recalled")
	}
	if m.Recalls(FactTheft, last, 3, 5) {
		t.Error("recall must respect the tick span")
	}
	l := m.List()
	for i := 1; i < len(l); i++ {
		if l[i].Tick < l[i-1].Tick {
			t.Fatal("List not sorted by tick")
		}
	}
}

func TestMemorySurvivesBrainReplacement(t *testing.T) {
	w := emptyWorld(16)
	var buf bytes.Buffer
	wt := NewWitness(w, &buf)
	ga := NewGA(rand.New(rand.NewSource(7)))
	ga.OnReplace = wt.Rebrain

	var npcs []*NPC
	for i := 0; i < 8; i++ {
		g := ga.RandomGenome(24)
		npc := placeNPC(t, w, g, i, 0)
		npc.Fitness = 100 * (i + 1)
		npcs = append(npcs, npc)
	}
	wt.census()
	worst := npcs[0]
	id := worst.ID
	oldGenome := append([]byte(nil), worst.Genome...)
	worst.Item = ItemTool
	worst.Mem.Remember(Fact{Tick: 5, Kind: FactTheft, Actor: 3, Target: 4, Item: ItemTool, Place: 2})
	best := npcs[7]
	bestGenome := append([]byte(nil), best.Genome...)

	// crossover of random parents can reproduce nothing useful to compare
	// against, so retry until the worst NPC's genome really differs
	for round := 0; round < 20 && bytes.Equal(worst.Genome, oldGenome); round++ {
		worst.Fitness = 0
		ga.Evolve(w.NPCs)
	}
	if bytes.Equal(worst.Genome, oldGenome) {
		t.Fatal("brain was not replaced")
	}
	if worst.BrainSwaps < 1 {
		t.Fatalf("BrainSwaps=%d, want >=1", worst.BrainSwaps)
	}
	if worst.ID != id || w.NPCByID(id) != worst {
		t.Fatal("person ID changed on brain replacement")
	}
	if worst.Item != ItemNone {
		t.Fatal("test assumption broken: GA should have reset the item")
	}
	if !worst.Mem.Recalls(FactTheft, 3, 4, 5) {
		t.Fatal("memory lost on brain replacement")
	}
	if best.BrainSwaps != 0 || !bytes.Equal(best.Genome, bestGenome) {
		t.Fatal("best NPC should be untouched")
	}
	found := false
	for _, m := range chronicleLines(t, &buf) {
		if m["t"] == "rebrain" && m["name"] == PersonName(id) && m["swaps"] == float64(1) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no rebrain line for %s in chronicle:\n%s", PersonName(id), buf.String())
	}
}

// theftScene: thief next to a victim holding a tool, one bystander in sight,
// one NPC out of sight.
func theftScene(t *testing.T, theft bool) (*Scheduler, *bytes.Buffer, [4]*NPC) {
	w := emptyWorld(32)
	var buf bytes.Buffer
	s := NewScheduler(w, 200, io.Discard)
	s.Theft = theft
	s.Wit = NewWitness(w, &buf)
	s.Wit.Sight = 6
	thief := placeNPC(t, w, ThiefGenome, 10, 10)
	victim := placeNPC(t, w, idleGenome, 11, 10)
	near := placeNPC(t, w, idleGenome, 11, 15) // distance 5 from the victim
	far := placeNPC(t, w, idleGenome, 11, 17)  // distance 7 from the victim
	victim.Item = ItemTool
	grantItemModifier(victim, ItemTool)
	victim.Gold = 7
	return s, &buf, [4]*NPC{thief, victim, near, far}
}

func TestScriptedTheft(t *testing.T) {
	s, buf, n := theftScene(t, true)
	thief, victim, near, far := n[0], n[1], n[2], n[3]
	s.Tick()

	// the thief genome steals once per tick: the tool goes first
	if thief.Item != ItemTool || victim.Item != ItemNone {
		t.Fatalf("item not moved: thief=%d victim=%d", thief.Item, victim.Item)
	}
	if thief.ModSum(ModForage) != 1 || victim.ModSum(ModForage) != 0 {
		t.Errorf("item modifier not moved: thief=%d victim=%d", thief.ModSum(ModForage), victim.ModSum(ModForage))
	}
	if s.TheftCount != 1 || len(s.Wit.Thefts) != 1 {
		t.Fatalf("TheftCount=%d records=%d, want 1 (genome halts after one steal)", s.TheftCount, len(s.Wit.Thefts))
	}
	rec := s.Wit.Thefts[0]
	want := TheftRecord{Case: 1, Tick: 0, Thief: thief.ID, Victim: victim.ID, Item: ItemTool,
		ItemID: "tool_1", X: 11, Y: 10, Place: s.World.PlaceOf(11, 10), Witnesses: []uint16{near.ID}}
	if !reflect.DeepEqual(*rec, want) {
		t.Fatalf("theft record\n got %+v\nwant %+v", *rec, want)
	}

	// memories: thief, victim and the bystander know; the far NPC does not
	for _, p := range []*NPC{thief, victim, near} {
		if !p.Mem.Recalls(FactTheft, thief.ID, victim.ID, 0) {
			t.Errorf("%s does not remember the theft", PersonName(p.ID))
		}
	}
	if far.Mem.N != 0 {
		t.Errorf("far NPC remembers %d facts, want 0", far.Mem.N)
	}
	f := near.Mem.Facts[0]
	if f.Item != ItemTool || f.Place != rec.Place || f.Tick != 0 || f.Count != 1 {
		t.Errorf("bystander fact wrong: %+v", f)
	}

	// chronicle content
	lines := chronicleLines(t, buf)
	var ev map[string]interface{}
	for _, m := range lines {
		if m["t"] == "event" && m["kind"] == "theft" {
			ev = m
		}
	}
	if ev == nil {
		t.Fatalf("no theft event in chronicle:\n%s", buf.String())
	}
	place := PlaceName(rec.Place)
	if ev["actor"] != PersonName(thief.ID) || ev["target"] != PersonName(victim.ID) ||
		ev["item"] != "tool" || ev["item_id"] != "tool_1" || ev["place"] != place ||
		!reflect.DeepEqual(ev["witnesses"], []interface{}{PersonName(near.ID)}) {
		t.Fatalf("theft event wrong: %v", ev)
	}
	if !hasFact(lines, "owns", PersonName(victim.ID), "tool_1") {
		t.Error("missing owns(victim, tool_1)")
	}
	if !hasFact(lines, "lay", "tool_1", place) {
		t.Error("missing lay(tool_1, place)")
	}
	for _, p := range n {
		if !hasFact(lines, "was", PersonName(p.ID), PlaceName(s.World.PlaceOf(p.X, p.Y))) {
			t.Errorf("missing was(%s, ...)", PersonName(p.ID))
		}
	}

	// end of run: has(thief, tool_1) and the thief's memory are exported
	buf.Reset()
	sum := s.Wit.Finish()
	lines = chronicleLines(t, buf)
	if !hasFact(lines, "has", PersonName(thief.ID), "tool_1") {
		t.Errorf("missing has(thief, tool_1) in:\n%s", buf.String())
	}
	if sum.Thefts != 1 || sum.TheftsWitness != 1 || sum.TheftsItem != 1 {
		t.Errorf("summary wrong: %+v", sum)
	}
	mem := 0
	for _, m := range lines {
		if m["t"] == "memory" {
			mem++
			facts := m["facts"].([]interface{})
			wantN := 1
			if m["name"] == PersonName(far.ID) {
				wantN = 0
			}
			if len(facts) != wantN {
				t.Errorf("memory of %v has %d facts, want %d", m["name"], len(facts), wantN)
			}
		}
	}
	if mem != 4 {
		t.Errorf("%d memory lines, want 4", mem)
	}
}

func TestGoldTheftWhenHandsFull(t *testing.T) {
	s, _, n := theftScene(t, true)
	thief, victim := n[0], n[1]
	thief.Item = ItemWeapon // hands full: only gold can be taken
	s.Tick()
	if victim.Item != ItemTool || thief.Item != ItemWeapon {
		t.Fatal("items must not move when the thief's hands are full")
	}
	if victim.Gold != 7-StealGold || thief.Gold != StealGold {
		t.Fatalf("gold: victim=%d thief=%d", victim.Gold, thief.Gold)
	}
	rec := s.Wit.Thefts[0]
	if rec.Item != ItemGold || rec.Gold != StealGold || rec.ItemID != "gold_c1" {
		t.Fatalf("gold theft record wrong: %+v", *rec)
	}
}

func TestTheftNothingToTake(t *testing.T) {
	// nothing to take: no theft, no energy spent (only the 1/tick decay)
	s, _, n := theftScene(t, true)
	n[1].Item, n[1].Gold = ItemNone, 0
	e := n[0].Energy
	s.Tick()
	if s.TheftCount != 0 || n[0].Energy != e-1 {
		t.Errorf("empty victim: thefts=%d energy %d->%d", s.TheftCount, e, n[0].Energy)
	}
}

func TestTheftOffByDefault(t *testing.T) {
	s, buf, n := theftScene(t, false)
	thief, victim := n[0], n[1]
	for i := 0; i < 5; i++ {
		s.Tick()
	}
	if victim.Item != ItemTool || thief.Item != ItemNone || victim.Gold != 7 || s.TheftCount != 0 {
		t.Fatalf("theft happened with Theft=false: thief item=%d victim item=%d gold=%d", thief.Item, victim.Item, victim.Gold)
	}
	if strings.Contains(buf.String(), "theft") {
		t.Fatal("theft in chronicle with Theft=false")
	}
	// action 10 written directly is ignored too
	direct := []byte{0x8A, 0x0C, 0x8C, 0x02, micro.SmallNumOp(10), 0x8C, 0x01, micro.OpHalt}
	thief.Genome = direct
	s.Tick()
	if victim.Item != ItemTool || s.TheftCount != 0 {
		t.Fatal("ActionSteal honoured with Theft=false")
	}
	// ... and works through Ring1 once enabled (the evolvable r1! path)
	s.Theft = true
	s.Tick()
	if victim.Item != ItemNone || thief.Item != ItemTool || s.TheftCount != 1 {
		t.Fatal("ActionSteal via r1! not honoured with Theft=true")
	}
}

// With Theft off, opcode 0x9C must stay the inert 2-byte no-op it was: in
// particular it must not yield (a yield makes the scheduler act mid-genome).
func TestStealOpcodeInertWhenOff(t *testing.T) {
	twoSteps := []byte{
		micro.SmallNumOp(1), 0x8C, 0x00, // move north
		micro.OpActSteal, 0x00,
		micro.SmallNumOp(1), 0x8C, 0x00, // move north
		micro.OpHalt,
	}
	for _, theft := range []bool{false, true} {
		w := emptyWorld(32)
		s := NewScheduler(w, 200, io.Discard)
		s.Theft = theft
		npc := placeNPC(t, w, twoSteps, 10, 10)
		s.Tick()
		want := 9 // no yield: Ring1 is applied once
		if theft {
			want = 8 // act.steal yields: one step before it, one after
		}
		if npc.Y != want {
			t.Errorf("Theft=%v: y=%d, want %d", theft, npc.Y, want)
		}
	}
}

func TestStolenItemIsFollowed(t *testing.T) {
	// thief steals a tool, then trades it to a fence for a weapon
	w := emptyWorld(32)
	var buf bytes.Buffer
	s := NewScheduler(w, 200, io.Discard)
	s.Theft = true
	s.Wit = NewWitness(w, &buf)
	tradeNearest := []byte{micro.OpActTrade, 0x00, micro.OpHalt}
	thief := placeNPC(t, w, ThiefGenome, 10, 10)
	victim := placeNPC(t, w, idleGenome, 11, 10)
	victim.Item = ItemTool
	s.Tick()
	if thief.Item != ItemTool || thief.ItemTag == 0 {
		t.Fatal("setup: theft did not happen")
	}
	w.Remove(victim.ID)
	fence := placeNPC(t, w, tradeNearest, 11, 10)
	fence.Item = ItemWeapon
	thief.Genome = tradeNearest
	s.Tick()
	if fence.Item != ItemTool || thief.Item != ItemWeapon {
		t.Fatalf("setup: trade did not happen (fence=%d thief=%d)", fence.Item, thief.Item)
	}
	s.Wit.Finish()
	lines := chronicleLines(t, &buf)
	got := false
	for _, m := range lines {
		if m["t"] == "fact" && m["rel"] == "got" && m["s"] == PersonName(fence.ID) &&
			m["o"] == PersonName(thief.ID) && m["item"] == "tool_1" && m["via"] == "trade" {
			got = true
		}
	}
	if !got {
		t.Errorf("missing got(fence, thief) for tool_1:\n%s", buf.String())
	}
	if !hasFact(lines, "has", PersonName(fence.ID), "tool_1") {
		t.Error("missing has(fence, tool_1)")
	}
	if hasFact(lines, "has", PersonName(thief.ID), "tool_1") {
		t.Error("thief still reported as holding tool_1")
	}
}

func TestRecallAndSurvivalStats(t *testing.T) {
	s, _, n := theftScene(t, true)
	thief, near := n[0], n[2]
	s.Tick()
	thief.Genome = idleGenome
	for _, p := range n {
		p.Energy = 1 << 20 // nobody starves during the test
	}
	for s.World.Tick < 200 {
		s.Tick()
	}
	r := s.Wit.Recall[0]
	if r.Delay != 200 || r.Due != 0 {
		t.Fatalf("at tick 200 (before its end) nothing is due yet: %+v", r)
	}
	s.Tick() // the tick-200 check runs at the end of tick 200
	r = s.Wit.Recall[0]
	if r.Due != 1 || r.DueWitness != 1 || r.AliveAny != 1 || r.Remembered != 1 {
		t.Fatalf("recall@200 wrong: %+v", r)
	}
	// the only witness dies: at +1000 nobody alive remembers
	near.Health = 0
	for s.World.Tick <= 1000 {
		s.Tick()
	}
	r = s.Wit.Recall[1]
	if r.Due != 1 || r.DueWitness != 1 || r.AliveAny != 0 || r.Remembered != 0 {
		t.Fatalf("recall@1000 wrong: %+v", r)
	}
	sv := s.Wit.Survival(1000)
	if len(sv) != 1 || sv[0].Alive != 4 || sv[0].Survived != 3 || sv[0].SameBrain != 3 {
		t.Fatalf("survival wrong: %+v", sv)
	}
}

// miniSim runs a small evolving world and returns a fingerprint of the final
// state plus the chronicle bytes.
func miniSim(seed int64, theft, witness bool) (string, string) {
	rng := rand.New(rand.NewSource(seed))
	w := NewWorld(24, rng)
	w.FoodRate, w.MaxFood = 1.0, 150
	for i := 0; i < 100; i++ {
		w.SetTile(rng.Intn(24), rng.Intn(24), MakeTile(TileFood))
	}
	ga := NewGA(rng)
	s := NewScheduler(w, 200, io.Discard)
	s.Theft = theft
	var buf bytes.Buffer
	if witness {
		s.Wit = NewWitness(w, &buf)
		ga.OnReplace = s.Wit.Rebrain
	}
	trade := []byte{0x93, 0x06, micro.OpActTrade, 0x00, micro.OpHalt}
	fight := []byte{0x93, 0x06, micro.OpActAttack, 0x00, micro.OpHalt}
	forage := []byte{0x93, 0x05, micro.OpActEat, 0x00, micro.OpHalt}
	for i := 0; i < 30; i++ {
		var g []byte
		switch i % 5 {
		case 3:
			g = forage
		case 0:
			g = ThiefGenome
		case 1:
			g = trade
		case 2:
			g = fight
		default:
			g = ga.RandomGenome(24)
		}
		npc := NewNPC(g)
		npc.X, npc.Y = rng.Intn(24), rng.Intn(24)
		npc.Item = byte(ItemTool + i%3)
		npc.Gold = i
		w.Spawn(npc)
	}
	for tick := 0; tick < 400; tick++ {
		s.Tick()
		if tick > 0 && tick%100 == 0 {
			ga.Evolve(w.NPCs)
		}
	}
	var fp bytes.Buffer
	fmt.Fprintf(&fp, "tick=%d alive=%d trades=%d attacks=%d kills=%d thefts=%d food=%d\n",
		w.Tick, len(w.NPCs), s.TradeCount, s.AttackCount, s.KillCount, s.TheftCount, w.FoodCount())
	for _, npc := range w.NPCs {
		fmt.Fprintf(&fp, "%d %d,%d h=%d e=%d a=%d g=%d i=%d f=%d s=%d %x\n", npc.ID, npc.X, npc.Y,
			npc.Health, npc.Energy, npc.Age, npc.Gold, npc.Item, npc.Fitness, npc.Stress, npc.Genome)
	}
	if witness {
		s.Wit.Finish()
	}
	return fp.String(), buf.String()
}

func TestWitnessIsPassive(t *testing.T) {
	for _, theft := range []bool{false, true} {
		for seed := int64(1); seed <= 3; seed++ {
			plain, _ := miniSim(seed, theft, false)
			watched, chron := miniSim(seed, theft, true)
			if plain != watched {
				t.Fatalf("seed %d theft=%v: attaching a Witness changed the run\n--- plain\n%s--- watched\n%s", seed, theft, plain, watched)
			}
			if !strings.Contains(chron, `"kind":"attack"`) || !strings.Contains(chron, `"t":"rebrain"`) ||
				strings.Count(chron, `"t":"memory"`) < 4 || strings.Count(plain, "\n") < 5 {
				t.Fatalf("seed %d: too few survivors, attacks or brain swaps; the test world proves nothing:\n%s", seed, plain)
			}
		}
	}
}

func TestTheftFlagChangesRunAndChronicleIsReproducible(t *testing.T) {
	for seed := int64(1); seed <= 3; seed++ {
		off, _ := miniSim(seed, false, true)
		on1, c1 := miniSim(seed, true, true)
		on2, c2 := miniSim(seed, true, true)
		if on1 != on2 {
			t.Fatalf("seed %d: two runs with theft differ", seed)
		}
		if c1 != c2 {
			t.Fatalf("seed %d: chronicles of two identical runs differ", seed)
		}
		if !strings.Contains(c1, `"kind":"theft"`) || !strings.Contains(c1, `"kind":"trade"`) {
			t.Fatalf("seed %d: chronicle lacks thefts or trades, so equality proves little", seed)
		}
		if off == on1 {
			t.Fatalf("seed %d: theft on/off gave the same run; the thief genomes did nothing", seed)
		}
		if !strings.Contains(off, " thefts=0 ") {
			t.Fatalf("seed %d: thefts counted with Theft off", seed)
		}
	}
}
