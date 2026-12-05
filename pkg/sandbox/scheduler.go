package sandbox

import (
	"io"

	"github.com/psilLang/psil/pkg/micro"
)

// DayCycle is the number of ticks in one day cycle.
const DayCycle = 256

// forgeRecipes maps input item → crafted output item.
var forgeRecipes = map[byte]byte{
	ItemTool:   ItemCompass,
	ItemWeapon: ItemShield,
}

// Scheduler runs the sandbox tick loop.
type Scheduler struct {
	World  *World
	Gas    int // gas limit per NPC brain execution
	Output io.Writer

	vm           *micro.VM        // reusable VM instance
	tradeIntents map[uint16]uint16 // NPC ID -> target NPC ID
	TradeCount     int               // total bilateral trades completed
	TeachCount     int               // total successful teach events
	AttackCount    int               // total attack actions executed
	HealCount      int               // total heal actions executed
	HarvestCount   int               // total harvest actions executed
	TerraformCount int               // total terraform actions executed
	KillCount      int               // total NPCs killed by attacks
	TheftCount     int               // total thefts (only with Theft)

	Theft bool     // enable ActionSteal / act.steal
	Wit   *Witness // optional observer: memory, witnesses, chronicle (nil = off)
	Loop  *Loop    // optional time loop (nil = off); here it only records actions
	Temper *Temper // optional temperaments (nil = off): habit traces and reflexes of persons with a Habit
	Threat *Threat       // optional recurring event (nil = off), see threat.go
	Forage *ForageConfig // optional foragers (nil = off): controllers of persons with a Forager, see forage.go
}

// NewScheduler creates a scheduler for the given world.
func NewScheduler(w *World, gas int, output io.Writer) *Scheduler {
	return &Scheduler{
		World:        w,
		Gas:          gas,
		Output:       output,
		vm:           micro.New(),
		tradeIntents: make(map[uint16]uint16),
	}
}

// Tick runs one simulation step.
func (s *Scheduler) Tick() {
	w := s.World
	s.Wit.census()

	for _, npc := range w.NPCs {
		if !npc.Alive() {
			continue
		}

		// 1. Sense: fill Ring0
		if npc.Habit != nil && s.Temper != nil {
			s.Temper.observe(s, npc)
		}
		s.sense(npc)

		// 2. Think: run genome
		s.think(npc)
		if npc.DejaVu != 0 {
			s.Loop.sawDejaVu(npc)
			npc.DejaVu = 0 // it was readable for one think
		}

		// 3. Act: read Ring1, apply to world
		s.act(npc)

		// 4. Auto-actions: eat food (extended radius), auto-craft on forge
		s.autoActions(npc)

		// 4b. Apply and decay modifiers
		applyModifiers(npc)
		decayModifiers(npc)

		// 5. Decay
		npc.Energy--
		if npc.Energy <= 0 {
			npc.Health -= 5
			npc.Energy = 0
		}
		npc.Age++
		npc.Hunger++

		// Natural death: max age reached
		if npc.Age >= MaxAge {
			npc.Health = 0
		}

		// 5b. Stress events
		if npc.Energy < 50 {
			npc.Stress += 5 // starvation stress
		}
		if npc.Energy > 150 {
			npc.Stress-- // resting decay
		}
		if npc.Stress > 100 {
			npc.Stress = 100
		}
		if npc.Stress < 0 {
			npc.Stress = 0
		}
	}

	// Remove dead NPCs (drop items back to world)
	alive := w.NPCs[:0]
	for _, npc := range w.NPCs {
		if npc.Alive() {
			alive = append(alive, npc)
		} else {
			// Determine underlying tile to preserve (forge)
			baseTile := byte(TileEmpty)
			if w.TileAt(npc.X, npc.Y).Type() == TileForge {
				baseTile = TileForge
			}
			if w.TileAt(npc.X, npc.Y).Type() == TileNest { // a nest outlives who dies on it; its item is lost
				baseTile, npc.Item = TileNest, ItemNone
			}
			// Drop held item as a tile (only standard items get dropped)
			s.Wit.death(npc, npc.Item >= ItemTool && npc.Item <= ItemTreasure && baseTile != TileForge)
			if npc.Item >= ItemTool && npc.Item <= ItemTreasure && baseTile != TileForge {
				tileType := byte(TileTool) + npc.Item - ItemTool
				w.SetTile(npc.X, npc.Y, MakeTile(tileType))
			} else {
				w.SetTile(npc.X, npc.Y, MakeTile(baseTile))
			}
			w.ClearOcc(npc.X, npc.Y)
			delete(w.npcByID, npc.ID)
		}
	}
	w.NPCs = alive

	// 5. Resolve bilateral trades
	s.resolveTrades()
	s.Wit.flushTrades()

	// 6. Respawn food and items
	w.RespawnFood()
	w.RespawnItems()

	// 6a. Food rate decay (forces transition to farming)
	if w.Tick > 0 && w.Tick%100 == 0 && w.FoodRate > 0.02 {
		w.FoodRate *= 0.999
		if w.FoodRate < 0.02 {
			w.FoodRate = 0.02 // floor: some natural food always spawns
		}
	}

	// 6b. Decay poison tiles and trigger periodic blights
	w.DecayPoison()
	if w.Tick > 0 && w.Tick%1024 == 0 {
		w.Blight()
	}

	w.ageFood()

	// 6c. Decay tile cooldowns
	for i := range w.Cooldowns {
		if w.Cooldowns[i] > 0 {
			w.Cooldowns[i]--
		}
	}

	// 7. Score fitness (stress penalty, crafting bonus, teaching bonus)
	for _, npc := range w.NPCs {
		npc.Fitness = npc.Age + npc.FoodEaten*10 + npc.Health + npc.Gold*20 + npc.CraftCount*30 + npc.TeachCount*15 - npc.Stress/5
	}

	s.Wit.endTick()
	w.Tick++
}

// sense fills Ring0 slots from world state.
func (s *Scheduler) sense(npc *NPC) {
	vm := s.vm
	w := s.World

	// Compute NPC-related sensors once (avoids duplicate scans)
	nearNPCDist, nearNPCID, nearNPCDir := w.NearestNPCFull(npc.X, npc.Y, npc.ID)

	vm.MemWrite(Ring0Self, int16(npc.ID))
	vm.MemWrite(Ring0Health, int16(npc.Health))
	vm.MemWrite(Ring0Energy, int16(npc.Energy))
	vm.MemWrite(Ring0Hunger, int16(npc.Hunger))
	vm.MemWrite(Ring0Fear, int16(nearNPCDist))
	vm.MemWrite(Ring0Food, int16(w.NearestFood(npc.X, npc.Y)))
	vm.MemWrite(Ring0Danger, int16(w.NearestPoison(npc.X, npc.Y)))
	vm.MemWrite(Ring0Near, int16(nearNPCDist))
	vm.MemWrite(Ring0X, int16(npc.X))
	vm.MemWrite(Ring0Y, int16(npc.Y))
	vm.MemWrite(Ring0Day, int16(w.Tick%DayCycle))
	vm.MemWrite(Ring0NearID, int16(nearNPCID))
	vm.MemWrite(Ring0FoodDir, int16(w.NearestFoodDir(npc.X, npc.Y)))

	// Extended Ring0 slots
	vm.MemWrite(Ring0MyGold, int16(npc.Gold))
	vm.MemWrite(Ring0MyItem, int16(npc.Item))
	dist, _ := w.NearestItem(npc.X, npc.Y)
	vm.MemWrite(Ring0NearItem, int16(dist))
	vm.MemWrite(Ring0NearTrust, int16(npc.DejaVu)) // 0 unless Witness.DejaVu (time loop)
	vm.MemWrite(Ring0NearDir, int16(nearNPCDir))
	vm.MemWrite(Ring0ItemDir, int16(w.NearestItemDir(npc.X, npc.Y)))
	vm.MemWrite(Ring0Rng, int16(npc.Rand()))
	vm.MemWrite(Ring0Stress, int16(npc.Stress))

	// Check if standing on forge
	onForge := int16(0)
	if w.TileAt(npc.X, npc.Y).Type() == TileForge {
		onForge = 1
	}
	vm.MemWrite(Ring0OnForge, onForge)

	// Phase 3 sensors
	vm.MemWrite(Ring0MyAge, int16(MaxAge-npc.Age))
	vm.MemWrite(Ring0Taught, int16(npc.Taught))

	// Biome sensor
	if w.Biomes && w.BiomeGrid != nil {
		vm.MemWrite(Ring0Biome, int16(w.BiomeGrid[w.idx(npc.X, npc.Y)]))
	} else {
		vm.MemWrite(Ring0Biome, 0)
	}

	// Tile type under NPC
	vm.MemWrite(Ring0TileType, int16(w.TileAt(npc.X, npc.Y).Type()))

	// Genetic similarity to nearest NPC (0-100)
	similarity := int16(0)
	if nearNPCID != 0 {
		nearNPC := w.NPCByID(nearNPCID)
		if nearNPC != nil {
			similarity = int16(GenomeSimilarity(npc.Genome, nearNPC.Genome))
		}
	}
	vm.MemWrite(Ring0Similarity, similarity)

	// Tile type ahead (in last move direction or north)
	vm.MemWrite(Ring0TileAhead, int16(w.TileAhead(npc.X, npc.Y, npc.LastDir)))

	// Cooldown on current tile
	idx := w.idx(npc.X, npc.Y)
	if idx < len(w.Cooldowns) {
		vm.MemWrite(Ring0Cooldown, int16(w.Cooldowns[idx]))
	} else {
		vm.MemWrite(Ring0Cooldown, 0)
	}

	// Effective gas: base + modifier bonus with diminishing returns
	gasBonus := 0
	add := npc.ModSum(ModGas)
	for add > 0 {
		if add >= 50 {
			gasBonus += 50
			add -= 50
			add /= 2 // diminishing returns
		} else {
			gasBonus += add
			add = 0
		}
	}
	effectiveGas := s.Gas + gasBonus
	if effectiveGas > 500 {
		effectiveGas = 500
	}
	vm.MemWrite(Ring0MyGas, int16(effectiveGas))

	if s.Temper != nil && s.Temper.Cfg.Reward {
		surprise, familiar := 0, 0
		if npc.Habit != nil {
			surprise, familiar = npc.Habit.Surprise, npc.Habit.Familiarity
		}
		vm.MemWrite(Ring0Surprise, int16(surprise))
		vm.MemWrite(Ring0Familiar, int16(familiar))
	}
}

// think runs the NPC's genome on the VM.
func (s *Scheduler) think(npc *NPC) {
	vm := s.vm
	vm.Reset()

	// Compute effective gas with modifier bonus and diminishing returns
	gasBonus := 0
	add := npc.ModSum(ModGas)
	for add > 0 {
		if add >= 50 {
			gasBonus += 50
			add -= 50
			add /= 2
		} else {
			gasBonus += add
			add = 0
		}
	}
	effectiveGas := s.Gas + gasBonus
	if effectiveGas > 500 {
		effectiveGas = 500
	}
	vm.MaxGas = effectiveGas
	vm.Gas = effectiveGas
	vm.Output = s.Output
	vm.StealOp = s.Theft

	// Clear Ring1 slots
	vm.MemWrite(64+Ring1Move, 0)
	vm.MemWrite(64+Ring1Action, 0)
	vm.MemWrite(64+Ring1Target, 0)
	vm.MemWrite(64+Ring1Emotion, 0)

	// Load genome and run as coroutine
	vm.Load(npc.Genome)
	for {
		vm.Run() // ignores error (gas exhaustion is normal)
		if !vm.Yielded {
			break // halted, error, or gas exhaustion
		}
		// Yield: execute Ring1 actions, refresh sensors, resume
		s.act(npc)
		s.sense(npc)
		vm.MemWrite(64+Ring1Move, 0)
		vm.MemWrite(64+Ring1Action, 0)
		vm.MemWrite(64+Ring1Target, 0)
		vm.MemWrite(64+Ring1Emotion, 0)
		vm.Yielded = false
		if vm.Gas <= 0 {
			break
		}
	}
}

// act reads Ring1 outputs and applies movement/action.
func (s *Scheduler) act(npc *NPC) {
	vm := s.vm
	w := s.World

	// Read Ring1 outputs
	moveDir := int(vm.MemRead(64 + Ring1Move))
	action := int(vm.MemRead(64 + Ring1Action))

	// Stress output override: if stress > 30, (stress-30)% chance of random action
	if npc.Stress > 30 {
		roll := int(npc.Rand()) // 0-31
		threshold := (npc.Stress - 30) * 31 / 100
		if roll < threshold {
			moveDir = int(npc.Rand()%4) + 1 // random direction 1-4
			action = int(npc.Rand() % 3)     // random action 0-2 (idle/eat/attack)
		}
	}

	if npc.Habit != nil && s.Temper != nil {
		moveDir = s.Temper.reflex(w, npc, moveDir)
		npc.Habit.did(action)
	}

	if npc.Fg != nil && s.Forage != nil {
		moveDir, action = s.forage(npc, moveDir, action)
	}

	s.Loop.acted(npc, moveDir, action, vm.MemRead(64+Ring1Target))

	// Apply movement
	if moveDir >= DirNorth && moveDir <= DirWest {
		npc.LastDir = byte(moveDir)
	}
	nx, ny := npc.X, npc.Y
	switch moveDir {
	case DirNorth:
		ny--
	case DirEast:
		nx++
	case DirSouth:
		ny++
	case DirWest:
		nx--
	}

	if w.InBounds(nx, ny) {
		dest := w.TileAt(nx, ny)
		blocked := dest.Type() == TileWall || w.OccAt(nx, ny) != 0
		// River tiles block movement (biome-aware)
		if !blocked && w.Biomes && w.BiomeGrid != nil {
			b := w.BiomeGrid[w.idx(nx, ny)]
			if !BiomeTable[b].Passable {
				blocked = true
			}
		}
		if !blocked {
			// Clear old occupancy
			w.ClearOcc(npc.X, npc.Y)
			if npc.Fg != nil && (nx != npc.X || ny != npc.Y) {
				npc.Fg.Steps++
			}
			npc.X = nx
			npc.Y = ny
			w.SetOcc(npc.X, npc.Y, npc.ID)
		}
	}

	// Swamp hazard: 5% chance per tick of -5 health, +3 stress
	if w.Biomes && w.BiomeGrid != nil && w.BiomeGrid[w.idx(npc.X, npc.Y)] == BiomeSwamp {
		if w.Rng.Intn(20) == 0 {
			npc.Health -= 5
			npc.Stress += 3
			if npc.Stress > 100 {
				npc.Stress = 100
			}
		}
	}

	// Handle poison tile
	destType := w.TileAt(npc.X, npc.Y).Type()
	if destType == TilePoison {
		npc.Health -= 15
		npc.Stress += 10
		if npc.Stress > 100 {
			npc.Stress = 100
		}
		w.SetTile(npc.X, npc.Y, MakeTile(TileEmpty)) // consumed on contact
		delete(w.PoisonTTL, w.idx(npc.X, npc.Y))
	}

	// Pick up item if NPC walked onto an item tile
	destType = w.TileAt(npc.X, npc.Y).Type()
	if destType == TileCrystal {
		// Crystal: consumed on pickup, grants permanent gas modifier
		npc.AddMod(Modifier{Kind: ModGas, Mag: 50, Duration: -1, Source: ItemCrystal})
		w.SetTile(npc.X, npc.Y, MakeTile(TileEmpty))
	} else if destType >= TileTool && destType <= TileTreasure && npc.Item == ItemNone {
		npc.Item = destType - TileTool + ItemTool // map tile type to item type
		grantItemModifier(npc, npc.Item)
		w.SetTile(npc.X, npc.Y, MakeTile(TileEmpty))
	}

	// Apply action
	switch action {
	case ActionEat:
		// Eat food at current position or adjacent
		if s.tryEat(npc, npc.X, npc.Y) {
			return
		}
		// Try adjacent tiles
		for _, d := range [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			if s.tryEat(npc, npc.X+d[0], npc.Y+d[1]) {
				return
			}
		}
	case ActionAttack:
		targetID := uint16(vm.MemRead(64 + Ring1Target))
		if other := w.npcByID[targetID]; other != nil && other.Alive() {
			d := abs(other.X-npc.X) + abs(other.Y-npc.Y)
			if d <= 1 && npc.Energy >= 10 {
				dmg := 5 + npc.ModSum(ModAttack) - other.ModSum(ModDefense)
				if dmg < 1 {
					dmg = 1
				}
				other.Health -= dmg
				npc.Energy -= 10
				s.AttackCount++
				other.Stress += 15
				if other.Stress > 100 {
					other.Stress = 100
				}
				// Steal item if target dies
				if !other.Alive() {
					s.KillCount++
				}
				looted := byte(ItemNone)
				if !other.Alive() && other.Item != ItemNone && npc.Item == ItemNone {
					npc.Item = other.Item
					grantItemModifier(npc, npc.Item)
					other.Item = ItemNone
					npc.ItemTag, other.ItemTag = other.ItemTag, 0
					looted = npc.Item
				}
				s.Wit.attack(npc, other, !other.Alive(), looted)
			}
		}
	case ActionShare:
		targetID := uint16(vm.MemRead(64 + Ring1Target))
		if other := w.npcByID[targetID]; other != nil && other.Alive() {
			d := abs(other.X-npc.X) + abs(other.Y-npc.Y)
			if d <= 1 && npc.Energy > 20 {
				npc.Energy -= 10
				other.Energy += 10
			}
		}
	case ActionTrade:
		targetID := uint16(vm.MemRead(64 + Ring1Target))
		if npc.Item != ItemNone {
			s.tradeIntents[npc.ID] = targetID
		}
	case ActionCraft:
		// Craft anywhere: free on forge, costs 20 energy off forge
		if npc.Item != ItemNone {
			if output, ok := forgeRecipes[npc.Item]; ok {
				onForge := w.TileAt(npc.X, npc.Y).Type() == TileForge
				if onForge || npc.Energy >= 20 {
					if !onForge {
						npc.Energy -= 20
					}
					removeItemModifier(npc, npc.Item)
					npc.Item = output
					grantItemModifier(npc, npc.Item)
					npc.Fitness += 50
					npc.CraftCount++
				}
			}
		}
	case ActionTeach:
		targetID := uint16(vm.MemRead(64 + Ring1Target))
		if other := w.npcByID[targetID]; other != nil && other.Alive() {
			d := abs(other.X-npc.X) + abs(other.Y-npc.Y)
			if d <= 1 && npc.Energy >= 10 {
				s.memeticTransfer(npc, other)
				npc.Energy -= 10
			}
		}
	case ActionHeal:
		targetID := uint16(vm.MemRead(64 + Ring1Target))
		if other := w.npcByID[targetID]; other != nil && other.Alive() {
			d := abs(other.X-npc.X) + abs(other.Y-npc.Y)
			if d <= 1 && npc.Energy >= 8 {
				heal := 5 + npc.ModSum(ModForage) // tool bonus
				other.Health += heal
				if other.Health > 100 {
					other.Health = 100
				}
				npc.Energy -= 8
				s.HealCount++
				// Healing relieves stress for both
				npc.Stress -= 3
				if npc.Stress < 0 {
					npc.Stress = 0
				}
				other.Stress -= 5
				if other.Stress < 0 {
					other.Stress = 0
				}
			}
		}
	case ActionSteal:
		if !s.Theft {
			break
		}
		targetID := uint16(vm.MemRead(64 + Ring1Target))
		if other := w.npcByID[targetID]; other != nil && other != npc && other.Alive() {
			d := abs(other.X-npc.X) + abs(other.Y-npc.Y)
			if d <= 1 && npc.Energy >= StealCost {
				s.steal(npc, other)
			}
		}
	case ActionHarvest:
		s.harvest(npc)
	case ActionTerraform:
		s.terraform(npc)
	}
}

// resolveTrades matches bilateral trade intents and swaps items.
func (s *Scheduler) resolveTrades() {
	for idA, targetA := range s.tradeIntents {
		targetB, ok := s.tradeIntents[targetA]
		if !ok || targetB != idA {
			continue // not bilateral
		}
		npcA := s.World.npcByID[idA]
		npcB := s.World.npcByID[targetA]
		if npcA == nil || npcB == nil {
			continue
		}
		if abs(npcA.X-npcB.X)+abs(npcA.Y-npcB.Y) > 1 {
			continue // must be adjacent
		}
		// Remove old item modifiers, swap items, grant new modifiers
		removeItemModifier(npcA, npcA.Item)
		removeItemModifier(npcB, npcB.Item)
		npcA.Item, npcB.Item = npcB.Item, npcA.Item
		npcA.ItemTag, npcB.ItemTag = npcB.ItemTag, npcA.ItemTag
		grantItemModifier(npcA, npcA.Item)
		grantItemModifier(npcB, npcB.Item)
		// Scarcity-based gold transfer: value difference flows as gold, plus base reward
		valA := s.World.MarketValue(npcA.Item) // A now holds what B had
		valB := s.World.MarketValue(npcB.Item) // B now holds what A had
		baseGold := 3
		diff := (valA - valB) / 2
		npcA.Gold += baseGold - diff
		npcB.Gold += baseGold + diff
		if npcA.Gold < 0 {
			npcA.Gold = 0
		}
		if npcB.Gold < 0 {
			npcB.Gold = 0
		}
		// Trading relieves stress
		npcA.Stress -= 5
		if npcA.Stress < 0 {
			npcA.Stress = 0
		}
		npcB.Stress -= 5
		if npcB.Stress < 0 {
			npcB.Stress = 0
		}
		s.TradeCount++
		s.Wit.trade(npcA, npcB)
		delete(s.tradeIntents, idA)
		delete(s.tradeIntents, targetA)
	}
	// Clear remaining intents
	for k := range s.tradeIntents {
		delete(s.tradeIntents, k)
	}
}

// Theft tuning.
const (
	StealCost = 5 // energy the thief spends
	StealGold = 5 // max gold taken when no item can be taken
)

// steal takes the victim's item if the thief's hands are free, otherwise up
// to StealGold of its gold. Nothing to take = nothing happens. No RNG.
func (s *Scheduler) steal(thief, victim *NPC) {
	item, gold := byte(ItemNone), 0
	if victim.Item != ItemNone && thief.Item == ItemNone {
		item = victim.Item
		removeItemModifier(victim, item)
		victim.Item = ItemNone
		thief.Item = item
		grantItemModifier(thief, item)
		thief.ItemTag, victim.ItemTag = victim.ItemTag, 0
	} else if victim.Gold > 0 {
		gold = victim.Gold
		if gold > StealGold {
			gold = StealGold
		}
		victim.Gold -= gold
		thief.Gold += gold
		item = ItemGold
	} else {
		return
	}
	thief.Energy -= StealCost
	victim.Stress += 10
	if victim.Stress > 100 {
		victim.Stress = 100
	}
	s.TheftCount++
	s.Wit.theft(thief, victim, item, gold)
}

// findNPC returns the NPC with the given ID, or nil.
func (s *Scheduler) findNPC(id uint16) *NPC {
	return s.World.npcByID[id]
}

// memeticTransfer copies a genome fragment from teacher to student.
func (s *Scheduler) memeticTransfer(teacher, student *NPC) {
	// Pick instruction-aligned fragment from teacher (4 bytes)
	points := OpcodeAlignedPoints(teacher.Genome)
	if len(points) < 2 {
		return
	}
	srcIdx := s.World.Rng.Intn(len(points) - 1)
	srcStart := points[srcIdx]
	srcEnd := srcStart + 4
	if srcEnd > len(teacher.Genome) {
		srcEnd = len(teacher.Genome)
	}
	fragment := teacher.Genome[srcStart:srcEnd]

	// Success probability: teacher.Fitness / (teacher.Fitness + student.Fitness + 1)
	prob := float64(teacher.Fitness+1) / float64(teacher.Fitness+student.Fitness+2)
	if s.World.Rng.Float64() > prob {
		return // student resisted
	}

	// Pick random instruction-aligned insertion point in student genome
	studPoints := OpcodeAlignedPoints(student.Genome)
	if len(studPoints) < 2 {
		return
	}
	dstIdx := s.World.Rng.Intn(len(studPoints) - 1)
	dstStart := studPoints[dstIdx]

	// Overwrite (not insert — keeps genome size stable)
	g := make([]byte, len(student.Genome))
	copy(g, student.Genome)
	for i, b := range fragment {
		pos := dstStart + i
		if pos < len(g) {
			g[pos] = b
		}
	}
	student.Genome = g
	student.Taught++

	// Teaching rewards fitness and relieves stress
	teacher.Fitness += 10
	teacher.TeachCount++
	teacher.Stress -= 3
	if teacher.Stress < 0 {
		teacher.Stress = 0
	}
	s.TeachCount++
}

// autoActions makes NPC passively eat food (extended radius with ModForage)
// and auto-craft on forge tiles.
func (s *Scheduler) autoActions(npc *NPC) {
	w := s.World

	// Auto-eat with foraging radius: 1 + ModForage bonus
	if npc.Energy < 200 {
		radius := 1 + npc.ModSum(ModForage)
		if radius > 5 {
			radius = 5 // cap to prevent excessive scanning
		}
		ate := false
		for dy := -radius; dy <= radius && !ate; dy++ {
			for dx := -radius; dx <= radius && !ate; dx++ {
				if abs(dx)+abs(dy) > radius {
					continue // Manhattan distance check
				}
				if s.tryEat(npc, npc.X+dx, npc.Y+dy) {
					ate = true
				}
			}
		}
	}

	// Auto-craft on forge: if on forge tile with a craftable item, craft for free
	if w.TileAt(npc.X, npc.Y).Type() == TileForge && npc.Item != ItemNone {
		if output, ok := forgeRecipes[npc.Item]; ok {
			removeItemModifier(npc, npc.Item)
			npc.Item = output
			grantItemModifier(npc, npc.Item)
			npc.Fitness += 50
			npc.CraftCount++
		}
	}
}

func (s *Scheduler) tryEat(npc *NPC, x, y int) bool {
	w := s.World
	if !w.InBounds(x, y) {
		return false
	}
	t := w.TileAt(x, y)
	if t.Type() == TileFood {
		w.SetTile(x, y, MakeTile(TileEmpty))
		npc.Energy += 30
		if npc.Energy > 200 {
			npc.Energy = 200
		}
		npc.Health += 5
		if npc.Health > 100 {
			npc.Health = 100
		}
		npc.FoodEaten++
		if npc.Fg != nil {
			npc.Fg.Ate++
			npc.Fg.ateNow = true
		}
		npc.Hunger = 0
		// Eating relieves stress
		npc.Stress -= 2
		if npc.Stress < 0 {
			npc.Stress = 0
		}
		return true
	}
	return false
}

// harvest extracts a resource from the tile the NPC stands on.
// Tile stays but goes on cooldown. Result depends on biome.
func (s *Scheduler) harvest(npc *NPC) {
	w := s.World
	if npc.Energy < 5 {
		return
	}
	idx := w.idx(npc.X, npc.Y)
	if idx >= len(w.Cooldowns) || w.Cooldowns[idx] > 0 {
		return // tile on cooldown
	}

	// Determine biome (default to clearing if biomes disabled)
	biome := byte(BiomeClearing)
	if w.Biomes && w.BiomeGrid != nil {
		biome = w.BiomeGrid[idx]
	}

	npc.Energy -= 5
	s.HarvestCount++
	roll := w.Rng.Intn(100)

	switch biome {
	case BiomeClearing:
		// food, 5 tick cooldown
		npc.Energy += 30
		if npc.Energy > 200 {
			npc.Energy = 200
		}
		npc.FoodEaten++
		w.Cooldowns[idx] = 5
	case BiomeForest:
		// 80% food, 20% tool
		if roll < 80 {
			npc.Energy += 30
			if npc.Energy > 200 {
				npc.Energy = 200
			}
			npc.FoodEaten++
		} else if npc.Item == ItemNone {
			npc.Item = ItemTool
			grantItemModifier(npc, ItemTool)
		}
		w.Cooldowns[idx] = 15
	case BiomeRiver:
		// food (fish), 10 tick cooldown
		npc.Energy += 30
		if npc.Energy > 200 {
			npc.Energy = 200
		}
		npc.FoodEaten++
		w.Cooldowns[idx] = 10
	case BiomeMountain:
		// 70% weapon, 30% crystal
		if npc.Item == ItemNone {
			if roll < 30 {
				npc.Item = ItemCrystal
				npc.AddMod(Modifier{Kind: ModGas, Mag: 50, Duration: -1, Source: ItemCrystal})
			} else {
				npc.Item = ItemWeapon
				grantItemModifier(npc, ItemWeapon)
			}
		}
		w.Cooldowns[idx] = 40
	case BiomeVillage:
		// 50% tool, 50% treasure
		if npc.Item == ItemNone {
			if roll < 50 {
				npc.Item = ItemTool
				grantItemModifier(npc, ItemTool)
			} else {
				npc.Item = ItemTreasure
				grantItemModifier(npc, ItemTreasure)
			}
		}
		w.Cooldowns[idx] = 30
	case BiomeSwamp:
		// 50% food, 50% poison damage
		if roll < 50 {
			npc.Energy += 30
			if npc.Energy > 200 {
				npc.Energy = 200
			}
			npc.FoodEaten++
		} else {
			npc.Health -= 10
			npc.Stress += 5
			if npc.Stress > 100 {
				npc.Stress = 100
			}
		}
		w.Cooldowns[idx] = 20
	default:
		// Non-biome world: just give food from non-empty tiles
		tileType := w.TileAt(npc.X, npc.Y).Type()
		if tileType == TileFood {
			w.SetTile(npc.X, npc.Y, MakeTile(TileEmpty))
			npc.Energy += 30
			if npc.Energy > 200 {
				npc.Energy = 200
			}
			npc.FoodEaten++
		}
		w.Cooldowns[idx] = 10
	}

	// Compass halves cooldown
	if npc.ModSum(ModForage) > 0 && w.Cooldowns[idx] > 1 {
		w.Cooldowns[idx] /= 2
	}
}

// terraform modifies the tile the NPC stands on.
func (s *Scheduler) terraform(npc *NPC) {
	w := s.World
	cost := 30 - npc.ModSum(ModForage)*5 // tool reduces cost
	if cost < 10 {
		cost = 10
	}
	if npc.Energy < cost {
		return
	}

	tileType := w.TileAt(npc.X, npc.Y).Type()
	switch tileType {
	case TileEmpty:
		// Plant food
		w.SetTile(npc.X, npc.Y, MakeTile(TileFood))
		npc.Energy -= cost
		s.TerraformCount++
	case TileFood:
		// Already food — no-op
	case TileForge:
		// Can't terraform forge
	default:
		// Clear any other tile to empty (forest→empty, etc.)
		w.SetTile(npc.X, npc.Y, MakeTile(TileEmpty))
		npc.Energy -= cost
		s.TerraformCount++
	}
}

// applyModifiers applies per-tick effects from active modifiers.
func applyModifiers(npc *NPC) {
	for _, m := range npc.Mods {
		if m.Duration == 0 {
			continue
		}
		switch m.Kind {
		case ModEnergy:
			npc.Energy += int(m.Mag)
			if npc.Energy > 200 {
				npc.Energy = 200
			}
			if npc.Energy < 0 {
				npc.Energy = 0
			}
		case ModHealth:
			npc.Health += int(m.Mag)
			if npc.Health > 100 {
				npc.Health = 100
			}
		case ModStress:
			npc.Stress += int(m.Mag)
			if npc.Stress > 100 {
				npc.Stress = 100
			}
			if npc.Stress < 0 {
				npc.Stress = 0
			}
		}
	}
}

// decayModifiers ticks down durations and clears expired modifiers.
func decayModifiers(npc *NPC) {
	for i := range npc.Mods {
		if npc.Mods[i].Duration > 0 {
			npc.Mods[i].Duration--
			// Duration just hit 0 → expired
		}
		// Duration == -1 means permanent, no decay
	}
}

// grantItemModifier adds the item's modifier to the NPC.
func grantItemModifier(npc *NPC, item byte) {
	if m, ok := ItemModifiers[item]; ok {
		npc.AddMod(m)
	}
}

// removeItemModifier removes modifiers granted by the given item.
func removeItemModifier(npc *NPC, item byte) {
	if _, ok := ItemModifiers[item]; ok {
		npc.RemoveMod(item)
	}
}

// computeGasBonus calculates the gas bonus with diminishing returns.
func computeGasBonus(modSum int) int {
	bonus := 0
	add := modSum
	for add > 0 {
		if add >= 50 {
			bonus += 50
			add -= 50
			add /= 2
		} else {
			bonus += add
			add = 0
		}
	}
	return bonus
}
