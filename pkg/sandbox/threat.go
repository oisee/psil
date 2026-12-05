package sandbox

import "fmt"

// A recurring event, and what a person that remembers can do about it
// (reports/2026-12-05-021).
//
// The event: in one food-rich patch stands a nest. At one phase of every
// period, while the nest stands, every person in that patch is struck
// (loses Damage health). A person learns of the event by being struck or by
// standing within sight of somebody who is.
//
// Two worlds have this event. In the loop the world is restored every
// period: the nest is back, whatever was done to it. In the periodic world
// nothing is restored: work done on the nest stays done.
//
// What a person can do:
//   dodge   leave the patch shortly before the phase it remembers. Works in
//           both worlds, has to be done every period.
//   fix     work on the nest (stand next to it; one unit of work per tick;
//           Work units remove it). The nest cannot be removed before the
//           event within one period, so in the loop this is wasted; in the
//           periodic world it ends the event for good.
//   probe   put a mark on the ground. A period later, look: a mark that is
//           still there says the world keeps what is done to it (periodic);
//           a mark that is gone says it does not (reset).
// Plans: ignore; dodge; fix (dodges too, while the nest stands); diag (probe,
// then fix if periodic and dodge if reset; dodge while undecided); flipped
// (diag with the reading of the probe inverted: a control).

const (
	TileNest = TilePoison + 1 + iota // 10: the cause of the event; harmless to walk on
	TileMark                         // 11: a person's mark; harmless
)

// Plans.
const (
	PlanIgnore = iota
	PlanDodge
	PlanFix
	PlanDiag
	PlanFlipped
	numPlans
)

var planNames = [numPlans]string{"ignore", "dodge", "fix", "diag", "flipped"}

// ParsePlan returns the plan for a name.
func ParsePlan(s string) (byte, error) {
	for i, n := range planNames {
		if n == s {
			return byte(i), nil
		}
	}
	return 0, fmt.Errorf("unknown plan %q (want one of %v)", s, planNames)
}

// Diagnoses.
const (
	DiagNone = iota
	DiagReset
	DiagPeriodic
)

// ThreatConfig configures the event and the persons' plan.
type ThreatConfig struct {
	Phase    int  // tick of the period at which the event happens
	Damage   int  // health lost by a person that is struck
	Work     int  // units of work that remove the nest
	Lead     int  // a person that expects the event is out of the patch from Phase-Lead to Phase
	Plan     byte // every person's plan
	Amnesia  bool // control: what a person knows of the event is wiped at the end of every period
	Scramble bool // control: the event is remembered at another phase and in another patch (fixed per person)
	NoNest   bool // control: the world has no nest, so no event
}

// DefaultThreatConfig returns the constants used in report 021.
func DefaultThreatConfig() ThreatConfig {
	return ThreatConfig{Phase: 40, Damage: 50, Work: 400, Lead: 12}
}

// Threat is the event's state in the world.
type Threat struct {
	Cfg     ThreatConfig
	Patch   int // the patch the nest stands in
	X, Y    int // the nest
	HP      int // work still needed
	hp0     int // HP at the snapshot
	Removed int // period in which the nest was removed, 0 = it stands (never reset)

	// the period being lived (see ThreatLap)
	lap ThreatLap
}

// threatMem is what one person knows; part of its Forager.
type threatMem struct {
	Known    bool
	Phase    int // as remembered
	Patch    int // as remembered
	NestGone bool
	Diag     byte
	Marked   bool
	MarkX    int
	MarkY    int
	MarkLap  int
}

// ThreatLap is the event's part of a lap record.
type ThreatLap struct {
	Plan      string `json:"plan"`
	Nest      bool   `json:"nest"`       // the nest stood at the phase of the event
	HP        int    `json:"hp"`         // work still needed when the period ended
	AtRisk    int    `json:"at_risk"`    // persons alive at the phase of the event
	Struck    int    `json:"struck"`     // of them struck
	Known     int    `json:"known"`      // persons that know of the event when the period ends
	Dodge     int    `json:"dodge"`      // person-ticks spent keeping out of a patch
	Work      int    `json:"work"`       // person-ticks spent working on the nest
	Marks     int    `json:"marks"`      // marks placed
	Reset     int    `json:"reset"`      // persons whose probe says reset, when the period ends
	Periodic  int    `json:"periodic"`   // ... says periodic
	Undecided int    `json:"undecided"`  // persons that know of the event and have no reading yet
	Fixers    int    `json:"fixers"`     // persons that would work on the nest now (by plan and reading)
	NewDiag   int    `json:"new_diag"`   // readings taken in this period
	WrongDiag int    `json:"wrong_diag"` // of them wrong for this world
}

// initThreat places the nest in the first rich patch. Call before the
// world is snapshot.
func (lp *Loop) initThreat(cfg ThreatConfig) {
	w := lp.s.World
	if w.Yield == nil || lp.Cfg.Forage == nil {
		panic("threat: needs yield patches and foragers")
	}
	t := &Threat{Cfg: cfg, Patch: int(w.Yield.Sched[0][0]), HP: cfg.Work, hp0: cfg.Work}
	t.X, t.Y = w.patchCentre(t.Patch)
	if cfg.NoNest {
		t.HP, t.hp0 = 0, 0
	} else {
		w.SetTile(t.X, t.Y, MakeTile(TileNest))
	}
	lp.s.Threat = t
	t.lap = ThreatLap{Plan: planNames[cfg.Plan]}
}

func (t *Threat) stands(w *World) bool { return w.TileAt(t.X, t.Y).Type() == TileNest }

// strike runs at the phase of the event.
func (lp *Loop) strike() {
	w, t := lp.s.World, lp.s.Threat
	t.lap.Nest = t.stands(w)
	var hit []*NPC
	for _, p := range w.NPCs {
		if !p.Alive() {
			continue
		}
		t.lap.AtRisk++
		if t.lap.Nest && w.PatchOf(p.X, p.Y) == t.Patch {
			hit = append(hit, p)
		}
	}
	for _, p := range hit {
		p.Health -= t.Cfg.Damage
		t.lap.Struck++
	}
	if len(hit) == 0 {
		return
	}
	sight := w.foodSight()
	for _, p := range w.NPCs {
		if p.Fg == nil {
			continue
		}
		for _, h := range hit {
			if abs(p.X-h.X)+abs(p.Y-h.Y) <= sight {
				p.Fg.learnThreat(lp, t)
				break
			}
		}
	}
}

// learnThreat: the person was struck or saw it.
func (f *Forager) learnThreat(lp *Loop, t *Threat) {
	m := &f.Thr
	m.Known, m.NestGone = true, false
	m.Phase, m.Patch = t.Cfg.Phase, t.Patch
	if t.Cfg.Scramble {
		m.Phase = (t.Cfg.Phase + 1 + f.Perm[0]*(lp.Cfg.L-1)/len(f.Perm)) % lp.Cfg.L
		m.Patch = f.Perm[t.Patch]
		if m.Patch == t.Patch {
			m.Patch = f.Perm[(t.Patch+1)%len(f.Perm)]
		}
	}
}

// reading is the result of the probe as the person acts on it.
func (t *Threat) reading(f *Forager) byte {
	d := f.Thr.Diag
	if t.Cfg.Plan == PlanFlipped && d != DiagNone {
		d = DiagReset + DiagPeriodic - d
	}
	return d
}

func (t *Threat) fixes(f *Forager) bool {
	switch t.Cfg.Plan {
	case PlanFix:
		return true
	case PlanDiag, PlanFlipped:
		return t.reading(f) == DiagPeriodic
	}
	return false
}

// threatMove is asked before the forager's ordinary move. ok = false: the
// event asks for nothing now.
func (s *Scheduler) threatMove(npc *NPC, here int) (move int, ok bool) {
	w, f, t, lp := s.World, npc.Fg, s.Threat, s.Loop
	m := &f.Thr
	if t.Cfg.Plan == PlanIgnore || !m.Known {
		return 0, false
	}
	sight := w.foodSight()
	probes := t.Cfg.Plan == PlanDiag || t.Cfg.Plan == PlanFlipped

	// what it can see from here
	if abs(npc.X-t.X)+abs(npc.Y-t.Y) <= sight {
		m.NestGone = !t.stands(w)
	}
	if probes && m.Marked && m.Diag == DiagNone && lp.Lap > m.MarkLap && abs(npc.X-m.MarkX)+abs(npc.Y-m.MarkY) <= sight {
		m.Diag = DiagReset
		if w.TileAt(m.MarkX, m.MarkY).Type() == TileMark {
			m.Diag = DiagPeriodic
		}
		t.lap.NewDiag++
		if (m.Diag == DiagReset) == lp.Cfg.NoReset {
			t.lap.WrongDiag++
		}
	}
	if probes && !m.Marked && w.TileAt(npc.X, npc.Y).Type() == TileEmpty {
		w.SetTile(npc.X, npc.Y, MakeTile(TileMark))
		m.Marked, m.MarkX, m.MarkY, m.MarkLap = true, npc.X, npc.Y, lp.Lap
		t.lap.Marks++
	}

	// keep out of the remembered patch around the remembered phase
	if !m.NestGone && lp.tick >= m.Phase-t.Cfg.Lead && lp.tick <= m.Phase {
		if here == m.Patch {
			t.lap.Dodge++
			return w.stepOut(npc.X, npc.Y, m.Patch), true
		}
		if f.Target == m.Patch || s.nextTo(npc, m.Patch) {
			t.lap.Dodge++
			return DirNone, true
		}
		return 0, false
	}

	// look at the mark, a period later
	if probes && m.Marked && m.Diag == DiagNone && lp.Lap > m.MarkLap {
		return w.stepToward(npc.X, npc.Y, m.MarkX, m.MarkY), true
	}

	// work on the nest
	if t.fixes(f) && !m.NestGone && npc.Energy >= 80 {
		if abs(npc.X-t.X)+abs(npc.Y-t.Y) <= 1 {
			if t.stands(w) {
				t.lap.Work++
				if t.HP--; t.HP <= 0 {
					w.SetTile(t.X, t.Y, MakeTile(TileEmpty))
					m.NestGone = true
					t.Removed = lp.Lap + 1
				}
			}
			return DirNone, true
		}
		return w.stepToward(npc.X, npc.Y, t.X, t.Y), true
	}
	return 0, false
}

// nextTo reports whether a step in some direction would take the person into patch p.
func (s *Scheduler) nextTo(npc *NPC, p int) bool {
	w := s.World
	for d := 1; d <= 4; d++ {
		if x, y := npc.X+dirDelta[d][0], npc.Y+dirDelta[d][1]; w.InBounds(x, y) && w.PatchOf(x, y) == p {
			return true
		}
	}
	return false
}

// stepOut returns a step toward the nearest cell outside patch p.
func (w *World) stepOut(x, y, p int) int {
	x0, y0, x1, y1 := w.patchBounds(p)
	best, bestD := DirNone, 1<<30
	for d, far := range [5]int{0, y - y0 + 1, x1 - x, y1 - y, x - x0 + 1} {
		if d == DirNone {
			continue
		}
		tx, ty := x+dirDelta[d][0]*far, y+dirDelta[d][1]*far
		if w.InBounds(tx, ty) && far < bestD && w.canStep(x, y, d) {
			best, bestD = d, far
		}
	}
	return best
}

// recordThreat closes the period's record.
func (lp *Loop) recordThreat(rec *LapRecord) {
	t := lp.s.Threat
	tl := t.lap
	tl.HP = t.HP
	for _, p := range lp.People {
		m := &p.Fg.Thr
		if m.Known {
			tl.Known++
			switch m.Diag {
			case DiagReset:
				tl.Reset++
			case DiagPeriodic:
				tl.Periodic++
			default:
				tl.Undecided++
			}
			if t.fixes(p.Fg) {
				tl.Fixers++
			}
		}
		if t.Cfg.Amnesia {
			*m = threatMem{}
		}
	}
	rec.Threat = &tl
	t.lap = ThreatLap{Plan: tl.Plan}
}
