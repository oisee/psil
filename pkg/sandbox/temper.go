package sandbox

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
)

// Temperament: memory that acts.
//
// A person with a Habit keeps, from its own experience only, a trace of its
// period (tick mod L, in at most HabitBins bins): the cell it was in when the
// bin began, the actions it took during the bin and the kinds of facts it
// witnessed during the bin, each with small counts over periods. From the
// trace two signals are derived every time the person enters a bin:
//
//	surprise     0..100  how far the present departs from the trace:
//	                     10 per cell of distance from the habitual cell
//	                     (at most 80), 20 per fact kind that was expected in
//	                     the bin just ended and did not occur, or occurred
//	                     unexpected
//	familiarity  0..100  habituation: +1 for every bin that began in the
//	                     habitual cell after a bin with the usual actions and
//	                     the expected facts, -2 for every other bin, scaled
//	                     so that three fully matching periods give 100
//
// Two drives turn the signals into pressure (drive% * signal / 100):
// sameness * surprise and novelty * familiarity. With Reflex on, a pressure
// above Threshold overrides the move the brain chose, bin after bin, until
// the pressure has fallen to Release: "keep" steps toward the cell the
// person habitually occupies at the start of the next bin, "seek" steps
// toward the least-visited of the four neighbouring regions of a coarse 8x8
// visit map. If both qualify the larger pressure wins; a tie goes to keep.
//
// The four temperaments are the 2x2 of the drives (Low or High each). They
// are caricatures of two traits for an artificial-life experiment.
//
// Nothing here draws from an RNG. Without Reflex and Reward the bookkeeping
// is passive: it changes no run.

// Temperaments.
const (
	TemperNone   = iota // no habit trace (persons that do not remember)
	TemperPlain         // sameness low, novelty low
	TemperKeeper        // sameness high, novelty low
	TemperSeeker        // sameness low, novelty high
	TemperBoth          // sameness high, novelty high
	numTempers
)

var temperNames = [numTempers]string{"none", "plain", "keeper", "seeker", "both"}

// TemperName returns the chronicle name of a temperament.
func TemperName(t byte) string { return temperNames[t] }

// Reflex kinds.
const (
	ReflexNone = 0
	ReflexKeep = 1 // restore the order: go where I usually am
	ReflexSeek = 2 // leave the familiar: go where I have been least
)

// Extra sensors, written only with TemperConfig.Reward.
const (
	Ring0Surprise = 31 // Habit.Surprise, 0..100
	Ring0Familiar = 32 // Habit.Familiarity, 0..100
)

const (
	HabitBins    = 32 // bins per period (fewer if the period is shorter)
	habitVotes   = 3  // cap of the votes for a habitual cell or action set
	habitPeriods = 8  // fact counts are halved when a bin has been lived this often
	visitSide    = 8  // the visit map is visitSide x visitSide regions

	surprisePerCell = 10
	surpriseMaxDist = 8
	surprisePerFact = 20
	famGain         = 1
	famLoss         = 2
	famPeriods      = 3 // fully matching periods that saturate familiarity
)

// TemperConfig configures temperaments.
type TemperConfig struct {
	Mix       [numTempers]float64 // shares among the persons that remember (TemperNone unused)
	Reflex    bool                // mechanism (a): the drives override the chosen move
	Reward    bool                // mechanism (b): sensors 31/32 and a drive term in the developers' fitness
	Low, High int                 // drive strength in percent
	Threshold int                 // a reflex starts when drive% * signal / 100 exceeds this
	Release   int                 // ... and, once started, lasts while it exceeds this
	Weight    int                 // Reward: fitness lost per lap at full drive and full signal
	Near      int                 // a bin that begins within this many cells of the habitual cell still counts as familiar (0 = that very cell)
	// Place replaces the familiarity signal by familiarity of place: the
	// ticks recently spent in the region the person is in (of the 8x8 visit
	// map, halved at every turn of the period), 100 = a whole period's worth.
	Place bool
}

// DefaultTemperConfig returns the settings the report was measured with:
// an equal mix, low drive 50%, high drive 100%, threshold 40, release 20.
// So a high drive starts a reflex when its signal passes 40 and holds it
// down to 20; a low drive starts at 80 and holds down to 40.
func DefaultTemperConfig() TemperConfig {
	return TemperConfig{Mix: [numTempers]float64{0, 0.25, 0.25, 0.25, 0.25}, Low: 50, High: 100, Threshold: 40, Release: 20, Weight: 300}
}

// ParseTemperMix parses "plain:0.25,keeper:0.25,seeker:0.25,both:0.25".
func ParseTemperMix(s string) ([numTempers]float64, error) {
	var mix [numTempers]float64
	for _, part := range strings.Split(s, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), ":", 2)
		if len(kv) != 2 {
			return mix, fmt.Errorf("temper mix: %q is not name:share", part)
		}
		v, err := strconv.ParseFloat(kv[1], 64)
		if err != nil || v < 0 {
			return mix, fmt.Errorf("temper mix: bad share in %q", part)
		}
		found := false
		for t := TemperPlain; t < numTempers; t++ {
			if temperNames[t] == kv[0] {
				mix[t] += v
				found = true
			}
		}
		if !found {
			return mix, fmt.Errorf("temper mix: unknown temperament %q", kv[0])
		}
	}
	return mix, nil
}

// habitBin is what a person expects of one bin of its period.
type habitBin struct {
	X, Y  int16    // habitual cell at the start of the bin
	CellN uint8    // votes for it (0 = no expectation)
	Acts  uint16   // habitual set of actions in the bin (bit per action code)
	ActsN uint8    // votes for it
	Seen  uint8    // periods in which the bin was lived to its end
	Fact  [5]uint8 // per fact kind: in how many of those it was witnessed
}

// Habit is a person's habit trace, its two signals and its drives.
type Habit struct {
	Temper            byte
	Sameness, Novelty int // drive strength in percent

	Bins   [HabitBins]habitBin
	Visits [visitSide * visitSide]uint16 // ticks spent per region

	Surprise    int // 0..100, of the bin being lived
	Familiarity int // 0..100
	fam         int // 0..famPeriods*bins

	// the bin being lived
	bin     int // -1 = none yet
	binT    int // time it was entered
	acts    uint16
	facts   uint8
	Reflex  byte // reflex in force during this bin
	seekDir int
	stepped bool // the reflex already moved the person this tick
	fired   bool // the reflex overrode a move this tick
	last    byte // previous reflex kind that fired in any bin

	// running totals (the loop reads differences per lap)
	Thinks, SumSurprise, SumFamiliar int
	KeepFires, SeekFires             int // ticks on which each reflex overrode the move
	KeepBins, SeekBins               int // bins in which each reflex was in force
	Switches                         int // times the reflex in force changed kind
}

// NewHabit returns an empty habit with the drives of the temperament.
func NewHabit(temper byte, cfg TemperConfig) *Habit {
	h := &Habit{Temper: temper, Sameness: cfg.Low, Novelty: cfg.Low, bin: -1}
	if temper == TemperKeeper || temper == TemperBoth {
		h.Sameness = cfg.High
	}
	if temper == TemperSeeker || temper == TemperBoth {
		h.Novelty = cfg.High
	}
	return h
}

// Temper is the scheduler's side of the temperaments: the period the habit
// traces are folded on. It works with or without a time loop.
type Temper struct {
	Cfg    TemperConfig
	Period int // ticks per period
	Origin int // time of phase 0
}

func (t *Temper) bins() int {
	if t.Period < HabitBins {
		return t.Period
	}
	return HabitBins
}

// decide returns the reflex for the bin that begins. A reflex starts when
// its pressure exceeds Threshold and, once in force (h.Reflex is still the
// previous bin's), lasts while its pressure exceeds Release. If both
// qualify the larger pressure wins, keep on a tie.
func (t *Temper) decide(h *Habit) byte {
	if !t.Cfg.Reflex {
		return ReflexNone
	}
	keep := h.Sameness * h.Surprise / 100
	seek := h.Novelty * h.Familiarity / 100
	keepOn := keep > t.Cfg.Threshold || (h.Reflex == ReflexKeep && keep > t.Cfg.Release)
	seekOn := seek > t.Cfg.Threshold || (h.Reflex == ReflexSeek && seek > t.Cfg.Release)
	switch {
	case keepOn && (!seekOn || keep >= seek):
		return ReflexKeep
	case seekOn:
		return ReflexSeek
	}
	return ReflexNone
}

// observe runs once per tick for a living person, before it senses.
func (t *Temper) observe(s *Scheduler, npc *NPC) {
	h := npc.Habit
	w := s.World
	now := w.Tick
	if s.Wit != nil {
		now += s.Wit.Shift
	}
	if now < t.Origin {
		return
	}
	nb := t.bins()
	b := (now - t.Origin) % t.Period * nb / t.Period

	r := npc.Y*visitSide/w.Size*visitSide + npc.X*visitSide/w.Size
	if h.Visits[r]++; h.Visits[r] >= 60000 {
		for i := range h.Visits {
			h.Visits[i] /= 2
		}
	}

	if b != h.bin || now-h.binT >= t.Period/2 {
		h.enter(t, npc, b, nb, now)
		if t.Cfg.Place {
			h.Familiarity = int(h.Visits[r]) * 100 / t.Period
			if h.Familiarity > 100 {
				h.Familiarity = 100
			}
			h.decide(t)
		}
	}
	h.Thinks++
	h.SumSurprise += h.Surprise
	h.SumFamiliar += h.Familiarity
	h.stepped, h.fired = false, false
}

// enter closes the bin that was being lived and opens bin b.
func (h *Habit) enter(t *Temper, npc *NPC, b, nb, now int) {
	surprise, match := 0, true

	// the bin that just ended: facts and actions against the trace, then fold
	if h.bin >= 0 {
		pb := &h.Bins[h.bin]
		for k := 1; k < len(pb.Fact); k++ {
			happened := h.facts&(1<<k) != 0
			if pb.Seen > 0 && (2*int(pb.Fact[k]) > int(pb.Seen)) != happened {
				surprise += surprisePerFact
				match = false
			}
			if happened {
				pb.Fact[k]++
			}
		}
		if pb.Seen++; pb.Seen >= habitPeriods {
			pb.Seen /= 2
			for k := range pb.Fact {
				pb.Fact[k] /= 2
			}
		}
		switch {
		case pb.ActsN == 0:
			pb.Acts, pb.ActsN = h.acts, 1
		case pb.Acts == h.acts:
			if pb.ActsN < habitVotes {
				pb.ActsN++
			}
		default:
			match = false
			if pb.ActsN--; pb.ActsN == 0 {
				pb.Acts, pb.ActsN = h.acts, 1
			}
		}
	}

	// the bin that begins: where I am against where I usually am, then fold
	if t.Cfg.Place && b < h.bin { // the period turned
		for i := range h.Visits {
			h.Visits[i] /= 2
		}
	}
	c := &h.Bins[b]
	x, y := int16(npc.X), int16(npc.Y)
	switch {
	case c.CellN == 0:
		match = false
		c.X, c.Y, c.CellN = x, y, 1
	case c.X == x && c.Y == y:
		if c.CellN < habitVotes {
			c.CellN++
		}
	default:
		d := abs(int(c.X-x)) + abs(int(c.Y-y))
		if d > t.Cfg.Near {
			match = false
		}
		if d > surpriseMaxDist {
			d = surpriseMaxDist
		}
		surprise += surprisePerCell * d
		if c.CellN--; c.CellN == 0 {
			c.X, c.Y, c.CellN = x, y, 1
		}
	}

	if surprise > 100 {
		surprise = 100
	}
	h.Surprise = surprise
	if match {
		if h.fam += famGain; h.fam > famPeriods*nb {
			h.fam = famPeriods * nb
		}
	} else if h.fam -= famLoss; h.fam < 0 {
		h.fam = 0
	}
	h.Familiarity = h.fam * 100 / (famPeriods * nb)

	h.bin, h.binT, h.acts, h.facts = b, now, 0, 0
	if !t.Cfg.Place {
		h.decide(t)
	}
}

// decide sets the reflex for the bin that begins and counts it.
func (h *Habit) decide(t *Temper) {
	h.Reflex, h.seekDir = t.decide(h), DirNone
	switch h.Reflex {
	case ReflexKeep:
		h.KeepBins++
	case ReflexSeek:
		h.SeekBins++
	}
	if h.Reflex != ReflexNone {
		if h.last != ReflexNone && h.last != h.Reflex {
			h.Switches++
		}
		h.last = h.Reflex
	}
}

// did notes an action the person took (called from Scheduler.act).
func (h *Habit) did(action int) {
	if action > 0 && action <= ActionSteal {
		h.acts |= 1 << uint(action)
	}
}

// saw notes a fact the person witnessed or took part in.
func (h *Habit) saw(kind byte) {
	if kind < 5 {
		h.facts |= 1 << kind
	}
}

// reflex returns the move the person makes: the brain's, or the reflex's
// when one is in force. The reflex moves once per tick; further moves the
// brain asks for in the same tick are dropped.
func (t *Temper) reflex(w *World, npc *NPC, move int) int {
	h := npc.Habit
	if h.Reflex == ReflexNone {
		return move
	}
	if h.stepped {
		return DirNone
	}
	h.stepped, h.fired = true, true
	if h.Reflex == ReflexKeep {
		h.KeepFires++
		c := &h.Bins[(h.bin+1)%t.bins()]
		if c.CellN == 0 {
			c = &h.Bins[h.bin]
		}
		return w.stepToward(npc.X, npc.Y, int(c.X), int(c.Y))
	}
	h.SeekFires++
	if h.seekDir == DirNone || !w.canStep(npc.X, npc.Y, h.seekDir) {
		h.seekDir = h.leastVisited(w, npc)
	}
	return h.seekDir
}

var dirDelta = [5][2]int{{0, 0}, {0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// canStep reports whether a step from (x,y) in direction dir would succeed.
func (w *World) canStep(x, y, dir int) bool {
	nx, ny := x+dirDelta[dir][0], y+dirDelta[dir][1]
	if !w.InBounds(nx, ny) || w.TileAt(nx, ny).Type() == TileWall || w.OccAt(nx, ny) != 0 {
		return false
	}
	if w.Biomes && w.BiomeGrid != nil && !BiomeTable[w.BiomeGrid[w.idx(nx, ny)]].Passable {
		return false
	}
	return true
}

// stepToward is directionToward that takes the other axis when the first
// choice is blocked.
func (w *World) stepToward(x, y, tx, ty int) int {
	dir := directionToward(x, y, tx, ty)
	if dir == DirNone || w.canStep(x, y, dir) {
		return dir
	}
	other := DirNone
	if dir == DirNorth || dir == DirSouth {
		if tx > x {
			other = DirEast
		} else if tx < x {
			other = DirWest
		}
	} else if ty > y {
		other = DirSouth
	} else if ty < y {
		other = DirNorth
	}
	if other != DirNone && w.canStep(x, y, other) {
		return other
	}
	return dir
}

// leastVisited returns the open direction whose region, one region width
// away, the person has spent the least time in. Ties go to the direction it
// last moved in, then to the first in an order that depends on the person,
// not on chance.
func (h *Habit) leastVisited(w *World, npc *NPC) int {
	step := (w.Size + visitSide - 1) / visitSide
	best, bestN := DirNone, 0
	for k := -1; k < 4; k++ {
		dir := (int(npc.ID)+k)%4 + 1
		if k < 0 {
			if dir = int(npc.LastDir); dir == DirNone {
				continue
			}
		}
		tx, ty := npc.X+dirDelta[dir][0]*step, npc.Y+dirDelta[dir][1]*step
		if !w.InBounds(tx, ty) || !w.canStep(npc.X, npc.Y, dir) {
			continue
		}
		n := int(h.Visits[ty*visitSide/w.Size*visitSide+tx*visitSide/w.Size])
		if best == DirNone || n < bestN {
			best, bestN = dir, n
		}
	}
	return best
}

// ---- the loop's side: who has which temperament, and the lap record ----

// TemperLap is one temperament's part of a lap record. Sums are over the
// persons of the temperament; "lap 1" is the first lap or period.
type TemperLap struct {
	N         int     `json:"n"`
	Alive     int     `json:"alive"`                // alive when the lap ended
	SameDay   int     `json:"same_day"`             // action sequence identical to lap 1
	EverDiff  int     `json:"ever_diff"`            // persons whose actions differed from lap 1 in this lap or an earlier one
	FirstDiff []int   `json:"first_diff,omitempty"` // tick at which each one who differed first did, sorted
	Fired     int     `json:"fired"`                // persons whose move a reflex overrode in this lap
	EverFired int     `json:"ever_fired"`           // ... in this lap or an earlier one
	FirstFire int     `json:"first_fire"`           // earliest tick of the lap with an override (-1 = none)
	KeepFires int     `json:"keep_fires"`           // ticks on which the keep reflex overrode a move
	SeekFires int     `json:"seek_fires"`           // same for seek
	KeepBins  int     `json:"keep_bins"`            // bins in which keep was in force
	SeekBins  int     `json:"seek_bins"`            // same for seek
	Switches  int     `json:"switches"`             // changes of kind between one reflex and the next
	Switchers int     `json:"switchers"`            // persons with at least one such change in this lap
	Thinks    int     `json:"thinks"`               // ticks lived
	Surprise  float64 `json:"surprise"`             // mean surprise per tick lived
	Familiar  float64 `json:"familiar"`             // mean familiarity per tick lived
	FitMean   float64 `json:"fit_mean"`             // mean fitness gained in this lap
	Drive     float64 `json:"drive"`                // mean drive term (0 unless Reward)
	Food      int     `json:"food"`                 // food eaten in this lap
	Cells     int     `json:"cells"`                // distinct cells stood on in this lap, summed over persons
	Ticks     int     `json:"ticks"`                // person-ticks alive in this lap or in lap 1
	SameAct   int     `json:"same_act"`             // of those, with the same actions as in lap 1
	BothAlive int     `json:"both_alive"`           // person-ticks alive in this lap and in lap 1
	SameCell  int     `json:"same_cell"`            // of those, in the same cell as in lap 1
	Dist      int     `json:"dist"`                 // of those, summed Manhattan distance to the lap-1 cell
	Facts     float64 `json:"facts"`                // mean number of facts in memory
	SawEvent  int     `json:"saw_event"`            // persons who remembered an event of this lap
	Plain     int     `json:"noticed_plain"`        // persons whose NoticesPlain has fired
	Phase     int     `json:"noticed_phase"`        // same for NoticesPhase(3)
	Reads     int     `json:"reads_31_32"`          // genomes that read sensor 31 or 32
}

type habitTotals struct{ thinks, surprise, familiar, keep, seek, keepBins, seekBins, switches, food int }

func totalsOf(p *NPC) habitTotals {
	h := p.Habit
	return habitTotals{h.Thinks, h.SumSurprise, h.SumFamiliar, h.KeepFires, h.SeekFires, h.KeepBins, h.SeekBins, h.Switches, p.FoodEaten}
}

// loopTemper is the loop's per-person bookkeeping for temperaments.
type loopTemper struct {
	cfg       TemperConfig
	refCell   [][]int32 // per person, per tick of lap 1: cell, -1 = dead
	cells     []map[int32]bool
	ticks     []int
	sameAct   []int
	bothAlive []int
	sameCell  []int
	dist      []int
	firstFire []int
	everDiff  []bool
	everFired []bool
	base      []habitTotals
}

// initTemper gives the persons that remember a temperament (a seeded
// shuffle of its own, so castes and the GA stream are what they are without
// temperaments) and attaches the Temper to the scheduler.
func (lp *Loop) initTemper(cfg TemperConfig) {
	n := len(lp.People)
	var who []int
	for i := range lp.People {
		if remembers(lp.Caste[i]) {
			who = append(who, i)
		}
	}
	rng := rand.New(rand.NewSource(lp.Cfg.Seed*104729 + 71))
	rng.Shuffle(len(who), func(a, b int) { who[a], who[b] = who[b], who[a] })
	total := 0.0
	for _, v := range cfg.Mix {
		total += v
	}
	k, acc := 0, 0.0
	for t := TemperPlain; t < numTempers && total > 0; t++ {
		acc += cfg.Mix[t]
		end := int(acc/total*float64(len(who)) + 0.5)
		for ; k < end && k < len(who); k++ {
			lp.People[who[k]].Habit = NewHabit(byte(t), cfg)
		}
	}
	lp.s.Temper = &Temper{Cfg: cfg, Period: lp.Cfg.L, Origin: lp.t0}
	lp.tm = &loopTemper{
		cfg: cfg, refCell: make([][]int32, n), cells: make([]map[int32]bool, n),
		ticks: make([]int, n), sameAct: make([]int, n), bothAlive: make([]int, n), sameCell: make([]int, n),
		dist: make([]int, n), firstFire: make([]int, n), everDiff: make([]bool, n), everFired: make([]bool, n),
		base: make([]habitTotals, n),
	}
	for i, p := range lp.People {
		lp.tm.firstFire[i] = -1
		if p.Habit != nil {
			lp.tm.cells[i] = map[int32]bool{}
			lp.tm.base[i] = totalsOf(p)
		}
	}
}

func (lp *Loop) temperList() []string {
	if lp.tm == nil {
		return nil
	}
	out := make([]string, len(lp.People))
	for i, p := range lp.People {
		if p.Habit != nil {
			out[i] = temperNames[p.Habit.Temper]
		} else {
			out[i] = temperNames[TemperNone]
		}
	}
	return out
}

// afterTick compares person i's tick with the same tick of lap 1. h is the
// hash of its actions in this tick (0 = it did not act: dead).
func (tm *loopTemper) afterTick(lp *Loop, i int, h uint64) {
	p := lp.People[i]
	if p.Habit == nil {
		return
	}
	cell := int32(-1)
	if h != 0 {
		cell = int32(p.Y*lp.s.World.Size + p.X)
		tm.cells[i][cell] = true
	}
	if p.Habit.fired {
		p.Habit.fired = false
		tm.everFired[i] = true
		if tm.firstFire[i] < 0 {
			tm.firstFire[i] = lp.tick
		}
	}
	if lp.Lap == 0 {
		tm.refCell[i] = append(tm.refCell[i], cell)
		return
	}
	ref, refCell := lp.ref[i][lp.tick], tm.refCell[i][lp.tick]
	if h == 0 && ref == 0 {
		return
	}
	tm.ticks[i]++
	if h == ref {
		tm.sameAct[i]++
	}
	if h != 0 && ref != 0 {
		size := int32(lp.s.World.Size)
		d := abs(int(cell%size-refCell%size)) + abs(int(cell/size-refCell/size))
		tm.bothAlive[i]++
		tm.dist[i] += d
		if d == 0 {
			tm.sameCell[i]++
		}
	}
}

// drive is the term the Reward mechanism adds to a developer's lap fitness:
// minus Weight at full drive and full mean signal, for each drive.
func (tm *loopTemper) drive(p *NPC, base habitTotals) int {
	h := p.Habit
	if tm == nil || !tm.cfg.Reward || h == nil || h.Thinks == base.thinks {
		return 0
	}
	thinks := h.Thinks - base.thinks
	discomfort := h.Sameness * (h.SumSurprise - base.surprise) / thinks
	boredom := h.Novelty * (h.SumFamiliar - base.familiar) / thinks
	return -tm.cfg.Weight * (discomfort + boredom) / 10000
}

// record fills the per-temperament part of a lap record and starts the
// next lap's counts. gain is the fitness gained per person.
func (tm *loopTemper) record(lp *Loop, rec *LapRecord, gain []int) {
	rec.Tempers = map[string]*TemperLap{}
	for i, p := range lp.People {
		h := p.Habit
		if h == nil {
			continue
		}
		name := temperNames[h.Temper]
		tl := rec.Tempers[name]
		if tl == nil {
			tl = &TemperLap{FirstFire: -1}
			rec.Tempers[name] = tl
		}
		now, base := totalsOf(p), tm.base[i]
		tl.N++
		if p.Alive() {
			tl.Alive++
		}
		if lp.firstDiff[i] < 0 {
			tl.SameDay++
		} else {
			tm.everDiff[i] = true
			tl.FirstDiff = append(tl.FirstDiff, lp.firstDiff[i])
		}
		if tm.everDiff[i] {
			tl.EverDiff++
		}
		if tm.firstFire[i] >= 0 {
			tl.Fired++
			if tl.FirstFire < 0 || tm.firstFire[i] < tl.FirstFire {
				tl.FirstFire = tm.firstFire[i]
			}
		}
		if tm.everFired[i] {
			tl.EverFired++
		}
		tl.KeepFires += now.keep - base.keep
		tl.SeekFires += now.seek - base.seek
		tl.KeepBins += now.keepBins - base.keepBins
		tl.SeekBins += now.seekBins - base.seekBins
		tl.Switches += now.switches - base.switches
		if now.switches > base.switches {
			tl.Switchers++
		}
		tl.Thinks += now.thinks - base.thinks
		tl.Surprise += float64(now.surprise - base.surprise)
		tl.Familiar += float64(now.familiar - base.familiar)
		tl.FitMean += float64(gain[i])
		tl.Drive += float64(tm.drive(p, base))
		tl.Food += now.food - base.food
		tl.Cells += len(tm.cells[i])
		tl.Ticks += tm.ticks[i]
		tl.SameAct += tm.sameAct[i]
		tl.BothAlive += tm.bothAlive[i]
		tl.SameCell += tm.sameCell[i]
		tl.Dist += tm.dist[i]
		tl.Facts += float64(p.Mem.N)
		for k := 0; k < p.Mem.N; k++ {
			if p.Mem.Facts[k].Tick >= rec.Time-lp.Cfg.L {
				tl.SawEvent++
				break
			}
		}
		if lp.plain[i] {
			tl.Plain++
		}
		if lp.phase[i] {
			tl.Phase++
		}
		if readsTemperSensor(p.Genome) {
			tl.Reads++
		}
	}
	for _, tl := range rec.Tempers {
		if tl.Thinks > 0 {
			tl.Surprise /= float64(tl.Thinks)
			tl.Familiar /= float64(tl.Thinks)
		}
		tl.FitMean /= float64(tl.N)
		tl.Drive /= float64(tl.N)
		tl.Facts /= float64(tl.N)
		sort.Ints(tl.FirstDiff)
	}
}

// newLap resets the per-lap counts; call it when the persons have their
// bodies for the next lap.
func (tm *loopTemper) newLap(lp *Loop) {
	for i, p := range lp.People {
		if p.Habit == nil {
			continue
		}
		tm.cells[i] = map[int32]bool{}
		tm.ticks[i], tm.sameAct[i], tm.bothAlive[i], tm.sameCell[i], tm.dist[i] = 0, 0, 0, 0, 0
		tm.firstFire[i] = -1
		tm.base[i] = totalsOf(p)
	}
}

func readsTemperSensor(genome []byte) bool {
	for i := 0; i+1 < len(genome); i++ {
		if genome[i] == 0x8A && (genome[i+1] == Ring0Surprise || genome[i+1] == Ring0Familiar) {
			return true
		}
	}
	return false
}

// ---- a food-rich region that moves ----

// SetFoodPatch confines new food to a square of side Size/2 in one of the
// four quarters of the map (which = 0..3: northwest, southeast, northeast,
// southwest), or lifts the restriction (which < 0).
func (w *World) SetFoodPatch(which int) {
	if which < 0 {
		w.PatchSide = 0
		return
	}
	w.PatchSide = w.Size / 2
	w.PatchX, w.PatchY = 0, 0
	if q := which % 4; q == 1 || q == 2 {
		w.PatchX = w.Size - w.PatchSide
	}
	if q := which % 4; q == 1 || q == 3 {
		w.PatchY = w.Size - w.PatchSide
	}
}
