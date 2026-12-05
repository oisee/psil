package sandbox

import (
	"fmt"
	"math/rand"
)

// Prospective memory (reports/2026-12-05-020): a world in which past
// experience can predict future food, and hand-written controllers that do
// or do not use it.
//
// Yield: the map is cut into G x G patches. A few of them are rich: together
// they receive Share of all new food, the others share the rest. Time is cut
// into blocks of Block ticks; from one block to the next the set of rich
// patches stays with probability Stay and is drawn anew otherwise. The whole
// schedule is drawn in advance from a seed of its own, so every controller
// in a comparison lives under the same schedule. How much food is spawned is
// decided as without yields (World.RespawnFood); a yield only says where.

// Yield is the schedule of rich patches.
type Yield struct {
	G     int      // patches per side
	Rich  int      // rich patches at any time
	Share float64  // share of new food that falls in the rich patches
	Block int      // ticks per block
	Sched [][]byte // per block: the rich patches

	// Extra: an optional overlay (the loop event of report 021): from tick
	// ExtraFrom on, new food falls in patch ExtraPatch with probability
	// ExtraShare, by the schedule otherwise. Off when ExtraShare is 0.
	ExtraPatch int
	ExtraShare float64
	ExtraFrom  int
}

// NewYield draws a schedule of `blocks` blocks. stay = 1: the rich patches
// never change; stay = 0: a new draw every block. shuffle permutes the
// blocks in time: the same blocks, their order destroyed (a control).
func NewYield(g, rich int, share float64, block int, stay float64, blocks int, shuffle bool, seed int64) *Yield {
	if g < 1 || rich < 1 || rich >= g*g || block < 1 || blocks < 1 {
		panic(fmt.Sprintf("yield: bad parameters g=%d rich=%d block=%d blocks=%d", g, rich, block, blocks))
	}
	rng := rand.New(rand.NewSource(seed*6151 + 29))
	y := &Yield{G: g, Rich: rich, Share: share, Block: block, Sched: make([][]byte, blocks)}
	draw := func() []byte {
		p := rng.Perm(g * g)[:rich]
		out := make([]byte, rich)
		for i, v := range p {
			out[i] = byte(v)
		}
		return out
	}
	for b := range y.Sched {
		if b > 0 && rng.Float64() < stay {
			y.Sched[b] = y.Sched[b-1]
		} else {
			y.Sched[b] = draw()
		}
	}
	if shuffle {
		rng.Shuffle(blocks, func(a, b int) { y.Sched[a], y.Sched[b] = y.Sched[b], y.Sched[a] })
	}
	return y
}

func (y *Yield) rich(tick int) []byte {
	b := tick / y.Block
	if b < 0 {
		b = 0
	}
	return y.Sched[b%len(y.Sched)]
}

// Weight is the share of new food that falls in patch p at this tick.
func (y *Yield) Weight(tick, p int) float64 {
	w := (1 - y.Share) / float64(y.G*y.G-y.Rich)
	for _, r := range y.rich(tick) {
		if int(r) == p {
			w = y.Share / float64(y.Rich)
		}
	}
	if y.ExtraShare > 0 && tick >= y.ExtraFrom {
		w *= 1 - y.ExtraShare
		if p == y.ExtraPatch {
			w += y.ExtraShare
		}
	}
	return w
}

// MeanWeight is the mean of Weight over ticks [from, to).
func (y *Yield) MeanWeight(from, to, p int) float64 {
	s := 0.0
	for t := from; t < to; t++ {
		s += y.Weight(t, p)
	}
	return s / float64(to-from)
}

// pick draws the patch a new food item falls in.
func (y *Yield) pick(tick int, rng *rand.Rand) int {
	u := rng.Float64()
	if y.ExtraShare > 0 && tick >= y.ExtraFrom {
		if u < y.ExtraShare {
			rng.Intn(y.G*y.G - y.Rich) // keep the number of draws per item fixed
			return y.ExtraPatch
		}
		u = (u - y.ExtraShare) / (1 - y.ExtraShare)
	}
	rich := y.rich(tick)
	if u < y.Share {
		rng.Intn(y.G*y.G - y.Rich)
		return int(rich[int(u/y.Share*float64(y.Rich))%y.Rich])
	}
	k := rng.Intn(y.G*y.G - y.Rich) // the k-th poor patch
	for p := 0; p < y.G*y.G; p++ {
		poor := true
		for _, r := range rich {
			if int(r) == p {
				poor = false
			}
		}
		if poor {
			if k == 0 {
				return p
			}
			k--
		}
	}
	return 0
}

// PatchOf returns the patch of a cell.
func (w *World) PatchOf(x, y int) int {
	g := w.Yield.G
	return y*g/w.Size*g + x*g/w.Size
}

// patchBounds returns the cells [x0,x1) x [y0,y1) of patch p.
func (w *World) patchBounds(p int) (x0, y0, x1, y1 int) {
	g := w.Yield.G
	px, py := p%g, p/g
	return (px*w.Size + g - 1) / g, (py*w.Size + g - 1) / g, ((px+1)*w.Size + g - 1) / g, ((py+1)*w.Size + g - 1) / g
}

func (w *World) patchCentre(p int) (int, int) {
	x0, y0, x1, y1 := w.patchBounds(p)
	return (x0 + x1 - 1) / 2, (y0 + y1 - 1) / 2
}

// ---- controllers ----

// Forager kinds. Brain: the genome moves the person, the forager only counts
// and learns (what the person could have known). Value, Shuffled, WSLS and
// Random replace the genome's move and action altogether. Home and Jitter
// override the genome's move the way a temperament reflex does; the genome's
// action stands.
const (
	ForageBrain    = iota
	ForageValue    // goes to the patch it remembers as best
	ForageShuffled // the same memory, read through a fixed random permutation of the patches
	ForageWSLS     // win-stay, lose-shift: knows only the patch it is in, shifts to a random other one
	ForageRandom   // changes patch at random with probability Hop per decision
	ForageHome     // genome moves; pulled back when further than HomeRadius from home
	ForageJitter   // genome moves; with probability Jitter per tick a random step instead
	numForage
)

var forageNames = [numForage]string{"brain", "value", "shuffled", "wsls", "random", "home", "jitter"}

// ParseForage returns the kind for a name.
func ParseForage(s string) (byte, error) {
	for i, n := range forageNames {
		if n == s {
			return byte(i), nil
		}
	}
	return 0, fmt.Errorf("unknown forager %q (want one of %v)", s, forageNames)
}

// ForageConfig holds the controllers' constants. They were fixed before the
// measurement (see the report) and are the same for every kind.
type ForageConfig struct {
	Kind       byte
	Alpha      float64 // learning rate of the intake estimate of the patch the person is in
	Forget     float64 // per tick, estimates of the other patches return to the prior at this rate
	Prior      float64 // a person's first guess of its own mean intake (food per tick); see Forager.Mean
	MeanRate   float64 // learning rate of the person's own mean intake
	Dwell      int     // ticks between decisions
	Cost       float64 // estimate given up per patch width of travel
	Hop        float64 // ForageRandom: probability of changing patch at a decision
	HomeRadius int     // ForageHome
	Jitter     float64 // ForageJitter
	Amnesia    bool    // control: estimates are wiped at the end of every period
}

// DefaultForageConfig returns the constants used in report 020.
func DefaultForageConfig() ForageConfig {
	return ForageConfig{Alpha: 0.02, Forget: 1.0 / 300, Prior: 0.04, MeanRate: 1.0 / 500, Dwell: 25, Cost: 0.005, Hop: 0.5, HomeRadius: 4, Jitter: 0.35}
}

// Forager is one person's forager state. It belongs to the person and
// survives death and a new body.
type Forager struct {
	Kind   byte
	Est    []float64 // intake estimate per patch
	Mean   float64   // the person's own mean intake: what a patch it knows nothing about is taken to give
	Perm   []int     // ForageShuffled: the patch whose estimate is read for patch q
	Target int       // patch it is heading for or staying in
	Wait   int       // ticks until the next decision
	HomeX  int
	HomeY  int
	rng    *rand.Rand

	// counters (never reset; the lap record takes differences)
	Ate, Steps, Decisions, Switches, Overrides, Ticks, RichTicks int

	Thr threatMem // what it knows of the recurring event (see threat.go)

	ateNow bool
	tick   int // the tick it last acted in (a genome can act several times per tick; a forager acts once)
}

// NewForager makes a forager for a person standing at (x, y).
func NewForager(cfg ForageConfig, patches, x, y int, seed int64) *Forager {
	f := &Forager{Kind: cfg.Kind, Est: make([]float64, patches), Target: -1, HomeX: x, HomeY: y, tick: -1,
		rng: rand.New(rand.NewSource(seed))}
	f.Mean = cfg.Prior
	for i := range f.Est {
		f.Est[i] = cfg.Prior
	}
	f.Perm = f.rng.Perm(patches)
	return f
}

// Belief is what the forager acts on for patch q.
func (f *Forager) Belief(q int) float64 {
	if f.Kind == ForageShuffled {
		return f.Est[f.Perm[q]]
	}
	return f.Est[q]
}

// BestOther returns the patch other than `here` with the highest belief
// (the lowest index on ties).
func (f *Forager) BestOther(here int) int {
	best := -1
	for q := range f.Est {
		if q != here && (best < 0 || f.Belief(q) > f.Belief(best)) {
			best = q
		}
	}
	return best
}

// Top returns the k patches with the highest belief (the lowest index on ties).
func (f *Forager) Top(k int) []int {
	var out []int
	for len(out) < k {
		best := -1
		for q := range f.Est {
			taken := false
			for _, o := range out {
				taken = taken || o == q
			}
			if !taken && (best < 0 || f.Belief(q) > f.Belief(best)) {
				best = q
			}
		}
		out = append(out, best)
	}
	return out
}

// forage runs once per tick for a living person with a forager, in place of
// (or on top of) the move and action its genome chose.
func (s *Scheduler) forage(npc *NPC, move, action int) (int, int) {
	w, f, cfg := s.World, npc.Fg, s.Forage
	if f.tick == w.Tick { // the genome yielded and acts again in this tick
		if f.Kind == ForageBrain || f.Kind == ForageHome || f.Kind == ForageJitter {
			return move, action
		}
		return DirNone, ActionIdle
	}
	f.tick = w.Tick
	here := w.PatchOf(npc.X, npc.Y)

	// learn: did I eat on the last tick, here
	obs := 0.0
	if f.ateNow {
		obs = 1
	}
	f.ateNow = false
	f.Mean += cfg.MeanRate * (obs - f.Mean)
	f.Est[here] += cfg.Alpha * (obs - f.Est[here])
	for q := range f.Est {
		if q != here {
			f.Est[q] += cfg.Forget * (f.Mean - f.Est[q])
		}
	}
	f.Ticks++
	if w.Yield.Weight(w.Tick, here) > 1/float64(len(f.Est)) {
		f.RichTicks++
	}

	switch f.Kind {
	case ForageBrain:
		return move, action
	case ForageHome:
		if abs(npc.X-f.HomeX)+abs(npc.Y-f.HomeY) > cfg.HomeRadius {
			f.Overrides++
			return w.stepToward(npc.X, npc.Y, f.HomeX, f.HomeY), action
		}
		return move, action
	case ForageJitter:
		if f.rng.Float64() < cfg.Jitter {
			f.Overrides++
			return f.rng.Intn(4) + 1, action
		}
		return move, action
	}

	// decide where to be
	if f.Target < 0 {
		f.Target, f.Wait = here, cfg.Dwell
	}
	if here == f.Target {
		if f.Wait--; f.Wait <= 0 {
			f.Wait = cfg.Dwell
			f.Decisions++
			next := here
			switch f.Kind {
			case ForageValue, ForageShuffled:
				g := w.Yield.G
				best, bestV := here, f.Belief(here)
				for q := range f.Est {
					d := abs(q%g-here%g) + abs(q/g-here/g)
					if v := f.Belief(q) - cfg.Cost*float64(d); v > bestV {
						best, bestV = q, v
					}
				}
				next = best
			case ForageWSLS:
				if f.Est[here] < f.Mean {
					next = f.otherPatch(here)
				}
			case ForageRandom:
				if f.rng.Float64() < cfg.Hop {
					next = f.otherPatch(here)
				}
			}
			if next != here {
				f.Switches++
				f.Target = next
			}
		}
	}

	if s.Threat != nil {
		if mv, ok := s.threatMove(npc, here); ok {
			return mv, ActionIdle
		}
	}

	// move: to food in sight, else to the target patch, else about the patch
	if d := w.NearestFoodDir(npc.X, npc.Y); d != DirNone {
		return d, ActionIdle
	}
	if here != f.Target {
		cx, cy := w.patchCentre(f.Target)
		return w.stepToward(npc.X, npc.Y, cx, cy), ActionIdle
	}
	x0, y0, x1, y1 := w.patchBounds(here)
	for try := 0; try < 4; try++ {
		d := f.rng.Intn(4) + 1
		nx, ny := npc.X+dirDelta[d][0], npc.Y+dirDelta[d][1]
		if nx >= x0 && nx < x1 && ny >= y0 && ny < y1 && w.canStep(npc.X, npc.Y, d) {
			return d, ActionIdle
		}
	}
	return DirNone, ActionIdle
}

func (f *Forager) otherPatch(here int) int {
	q := f.rng.Intn(len(f.Est) - 1)
	if q >= here {
		q++
	}
	return q
}

// ---- the lap record ----

// ForageLap is the foragers' part of a lap record: sums over the persons
// for the lap just ended.
type ForageLap struct {
	Kind      string  `json:"kind"`
	N         int     `json:"n"`
	Alive     int     `json:"alive"`     // alive when the period ended
	Food      int     `json:"food"`      // food items eaten
	Steps     int     `json:"steps"`     // cells walked
	Decisions int     `json:"decisions"` // patch decisions taken (value, shuffled, wsls, random)
	Switches  int     `json:"switches"`  // decisions that changed patch
	Overrides int     `json:"overrides"` // ticks on which home or jitter replaced the genome's move
	Pred      float64 `json:"pred"`      // sum over the living: true yield weight, over the next period, of the patch other than its own it believes best, as a multiple of the mean weight (1 = chance)
	PredN     int     `json:"pred_n"`
	PredTop   float64 `json:"pred_top"`   // the same for the patches it believes richest, as many as there are rich ones, its own included (1 = chance, Share*G*G/Rich = all of them right)
	Ticks     int     `json:"ticks"`      // person-ticks lived
	RichTicks int     `json:"rich_ticks"` // of them in a rich patch
	Lost      int     `json:"lost"`       // food that disappeared uneaten in this period (FoodTTL)
	Spawned   int     `json:"spawned"`    // food that appeared in this period
}

type forageBase struct{ ate, steps, decisions, switches, overrides, ticks, richTicks int }

type forageWorld struct{ lost, spawned int }

func (lp *Loop) initForage(cfg ForageConfig) {
	w := lp.s.World
	if w.Yield == nil {
		panic("forage: the world has no yield patches")
	}
	lp.s.Forage = &cfg
	lp.fgBase = make([]forageBase, len(lp.People))
	lp.fgWorld = forageWorld{w.FoodLost, w.FoodSpawned}
	for i, p := range lp.People {
		p.Fg = NewForager(cfg, w.Yield.G*w.Yield.G, p.X, p.Y, lp.Cfg.Seed*15485863+int64(i)*32452843+11)
	}
}

func (lp *Loop) recordForage(rec *LapRecord) {
	w := lp.s.World
	y := w.Yield
	fl := &ForageLap{Kind: forageNames[lp.s.Forage.Kind]}
	mean := 1 / float64(y.G*y.G)
	for i, p := range lp.People {
		f, b := p.Fg, &lp.fgBase[i]
		fl.N++
		fl.Food += f.Ate - b.ate
		fl.Steps += f.Steps - b.steps
		fl.Decisions += f.Decisions - b.decisions
		fl.Switches += f.Switches - b.switches
		fl.Overrides += f.Overrides - b.overrides
		fl.Ticks += f.Ticks - b.ticks
		fl.RichTicks += f.RichTicks - b.richTicks
		*b = forageBase{f.Ate, f.Steps, f.Decisions, f.Switches, f.Overrides, f.Ticks, f.RichTicks}
		if p.Alive() && w.npcByID[p.ID] == p {
			fl.Alive++
			here := w.PatchOf(p.X, p.Y)
			fl.Pred += y.MeanWeight(w.Tick, w.Tick+lp.Cfg.L, f.BestOther(here)) / mean
			fl.PredN++
			for _, q := range f.Top(y.Rich) {
				fl.PredTop += y.MeanWeight(w.Tick, w.Tick+lp.Cfg.L, q) / mean / float64(y.Rich)
			}
		}
		if lp.s.Forage.Amnesia {
			for q := range f.Est {
				f.Est[q] = f.Mean
			}
		}
	}
	fl.Lost, fl.Spawned = w.FoodLost-lp.fgWorld.lost, w.FoodSpawned-lp.fgWorld.spawned
	lp.fgWorld = forageWorld{w.FoodLost, w.FoodSpawned}
	rec.Forage = fl
}
