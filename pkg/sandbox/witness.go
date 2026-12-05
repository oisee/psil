package sandbox

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

// Witness world: persistent persons, fact memory, theft and a chronicle.
//
// A person is an NPC slot: NPC.ID is assigned once by World.Spawn, is never
// reused, and GA.Evolve overwrites the genome in place, so the ID already
// survives brain replacement. NPC.BrainSwaps counts the replacements.
// Everything in this file is passive: it reads the world and never draws
// from an RNG, so switching it on does not change a run.

// Fact kinds.
const (
	FactTheft  = 1
	FactAttack = 2
	FactKill   = 3
	FactTrade  = 4
)

var factKindNames = [...]string{"none", "theft", "attack", "kill", "trade"}

// FactKindName returns the chronicle name of a fact kind.
func FactKindName(k byte) string {
	if int(k) < len(factKindNames) {
		return factKindNames[k]
	}
	return "unknown"
}

var itemNames = [...]string{"none", "foodpack", "tool", "weapon", "treasure", "crystal", "shield", "compass"}

// ItemName returns the chronicle name of an item type. ItemGold is "gold".
func ItemName(item byte) string {
	if item == ItemGold {
		return "gold"
	}
	if int(item) < len(itemNames) {
		return itemNames[item]
	}
	return "unknown"
}

// ItemGold marks gold in facts and events (it is not a holdable item).
const ItemGold = 255

// placeNames are the 3x3 coarse regions of the map, row by row.
var placeNames = [...]string{
	"northwest", "north", "northeast",
	"west", "center", "east",
	"southwest", "south", "southeast",
}

// PlaceOf returns the region index (0-8) of a map cell.
func (w *World) PlaceOf(x, y int) byte {
	col := x * 3 / w.Size
	row := y * 3 / w.Size
	if col < 0 {
		col = 0
	}
	if col > 2 {
		col = 2
	}
	if row < 0 {
		row = 0
	}
	if row > 2 {
		row = 2
	}
	return byte(row*3 + col)
}

// PlaceName returns the region name for a region index.
func PlaceName(p byte) string {
	if int(p) < len(placeNames) {
		return placeNames[p]
	}
	return "nowhere"
}

const (
	nameConsonants = "bdfgklmnprstvz"
	nameVowels     = "aeiou"
)

// PersonName returns a short pronounceable name that is unique per person ID:
// the ID is scrambled by an odd multiplier (a bijection on 16 bits) and
// written in base 70 with consonant+vowel syllables, at least two.
func PersonName(id uint16) string {
	n := int(id * 40503)
	base := len(nameConsonants) * len(nameVowels)
	var syl []byte
	for len(syl) < 4 || n > 0 {
		d := n % base
		n /= base
		syl = append(syl, nameConsonants[d/len(nameVowels)], nameVowels[d%len(nameVowels)])
	}
	syl[0] -= 'a' - 'A'
	return string(syl)
}

// Fact is one remembered event. Repeats of the same (kind, actor, target,
// item) are folded into one entry: First..Tick is the span, Count the number.
type Fact struct {
	First  int    // tick of the first occurrence
	Tick   int    // tick of the latest occurrence
	Count  int    // occurrences folded into this entry
	Kind   byte   // FactTheft, FactAttack, ...
	Actor  uint16 // person ID
	Target uint16 // person ID
	Item   byte   // item type, ItemGold, or ItemNone
	Place  byte   // region index of the latest occurrence

	// Lap stamps, kept only when Memory.Period is set (time loop).
	Phase   int // phase (time mod Period) of the first stamped occurrence
	Laps    int // different laps with an occurrence at that phase (within Window)
	LastLap int // lap of the latest such occurrence
}

// MemorySize is the number of facts a person can hold.
const MemorySize = 24

// Memory is a person's bounded fact store. When full, the entry that was
// refreshed longest ago is overwritten.
type Memory struct {
	Facts [MemorySize]Fact
	N     int

	// Time loop only (see loop.go): with Period > 0 every entry also keeps
	// lap stamps, where lap = (tick-Origin)/Period.
	Period, Origin, Window int
}

// Remember stores a fact, folding it into a matching entry if there is one.
func (m *Memory) Remember(f Fact) {
	if f.Count == 0 {
		f.Count = 1
	}
	if f.First == 0 {
		f.First = f.Tick
	}
	if m.Period > 0 {
		f.Phase, f.LastLap, f.Laps = (f.Tick-m.Origin)%m.Period, (f.Tick-m.Origin)/m.Period, 1
	}
	for i := 0; i < m.N; i++ {
		e := &m.Facts[i]
		if e.Kind == f.Kind && e.Actor == f.Actor && e.Target == f.Target && e.Item == f.Item {
			e.Tick = f.Tick
			e.Place = f.Place
			e.Count += f.Count
			if m.Period > 0 {
				e.stamp(f, m.Period, m.Window)
			}
			return
		}
	}
	if m.N < MemorySize {
		m.Facts[m.N] = f
		m.N++
		return
	}
	oldest := 0
	for i := 1; i < m.N; i++ {
		if m.Facts[i].Tick < m.Facts[oldest].Tick {
			oldest = i
		}
	}
	m.Facts[oldest] = f
}

// lapsOf returns the lap stamp of the entry f folds into (0 if none).
func (m *Memory) lapsOf(f Fact) int {
	for i := 0; i < m.N; i++ {
		e := &m.Facts[i]
		if e.Kind == f.Kind && e.Actor == f.Actor && e.Target == f.Target && e.Item == f.Item {
			return e.Laps
		}
	}
	return 0
}

// Recalls reports whether the memory still holds an entry of this kind,
// actor and target whose span covers the given tick.
func (m *Memory) Recalls(kind byte, actor, target uint16, tick int) bool {
	if m == nil {
		return false
	}
	for i := 0; i < m.N; i++ {
		e := &m.Facts[i]
		if e.Kind == kind && e.Actor == actor && e.Target == target && e.First <= tick && tick <= e.Tick {
			return true
		}
	}
	return false
}

// List returns the remembered facts, oldest first.
func (m *Memory) List() []Fact {
	if m == nil {
		return nil
	}
	out := make([]Fact, m.N)
	copy(out, m.Facts[:m.N])
	sort.SliceStable(out, func(i, j int) bool { return out[i].Tick < out[j].Tick })
	return out
}

// TheftRecord is one theft as the chronicle keeps it.
type TheftRecord struct {
	Case      int
	Tick      int
	Thief     uint16
	Victim    uint16
	Item      byte   // item type or ItemGold
	ItemID    string // unique atom for the stolen thing, e.g. "tool_3"
	Gold      int    // gold taken (gold thefts only)
	X, Y      int
	Place     byte
	Witnesses []uint16
}

type personRec struct {
	born  int
	died  int // -1 while alive
	swaps []int
}

// RecallStat counts thefts whose witnesses were asked again after a delay.
type RecallStat struct {
	Delay      int `json:"delay"`
	Due        int `json:"due"`         // thefts old enough to be asked about
	DueWitness int `json:"due_witness"` // ... that had at least one witness
	AliveAny   int `json:"alive_any"`   // ... with a witness still alive
	Remembered int `json:"remembered"`  // ... with a living witness who still recalls it
	cursor     int
}

// SurvivalStat counts persons alive at tick From who are still alive at To.
type SurvivalStat struct {
	From      int `json:"from"`
	To        int `json:"to"`
	Alive     int `json:"alive"`      // persons alive at From
	Survived  int `json:"survived"`   // of those, alive at To (same person ID)
	SameBrain int `json:"same_brain"` // of those, with no brain replacement in between
}

// Witness observes a Scheduler: it gives persons their memory, records
// events with witnesses and optionally writes a JSON-lines chronicle.
type Witness struct {
	Sight int       // Manhattan sight radius
	Out   io.Writer // chronicle (JSON lines); nil = keep statistics only

	Thefts    []*TheftRecord
	Attacks   int
	Kills     int
	Trades    int
	Witnessed map[byte][2]int // per fact kind: [events, events with >=1 witness]
	Recall    []RecallStat

	Shift int  // added to World.Tick in memories (a time loop rewinds the world clock)
	Quiet bool // suppress chronicle lines until Finish (the loop writes lap records only)
	// DejaVu: when a person sees or takes part in an event that its memory
	// already holds from an earlier lap at the same phase, NPC.DejaVu is set
	// to the number of laps; brains read it once in Ring0NearTrust.
	DejaVu bool

	world    *World
	persons  map[uint16]*personRec
	ids      []uint16          // person IDs in order of appearance
	nextItem uint32            // stolen item instance counter
	itemID   map[uint32]string // ItemTag -> atom
	trades   []tradeEvent      // trades of the current tick, sorted before emit
	enc      *json.Encoder
}

type tradeEvent struct {
	a, b         *NPC
	itemA, itemB byte // what a and b gave
}

// DefaultSight is the default sight radius (Manhattan distance).
const DefaultSight = 8

// NewWitness creates a witness layer for the world. out may be nil.
func NewWitness(w *World, out io.Writer) *Witness {
	wt := &Witness{
		Sight:     DefaultSight,
		Out:       out,
		Witnessed: make(map[byte][2]int),
		Recall:    []RecallStat{{Delay: 200}, {Delay: 1000}},
		world:     w,
		persons:   make(map[uint16]*personRec),
		itemID:    make(map[uint32]string),
	}
	if out != nil {
		wt.enc = json.NewEncoder(out)
	}
	return wt
}

// now is the time memories are stamped with.
func (wt *Witness) now() int { return wt.world.Tick + wt.Shift }

func (wt *Witness) emit(v interface{}) {
	if wt.enc != nil && !wt.Quiet {
		wt.enc.Encode(v)
	}
}

type factLine struct {
	T    string `json:"t"` // "fact"
	Tick int    `json:"tick"`
	Case int    `json:"case,omitempty"`
	Rel  string `json:"rel"`
	S    string `json:"s"`
	O    string `json:"o"`
	Item string `json:"item,omitempty"`
	Via  string `json:"via,omitempty"`
}

type eventLine struct {
	T         string   `json:"t"` // "event"
	Tick      int      `json:"tick"`
	Kind      string   `json:"kind"`
	Case      int      `json:"case,omitempty"`
	Actor     string   `json:"actor"`
	Target    string   `json:"target"`
	Item      string   `json:"item,omitempty"`
	ItemID    string   `json:"item_id,omitempty"`
	Item2     string   `json:"item2,omitempty"` // trade: what target gave
	Gold      int      `json:"gold,omitempty"`
	X         int      `json:"x"`
	Y         int      `json:"y"`
	Place     string   `json:"place"`
	Witnesses []string `json:"witnesses"`
}

// census registers persons that appeared since the last tick.
func (wt *Witness) census() {
	if wt == nil {
		return
	}
	for _, npc := range wt.world.NPCs {
		if _, ok := wt.persons[npc.ID]; ok {
			continue
		}
		wt.persons[npc.ID] = &personRec{born: wt.world.Tick, died: -1}
		wt.ids = append(wt.ids, npc.ID)
		if npc.Mem == nil {
			npc.Mem = &Memory{}
		}
		wt.emit(struct {
			T    string `json:"t"`
			Tick int    `json:"tick"`
			ID   uint16 `json:"id"`
			Name string `json:"name"`
		}{"person", wt.world.Tick, npc.ID, PersonName(npc.ID)})
	}
}

// observe stores the fact in the memory of actor, target and everyone alive
// within sight of (x,y), and returns the witnesses (neither actor nor target).
func (wt *Witness) observe(f Fact, x, y int) []uint16 {
	var witnesses []uint16
	for _, npc := range wt.world.NPCs {
		own := npc.ID == f.Actor || npc.ID == f.Target
		if !own && (!npc.Alive() || abs(npc.X-x)+abs(npc.Y-y) > wt.Sight) {
			continue
		}
		if npc.Mem == nil {
			npc.Mem = &Memory{}
		}
		npc.Mem.Remember(f)
		if npc.Habit != nil {
			npc.Habit.saw(f.Kind)
		}
		if wt.DejaVu {
			if laps := npc.Mem.lapsOf(f); laps >= 2 {
				npc.DejaVu = laps
			}
		}
		if !own {
			witnesses = append(witnesses, npc.ID)
		}
	}
	c := wt.Witnessed[f.Kind]
	c[0]++
	if len(witnesses) > 0 {
		c[1]++
	}
	wt.Witnessed[f.Kind] = c
	return witnesses
}

func names(ids []uint16) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = PersonName(id)
	}
	return out
}

// tagItem gives the item an NPC holds a chronicle identity (if it has none).
func (wt *Witness) tagItem(npc *NPC, item byte) string {
	if npc.ItemTag == 0 {
		wt.nextItem++
		npc.ItemTag = wt.nextItem
		wt.itemID[npc.ItemTag] = fmt.Sprintf("%s_%d", ItemName(item), npc.ItemTag)
	}
	return wt.itemID[npc.ItemTag]
}

// theft records a theft that just happened. For item thefts the thief already
// holds the item (and its tag, if it had one); gold > 0 means a gold theft.
func (wt *Witness) theft(thief, victim *NPC, item byte, gold int) {
	if wt == nil {
		return
	}
	w := wt.world
	rec := &TheftRecord{
		Case: len(wt.Thefts) + 1, Tick: wt.now(),
		Thief: thief.ID, Victim: victim.ID,
		Item: item, Gold: gold,
		X: victim.X, Y: victim.Y, Place: w.PlaceOf(victim.X, victim.Y),
	}
	prevTag := thief.ItemTag
	if gold > 0 {
		rec.ItemID = fmt.Sprintf("gold_c%d", rec.Case)
	} else {
		rec.ItemID = wt.tagItem(thief, item)
	}
	rec.Witnesses = wt.observe(Fact{Tick: wt.now(), Kind: FactTheft, Actor: thief.ID, Target: victim.ID, Item: item, Place: rec.Place}, rec.X, rec.Y)
	wt.Thefts = append(wt.Thefts, rec)

	place := PlaceName(rec.Place)
	wt.emit(eventLine{T: "event", Tick: w.Tick, Kind: "theft", Case: rec.Case,
		Actor: PersonName(thief.ID), Target: PersonName(victim.ID),
		Item: ItemName(item), ItemID: rec.ItemID, Gold: gold,
		X: rec.X, Y: rec.Y, Place: place, Witnesses: names(rec.Witnesses)})
	if wt.enc == nil {
		return
	}
	wt.emit(factLine{T: "fact", Tick: w.Tick, Case: rec.Case, Rel: "owns", S: PersonName(victim.ID), O: rec.ItemID})
	wt.emit(factLine{T: "fact", Tick: w.Tick, Case: rec.Case, Rel: "lay", S: rec.ItemID, O: place})
	for _, npc := range w.NPCs {
		if npc.Alive() {
			wt.emit(factLine{T: "fact", Tick: w.Tick, Case: rec.Case, Rel: "was", S: PersonName(npc.ID), O: PlaceName(w.PlaceOf(npc.X, npc.Y))})
		}
	}
	if gold == 0 && prevTag != 0 {
		// an already-stolen item changed hands again
		wt.emit(factLine{T: "fact", Tick: w.Tick, Rel: "got", S: PersonName(thief.ID), O: PersonName(victim.ID), Item: rec.ItemID, Via: "theft"})
	}
}

// attack records an attack; killed adds a kill event; looted is the item the
// attacker took from the dead target (ItemNone if nothing).
func (wt *Witness) attack(attacker, target *NPC, killed bool, looted byte) {
	if wt == nil {
		return
	}
	w := wt.world
	place := w.PlaceOf(target.X, target.Y)
	kinds := []byte{FactAttack}
	wt.Attacks++
	if killed {
		kinds = append(kinds, FactKill)
		wt.Kills++
	}
	for _, k := range kinds {
		ws := wt.observe(Fact{Tick: wt.now(), Kind: k, Actor: attacker.ID, Target: target.ID, Place: place}, target.X, target.Y)
		ev := eventLine{T: "event", Tick: w.Tick, Kind: FactKindName(k),
			Actor: PersonName(attacker.ID), Target: PersonName(target.ID),
			X: target.X, Y: target.Y, Place: PlaceName(place), Witnesses: names(ws)}
		if k == FactKill && looted != ItemNone {
			ev.Item = ItemName(looted)
			ev.ItemID = wt.itemID[attacker.ItemTag]
		}
		wt.emit(ev)
	}
	if looted != ItemNone && attacker.ItemTag != 0 {
		wt.emit(factLine{T: "fact", Tick: w.Tick, Rel: "got", S: PersonName(attacker.ID), O: PersonName(target.ID), Item: wt.itemID[attacker.ItemTag], Via: "loot"})
	}
}

// trade queues a completed bilateral trade (items already swapped).
func (wt *Witness) trade(a, b *NPC) {
	if wt == nil {
		return
	}
	if a.ID > b.ID {
		a, b = b, a
	}
	wt.trades = append(wt.trades, tradeEvent{a: a, b: b, itemA: b.Item, itemB: a.Item})
}

// flushTrades emits the tick's trades in person-ID order (resolveTrades
// walks a map, so its own order is not stable).
func (wt *Witness) flushTrades() {
	if wt == nil || len(wt.trades) == 0 {
		return
	}
	w := wt.world
	sort.Slice(wt.trades, func(i, j int) bool { return wt.trades[i].a.ID < wt.trades[j].a.ID })
	for _, t := range wt.trades {
		a, b := t.a, t.b
		wt.Trades++
		place := w.PlaceOf(a.X, a.Y)
		ws := wt.observe(Fact{Tick: wt.now(), Kind: FactTrade, Actor: a.ID, Target: b.ID, Item: t.itemA, Place: place}, a.X, a.Y)
		wt.emit(eventLine{T: "event", Tick: w.Tick, Kind: "trade",
			Actor: PersonName(a.ID), Target: PersonName(b.ID),
			Item: ItemName(t.itemA), Item2: ItemName(t.itemB),
			X: a.X, Y: a.Y, Place: PlaceName(place), Witnesses: names(ws)})
		// after the swap, b holds what a gave and a holds what b gave
		if b.ItemTag != 0 {
			wt.emit(factLine{T: "fact", Tick: w.Tick, Rel: "got", S: PersonName(b.ID), O: PersonName(a.ID), Item: wt.itemID[b.ItemTag], Via: "trade"})
		}
		if a.ItemTag != 0 {
			wt.emit(factLine{T: "fact", Tick: w.Tick, Rel: "got", S: PersonName(a.ID), O: PersonName(b.ID), Item: wt.itemID[a.ItemTag], Via: "trade"})
		}
	}
	wt.trades = wt.trades[:0]
}

// death records that a person died (called before the body is removed).
func (wt *Witness) death(npc *NPC, dropped bool) {
	if wt == nil {
		return
	}
	w := wt.world
	if p := wt.persons[npc.ID]; p != nil {
		p.died = w.Tick
	}
	place := PlaceName(w.PlaceOf(npc.X, npc.Y))
	wt.emit(struct {
		T     string `json:"t"`
		Tick  int    `json:"tick"`
		Name  string `json:"name"`
		Place string `json:"place"`
		Item  string `json:"item,omitempty"`
	}{"death", w.Tick, PersonName(npc.ID), place, ItemName(npc.Item)})
	if npc.ItemTag != 0 && npc.Item != ItemNone {
		if dropped {
			// the item is a nameless tile from here on
			wt.emit(factLine{T: "fact", Tick: w.Tick, Rel: "lay", S: wt.itemID[npc.ItemTag], O: place, Via: "dropped"})
		}
	}
}

// Rebrain records a brain replacement; use it as GA.OnReplace. It is called
// before the GA resets the NPC, so a tagged item it holds is reported lost.
func (wt *Witness) Rebrain(npc *NPC) {
	if wt == nil {
		return
	}
	w := wt.world
	if p := wt.persons[npc.ID]; p != nil {
		p.swaps = append(p.swaps, w.Tick)
	}
	lost := ""
	if npc.ItemTag != 0 {
		lost = wt.itemID[npc.ItemTag]
	}
	wt.emit(struct {
		T     string `json:"t"`
		Tick  int    `json:"tick"`
		Name  string `json:"name"`
		Swaps int    `json:"swaps"`
		Lost  string `json:"lost,omitempty"`
	}{"rebrain", w.Tick, PersonName(npc.ID), npc.BrainSwaps + 1, lost})
}

// endTick asks the witnesses of old thefts whether they still remember.
func (wt *Witness) endTick() {
	if wt == nil {
		return
	}
	w := wt.world
	for i := range wt.Recall {
		rs := &wt.Recall[i]
		for rs.cursor < len(wt.Thefts) && wt.Thefts[rs.cursor].Tick+rs.Delay <= wt.now() {
			th := wt.Thefts[rs.cursor]
			rs.cursor++
			rs.Due++
			if len(th.Witnesses) == 0 {
				continue
			}
			rs.DueWitness++
			alive, remembers := false, false
			for _, id := range th.Witnesses {
				npc := w.npcByID[id]
				if npc == nil || !npc.Alive() {
					continue
				}
				alive = true
				if npc.Mem.Recalls(FactTheft, th.Thief, th.Victim, th.Tick) {
					remembers = true
				}
			}
			if alive {
				rs.AliveAny++
			}
			if remembers {
				rs.Remembered++
			}
		}
	}
}

// Survival returns, for each window [T, T+span] with T = 0, span, 2*span, ...
// the persons alive at T that are still alive at T+span.
func (wt *Witness) Survival(span int) []SurvivalStat {
	var out []SurvivalStat
	end := wt.world.Tick
	for from := 0; from+span <= end; from += span {
		st := SurvivalStat{From: from, To: from + span}
		for _, id := range wt.ids {
			p := wt.persons[id]
			if p.born > from || (p.died >= 0 && p.died < from) {
				continue
			}
			st.Alive++
			if p.died >= 0 && p.died < st.To {
				continue
			}
			st.Survived++
			same := true
			for _, t := range p.swaps {
				if t >= from && t < st.To {
					same = false
				}
			}
			if same {
				st.SameBrain++
			}
		}
		out = append(out, st)
	}
	return out
}

// Summary is the last line of a chronicle.
type Summary struct {
	T              string         `json:"t"` // "summary"
	Ticks          int            `json:"ticks"`
	Sight          int            `json:"sight"`
	Persons        int            `json:"persons"` // persons that ever lived
	Alive          int            `json:"alive"`
	Thefts         int            `json:"thefts"`
	TheftsItem     int            `json:"thefts_item"`
	TheftsGold     int            `json:"thefts_gold"`
	TheftsWitness  int            `json:"thefts_witnessed"`
	Attacks        int            `json:"attacks"`
	AttacksWitness int            `json:"attacks_witnessed"`
	Kills          int            `json:"kills"`
	KillsWitness   int            `json:"kills_witnessed"`
	Trades         int            `json:"trades"`
	TradesWitness  int            `json:"trades_witnessed"`
	Recall         []RecallStat   `json:"recall"`
	Survival       []SurvivalStat `json:"survival"`
}

// Summarize computes the run statistics.
func (wt *Witness) Summarize() Summary {
	s := Summary{
		T: "summary", Ticks: wt.world.Tick, Sight: wt.Sight,
		Persons: len(wt.ids), Alive: len(wt.world.NPCs),
		Thefts: len(wt.Thefts), TheftsWitness: wt.Witnessed[FactTheft][1],
		Attacks: wt.Attacks, AttacksWitness: wt.Witnessed[FactAttack][1],
		Kills: wt.Kills, KillsWitness: wt.Witnessed[FactKill][1],
		Trades: wt.Trades, TradesWitness: wt.Witnessed[FactTrade][1],
		Recall:   wt.Recall,
		Survival: wt.Survival(1000),
	}
	for _, th := range wt.Thefts {
		if th.Gold > 0 {
			s.TheftsGold++
		} else {
			s.TheftsItem++
		}
	}
	return s
}

type memFact struct {
	First  int    `json:"first"`
	Tick   int    `json:"tick"`
	Count  int    `json:"count"`
	Kind   string `json:"kind"`
	Actor  string `json:"actor"`
	Target string `json:"target"`
	Item   string `json:"item,omitempty"`
	Place  string `json:"place"`
	Laps   int    `json:"laps,omitempty"`
}

// Finish writes each living person's memory, the has() facts for stolen
// items still held, and the summary. Call once after the last tick.
func (wt *Witness) Finish() Summary {
	w := wt.world
	wt.Quiet = false
	for _, npc := range w.NPCs {
		facts := []memFact{}
		for _, f := range npc.Mem.List() {
			mf := memFact{First: f.First, Tick: f.Tick, Count: f.Count, Kind: FactKindName(f.Kind),
				Actor: PersonName(f.Actor), Target: PersonName(f.Target), Place: PlaceName(f.Place), Laps: f.Laps}
			if f.Item != ItemNone {
				mf.Item = ItemName(f.Item)
			}
			facts = append(facts, mf)
		}
		wt.emit(struct {
			T          string    `json:"t"`
			Tick       int       `json:"tick"`
			ID         uint16    `json:"id"`
			Name       string    `json:"name"`
			BrainSwaps int       `json:"brain_swaps"`
			Place      string    `json:"place"`
			Item       string    `json:"item,omitempty"`
			Facts      []memFact `json:"facts"`
		}{"memory", w.Tick, npc.ID, PersonName(npc.ID), npc.BrainSwaps,
			PlaceName(w.PlaceOf(npc.X, npc.Y)), ItemName(npc.Item), facts})
	}
	for _, npc := range w.NPCs {
		if npc.ItemTag != 0 && npc.Item != ItemNone {
			wt.emit(factLine{T: "fact", Tick: w.Tick, Rel: "has", S: PersonName(npc.ID), O: wt.itemID[npc.ItemTag]})
		}
	}
	s := wt.Summarize()
	wt.emit(s)
	return s
}

// ThiefGenome: if the nearest NPC is adjacent, steal from it; otherwise walk
// toward it. Same shape as the fighter archetype.
//
//	0: r0@ 7, push 2, <, jnz +5   (near dist < 2 → 11)
//	6: act.move 6 (toward NPC), act.eat, halt
//	11: act.steal, act.move 5 (toward food), act.eat, halt
var ThiefGenome = []byte{
	0x8A, 0x07, 0x22, 0x0C, 0x88, 0x05,
	0x93, 0x06, 0x96, 0x00, 0xF0,
	0x9C, 0x00, 0x93, 0x05, 0x96, 0x00, 0xF0,
}
