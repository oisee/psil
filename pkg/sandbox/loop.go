package sandbox

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"math/rand"
	"sort"

	"github.com/psilLang/psil/pkg/micro"
)

// Time loop.
//
// NewLoop snapshots the world. Every L ticks ("a lap") the world is put back:
// tiles, occupancy, cooldowns, poison, counters, the world clock, the world
// RNG, the VM scratch memory, and every person's body (position, energy,
// health, item, gold, age, private RNG, alive or dead). What is NOT put back
// depends on the person's caste, fixed at the snapshot:
//
//	looper      everything is restored, brain and memory included
//	rememberer  NPC.Mem carries over from lap to lap
//	developer   the genome carries over; at the end of each lap GA.Evolve
//	            runs on the developers alone, with the fitness gained in
//	            that lap, and rewrites the genomes of the worst quarter
//	both        memory and genome carry over (rememberer + developer)
//
// With NoReset the world is never put back (control runs): the same GA call
// is made every L ticks, the dead are given a fresh body at the boundary
// (nobody would be left otherwise), and L only serves the phase arithmetic
// of the detectors.
//
// Time in memories is World.Tick + Witness.Shift, which never runs backwards.

// Castes.
const (
	CasteLooper = iota
	CasteRememberer
	CasteDeveloper
	CasteBoth
	numCastes
)

var casteNames = [numCastes]string{"looper", "rememberer", "developer", "both"}

// CasteName returns the chronicle name of a caste.
func CasteName(c byte) string { return casteNames[c] }

func remembers(c byte) bool { return c == CasteRememberer || c == CasteBoth }
func develops(c byte) bool  { return c == CasteDeveloper || c == CasteBoth }

// LoopConfig configures a time loop.
type LoopConfig struct {
	L        int     // ticks per lap
	Remember float64 // fraction of rememberers
	Develop  float64 // fraction of developers
	Both     float64 // fraction that is rememberer and developer at once
	NoReset  bool    // control: same bookkeeping, the world is never put back
	Window   int     // phase tolerance (ticks) of the detectors
	DejaVu   bool    // fill the Ring0NearTrust sensor from memory (see Witness.DejaVu)
	Seed     int64   // seeds caste assignment and the developers' GA

	Temper *TemperConfig // temperaments for the persons that remember (nil = off, see temper.go)
	// Patch: 0 = food falls anywhere. K > 0: new food falls in one quarter of
	// the map, which changes every K laps. K < 0: in one quarter that stays.
	Patch int

	Forage *ForageConfig // foragers for everybody (nil = off, see forage.go); needs World.Yield
	Threat *ThreatConfig // a recurring event (nil = off, see threat.go); needs Forage
}

// stamp updates the lap stamps of entry e for a new occurrence f.
func (e *Fact) stamp(f Fact, period, window int) {
	if e.Laps == 0 { // remembered before the stamps were switched on
		e.Phase, e.LastLap, e.Laps = f.Phase, f.LastLap, 1
		return
	}
	d := f.Phase - e.Phase
	if d < 0 {
		d = -d
	}
	if period-d < d {
		d = period - d
	}
	if f.LastLap != e.LastLap && d <= window {
		e.Laps++
		e.LastLap = f.LastLap
	}
}

// NoticesPlain is a loop detector that reads only the fields every memory
// has: some fact was seen n >= 3 times and its first and latest occurrence
// are (n-1) periods apart, give or take window ticks. That is what a fact
// that happens exactly once per lap looks like.
func (m *Memory) NoticesPlain(period, window int) bool {
	if m == nil {
		return false
	}
	for i := 0; i < m.N; i++ {
		e := &m.Facts[i]
		if d := e.Tick - e.First - (e.Count-1)*period; e.Count >= 3 && d >= -window && d <= window {
			return true
		}
	}
	return false
}

// NoticesPhase is a loop detector that needs the lap stamps: some fact was
// seen at the same phase of the lap (within Memory.Window) in at least
// minLaps different laps, whatever else happened in between.
func (m *Memory) NoticesPhase(minLaps int) bool {
	return m.MaxLaps() >= minLaps
}

// MaxLaps returns the largest lap stamp in the memory.
func (m *Memory) MaxLaps() int {
	best := 0
	if m == nil {
		return 0
	}
	for i := 0; i < m.N; i++ {
		if m.Facts[i].Laps > best {
			best = m.Facts[i].Laps
		}
	}
	return best
}

// CasteLap is one caste's part of a lap record.
type CasteLap struct {
	N            int     `json:"n"`
	Alive        int     `json:"alive"`                // alive when the lap ended
	SameDay      int     `json:"same_day"`             // action sequence identical to lap 1
	FirstDiff    []int   `json:"first_diff,omitempty"` // tick of the lap at which each other one first differed, sorted
	FitMean      float64 `json:"fit_mean"`             // mean fitness gained in this lap
	FitBest      int     `json:"fit_best"`             // best fitness gained in this lap
	Rewritten    int     `json:"rewritten,omitempty"`  // genomes the GA rewrote at the end of this lap
	Facts        float64 `json:"facts"`                // mean number of facts in memory
	NoMemory     int     `json:"no_memory"`            // persons with an empty memory
	SawEvent     int     `json:"saw_event"`            // persons who remembered at least one event of this lap
	MaxLaps      int     `json:"max_laps"`             // largest lap stamp in any memory
	NoticedPlain int     `json:"noticed_plain"`        // persons whose NoticesPlain has fired, this lap or earlier
	NoticedPhase int     `json:"noticed_phase"`        // same for NoticesPhase(3)
	DejaVu       int     `json:"deja_vu,omitempty"`    // thinks during which the deja vu sensor was non-zero
	Acts         []int   `json:"acts,omitempty"`       // actions taken in this lap, by action code
	Reads17      int     `json:"reads_17"`             // genomes that read sensor 17 (deja vu) somewhere
	genomes      map[string]bool
	Genomes      int `json:"genomes"` // distinct genomes at the end of the lap (before the GA)
}

// LapRecord is the chronicle line written at the end of every lap.
type LapRecord struct {
	T       string                `json:"t"` // "lap"
	Lap     int                   `json:"lap"`
	Time    int                   `json:"time"` // ticks lived so far (never rewinds)
	L       int                   `json:"l"`
	Reset   bool                  `json:"reset"`
	Digest  string                `json:"digest"` // all persons' end states and action sequences
	Castes  map[string]*CasteLap  `json:"castes"`
	Tempers map[string]*TemperLap `json:"tempers,omitempty"` // by temperament (only with LoopConfig.Temper)
	Patch   *int                  `json:"patch,omitempty"`   // quarter the food fell in (only with LoopConfig.Patch)
	Forage  *ForageLap            `json:"forage,omitempty"`  // foragers (only with LoopConfig.Forage)
	Threat  *ThreatLap            `json:"threat,omitempty"`  // the recurring event (only with LoopConfig.Threat)
}

// Loop drives a time loop over a Scheduler. Call AfterTick after every Tick.
type Loop struct {
	Cfg     LoopConfig
	Lap     int // laps completed
	Records []LapRecord
	People  []*NPC // everybody alive at the snapshot, in world order
	Caste   []byte // parallel to People

	s   *Scheduler
	ga  *GA
	rng *rand.Rand
	t0  int

	// snapshot of the world
	grid        []Tile
	occ         []uint16
	cooldowns   []byte
	foodAge     []uint16
	foodLost    int
	poison      map[int]int
	foodCount   int
	itemCount   int
	foodSpawned int
	foodRate    float64
	nextID      uint16
	rngSeed     int64
	vmMem       [512]byte // the VM is shared by all brains and never cleared:
	vmLocals    [16]int16 // what one brain stores, the next can read
	vmStack     []byte
	vmCalls     []int
	saved       []NPC
	savedMem    []Memory
	index       map[uint16]int

	// the lap being lived
	tick      int
	cur       []uint64   // per person: hash of this tick's actions
	seq       []uint64   // per person: hash of the lap's actions so far
	ref       [][]uint64 // per person: lap 1, per tick
	firstDiff []int      // per person: first tick differing from lap 1, -1 = none
	base      []int      // per person: fitness when the lap began
	plain     []bool     // per person: NoticesPlain has fired
	phase     []bool     // per person: NoticesPhase has fired
	acts      [numCastes][]int
	dejaVu    [numCastes]int

	tm *loopTemper // temperaments (nil = off)

	fgBase  []forageBase // foragers' counters when the lap began
	fgWorld forageWorld
}

// NewLoop snapshots the world as it is now and starts lap 1. The scheduler
// must have a Witness (memories are part of the experiment). ga is copied;
// the copy gets its own RNG, which is never rewound.
func NewLoop(s *Scheduler, ga *GA, cfg LoopConfig) *Loop {
	w := s.World
	s.Wit.census()
	n := len(w.NPCs)
	lp := &Loop{
		Cfg: cfg, s: s, t0: w.Tick,
		rng:    rand.New(rand.NewSource(cfg.Seed*7919 + 17)),
		People: append([]*NPC(nil), w.NPCs...),
		Caste:  make([]byte, n),
		index:  make(map[uint16]int, n),
	}
	g := *ga
	g.Rng = lp.rng
	lp.ga = &g

	// castes: a seeded shuffle, then rememberers, developers, both, loopers
	perm := lp.rng.Perm(n)
	nR, nD, nB := int(float64(n)*cfg.Remember), int(float64(n)*cfg.Develop), int(float64(n)*cfg.Both)
	for k, i := range perm {
		switch {
		case k < nR:
			lp.Caste[i] = CasteRememberer
		case k < nR+nD:
			lp.Caste[i] = CasteDeveloper
		case k < nR+nD+nB:
			lp.Caste[i] = CasteBoth
		}
	}

	if cfg.Threat != nil {
		lp.initThreat(*cfg.Threat) // before the snapshot: the nest is part of the world that is restored
	}

	// the world RNG cannot be copied, so it is reseeded here and again at
	// every reset; the seed is drawn from the stream it replaces
	lp.rngSeed = w.Rng.Int63()
	w.Rng.Seed(lp.rngSeed)

	lp.grid = append([]Tile(nil), w.Grid...)
	lp.occ = append([]uint16(nil), w.OccGrid...)
	lp.cooldowns = append([]byte(nil), w.Cooldowns...)
	lp.foodAge, lp.foodLost = append([]uint16(nil), w.foodAge...), w.FoodLost
	lp.poison = make(map[int]int, len(w.PoisonTTL))
	for k, v := range w.PoisonTTL {
		lp.poison[k] = v
	}
	lp.foodCount, lp.itemCount, lp.foodSpawned = w.foodCount, w.itemCount, w.FoodSpawned
	lp.foodRate, lp.nextID = w.FoodRate, w.NextID
	lp.vmMem, lp.vmLocals = s.vm.Memory, s.vm.Locals
	lp.vmStack = append([]byte(nil), s.vm.Stack...)
	lp.vmCalls = append([]int(nil), s.vm.CallStack...)

	lp.saved = make([]NPC, n)
	lp.savedMem = make([]Memory, n)
	lp.cur, lp.seq = make([]uint64, n), make([]uint64, n)
	lp.ref = make([][]uint64, n)
	lp.firstDiff, lp.base = make([]int, n), make([]int, n)
	lp.plain, lp.phase = make([]bool, n), make([]bool, n)
	if cfg.Temper != nil {
		lp.initTemper(*cfg.Temper)
	}
	if cfg.Patch != 0 {
		w.SetFoodPatch(0)
	}
	if cfg.Forage != nil {
		lp.initForage(*cfg.Forage)
	}
	for i, p := range lp.People {
		if p.Mem == nil {
			p.Mem = &Memory{}
		}
		p.Mem.Period, p.Mem.Origin, p.Mem.Window = cfg.L, lp.t0, cfg.Window
		lp.saved[i] = *p
		lp.savedMem[i] = *p.Mem
		lp.index[p.ID] = i
		lp.ref[i] = make([]uint64, 0, cfg.L)
		lp.firstDiff[i] = -1
		lp.base[i] = p.Fitness
	}
	for c := range lp.acts {
		lp.acts[c] = make([]int, ActionSteal+1)
	}
	s.Loop = lp
	s.Wit.DejaVu = cfg.DejaVu
	lp.emit(struct {
		T       string   `json:"t"`
		Tick    int      `json:"tick"`
		L       int      `json:"l"`
		Reset   bool     `json:"reset"`
		Window  int      `json:"window"`
		Castes  []string `json:"castes"` // per person, in order of the person lines
		IDs     []uint16 `json:"ids"`
		Tempers []string `json:"tempers,omitempty"` // per person (only with temperaments)
	}{"loop", lp.t0, cfg.L, !cfg.NoReset, cfg.Window, lp.casteList(), lp.idList(), lp.temperList()})
	return lp
}

func (lp *Loop) casteList() []string {
	out := make([]string, len(lp.Caste))
	for i, c := range lp.Caste {
		out[i] = casteNames[c]
	}
	return out
}

func (lp *Loop) idList() []uint16 {
	out := make([]uint16, len(lp.People))
	for i, p := range lp.People {
		out[i] = p.ID
	}
	return out
}

// emit writes a chronicle line even though the witness is quiet.
func (lp *Loop) emit(v interface{}) {
	wt := lp.s.Wit
	wt.Quiet = false
	wt.emit(v)
	wt.Quiet = true
}

func mix(h, v uint64) uint64 { return (h ^ v) * 1099511628211 }

// acted is called by Scheduler.act with the action a brain just chose
// (after the stress override, before it is applied).
func (lp *Loop) acted(npc *NPC, move, action int, target int16) {
	if lp == nil {
		return
	}
	i, ok := lp.index[npc.ID]
	if !ok {
		return
	}
	lp.cur[i] = mix(lp.cur[i], 1<<48|uint64(uint16(target))<<32|uint64(uint16(action))<<16|uint64(uint16(move)))
	if action > 0 && action <= ActionSteal {
		lp.acts[lp.Caste[i]][action]++
	}
}

// sawDejaVu counts a think during which the deja vu sensor was non-zero.
func (lp *Loop) sawDejaVu(npc *NPC) {
	if lp == nil {
		return
	}
	if i, ok := lp.index[npc.ID]; ok {
		lp.dejaVu[lp.Caste[i]]++
	}
}

// AfterTick must be called after every Scheduler.Tick. At the end of a lap
// it runs the developers' GA, puts the world back and returns the lap record.
func (lp *Loop) AfterTick() *LapRecord {
	for i := range lp.People {
		h := lp.cur[i]
		lp.cur[i] = 0
		if lp.tm != nil {
			lp.tm.afterTick(lp, i, h)
		}
		if lp.Lap == 0 {
			lp.ref[i] = append(lp.ref[i], h)
		} else if lp.firstDiff[i] < 0 && h != lp.ref[i][lp.tick] {
			lp.firstDiff[i] = lp.tick
		}
		lp.seq[i] = mix(lp.seq[i], h)
	}
	if t := lp.s.Threat; t != nil && lp.tick == t.Cfg.Phase {
		lp.strike()
	}
	lp.tick++
	if lp.tick < lp.Cfg.L {
		return nil
	}
	return lp.endLap()
}

func (lp *Loop) endLap() *LapRecord {
	w := lp.s.World
	rec := LapRecord{T: "lap", Lap: lp.Lap + 1, Time: w.Tick + lp.s.Wit.Shift, L: lp.Cfg.L,
		Reset: !lp.Cfg.NoReset, Castes: map[string]*CasteLap{}}
	digest := fnv.New64a()
	gain := make([]int, len(lp.People))
	for i, p := range lp.People {
		c := lp.Caste[i]
		cl := rec.Castes[casteNames[c]]
		if cl == nil {
			cl = &CasteLap{FitBest: -1 << 31, genomes: map[string]bool{}, Acts: lp.acts[c], DejaVu: lp.dejaVu[c]}
			rec.Castes[casteNames[c]] = cl
		}
		gain[i] = p.Fitness - lp.base[i]
		cl.N++
		if p.Alive() {
			cl.Alive++
		}
		if lp.firstDiff[i] < 0 {
			cl.SameDay++
		} else {
			cl.FirstDiff = append(cl.FirstDiff, lp.firstDiff[i])
		}
		cl.FitMean += float64(gain[i])
		if gain[i] > cl.FitBest {
			cl.FitBest = gain[i]
		}
		cl.genomes[string(p.Genome)] = true
		if bytes.Contains(p.Genome, []byte{micro.OpRing0R, Ring0NearTrust}) {
			cl.Reads17++
		}
		cl.Facts += float64(p.Mem.N)
		if p.Mem.N == 0 {
			cl.NoMemory++
		}
		for k := 0; k < p.Mem.N; k++ {
			if p.Mem.Facts[k].Tick >= rec.Time-lp.Cfg.L {
				cl.SawEvent++
				break
			}
		}
		if ml := p.Mem.MaxLaps(); ml > cl.MaxLaps {
			cl.MaxLaps = ml
		}
		if p.Mem.NoticesPlain(lp.Cfg.L, lp.Cfg.Window) {
			lp.plain[i] = true
		}
		if p.Mem.NoticesPhase(3) {
			lp.phase[i] = true
		}
		if lp.plain[i] {
			cl.NoticedPlain++
		}
		if lp.phase[i] {
			cl.NoticedPhase++
		}
		fmt.Fprintf(digest, "%d %d,%d h%d e%d a%d g%d i%d f%d s%d %x %x\n", p.ID, p.X, p.Y,
			p.Health, p.Energy, p.Age, p.Gold, p.Item, p.Fitness, p.Stress, p.Genome, lp.seq[i])
	}
	for _, cl := range rec.Castes {
		cl.FitMean /= float64(cl.N)
		cl.Facts /= float64(cl.N)
		cl.Genomes = len(cl.genomes)
		sort.Ints(cl.FirstDiff)
	}
	digest.Write([]byte(fmt.Sprint(w.Grid)))
	rec.Digest = fmt.Sprintf("%016x", digest.Sum64())
	if lp.tm != nil {
		lp.tm.record(lp, &rec, gain)
	}
	if lp.s.Forage != nil {
		lp.recordForage(&rec)
	}
	if lp.s.Threat != nil {
		lp.recordThreat(&rec)
	}
	if lp.Cfg.Patch != 0 {
		q := 0
		if lp.Cfg.Patch > 0 {
			q = lp.Lap / lp.Cfg.Patch % 4
			w.SetFoodPatch((lp.Lap + 1) / lp.Cfg.Patch % 4) // for the next lap
		}
		rec.Patch = &q
	}

	lp.develop(gain, rec.Castes)
	if lp.Cfg.NoReset {
		lp.revive()
	} else {
		lp.restore()
	}

	lp.Lap++
	lp.tick = 0
	for i, p := range lp.People {
		lp.seq[i] = 0
		lp.firstDiff[i] = -1
		lp.base[i] = p.Fitness
	}
	for c := range lp.acts {
		lp.acts[c] = make([]int, ActionSteal+1)
		lp.dejaVu[c] = 0
	}
	if lp.tm != nil {
		lp.tm.newLap(lp)
	}
	lp.Records = append(lp.Records, rec)
	lp.emit(rec)
	return &lp.Records[len(lp.Records)-1]
}

// develop runs the GA on the developers (the dead included), ranked by the
// fitness they gained in this lap.
func (lp *Loop) develop(gain []int, castes map[string]*CasteLap) {
	var devs []*NPC
	fitness := map[*NPC]int{}
	swaps := map[*NPC]int{}
	for i, p := range lp.People {
		if develops(lp.Caste[i]) {
			devs = append(devs, p)
			fitness[p], swaps[p] = p.Fitness, p.BrainSwaps
			p.Fitness = gain[i]
			if lp.tm != nil {
				p.Fitness += lp.tm.drive(p, lp.tm.base[i])
			}
		}
	}
	lp.ga.Evolve(devs)
	for i, p := range lp.People {
		if !develops(lp.Caste[i]) {
			continue
		}
		if p.BrainSwaps != swaps[p] {
			castes[casteNames[lp.Caste[i]]].Rewritten++
		} else {
			p.Fitness = fitness[p]
		}
	}
}

// restore puts the world and the persons back to the snapshot.
func (lp *Loop) restore() {
	w, wt := lp.s.World, lp.s.Wit
	copy(w.Grid, lp.grid)
	copy(w.OccGrid, lp.occ)
	copy(w.Cooldowns, lp.cooldowns)
	copy(w.foodAge, lp.foodAge)
	if lp.foodAge == nil {
		w.foodAge = nil
	}
	w.FoodLost = lp.foodLost
	w.PoisonTTL = make(map[int]int, len(lp.poison))
	for k, v := range lp.poison {
		w.PoisonTTL[k] = v
	}
	w.foodCount, w.itemCount, w.FoodSpawned = lp.foodCount, lp.itemCount, lp.foodSpawned
	w.FoodRate, w.NextID = lp.foodRate, lp.nextID
	w.Tick = lp.t0
	w.Rng.Seed(lp.rngSeed)
	if t := lp.s.Threat; t != nil {
		t.HP = t.hp0
	}
	lp.s.vm.Memory, lp.s.vm.Locals = lp.vmMem, lp.vmLocals
	copy(lp.s.vm.Stack, lp.vmStack)
	copy(lp.s.vm.CallStack, lp.vmCalls)

	w.NPCs = w.NPCs[:0]
	for k := range w.npcByID {
		delete(w.npcByID, k)
	}
	for i, p := range lp.People {
		c := lp.Caste[i]
		genome, mem, brainSwaps := p.Genome, p.Mem, p.BrainSwaps
		*p = lp.saved[i]
		p.Mem = mem
		if !remembers(c) {
			*mem = lp.savedMem[i]
		}
		if develops(c) {
			p.Genome, p.BrainSwaps = genome, brainSwaps
		}
		w.NPCs = append(w.NPCs, p)
		w.npcByID[p.ID] = p
	}
	wt.Shift += lp.Cfg.L
}

// revive gives the dead a fresh body (control runs only).
func (lp *Loop) revive() {
	w := lp.s.World
	for _, p := range lp.People {
		if w.npcByID[p.ID] == p {
			continue
		}
		p.Health, p.Energy, p.Age, p.Fitness, p.Hunger, p.FoodEaten = 100, 100, 0, 0, 0, 0
		p.Item, p.ItemTag, p.Mods, p.Stress = ItemNone, 0, [4]Modifier{}, 0
		p.CraftCount, p.Taught, p.TeachCount = 0, 0, 0
		w.Spawn(p)
	}
}
