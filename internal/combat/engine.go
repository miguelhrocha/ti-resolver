package combat

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
)

const maxRounds = 100

type roller interface {
	Intn(n int) int
}

type ability int

const (
	combatAbility ability = iota
	antiFighterAbility
	spaceCannonAbility
	bombardmentAbility
)

type sideState struct {
	force       Force
	units       map[UnitType]int
	damaged     map[UnitType]int
	shieldsUsed bool
}

func Resolve(battle Battle, rng *rand.Rand) (Result, error) {
	if err := battle.Attacker.Validate(); err != nil {
		return Result{}, err
	}
	if err := battle.Defender.Validate(); err != nil {
		return Result{}, err
	}
	if totalPieces(battle.Attacker) == 0 || totalPieces(battle.Defender) == 0 {
		return Result{}, fmt.Errorf("both sides must contain at least one unit")
	}

	attacker := newSideState(battle.Attacker)
	defender := newSideState(battle.Defender)
	result := Result{}

	resolveSpaceCannonOffense(&result, &attacker, &defender, rng)
	resolveSpaceCombat(&result, &attacker, &defender, rng)
	result.SpaceWinner = winnerForRole(attacker, defender, isShip)
	resolveCapacity(&result, &attacker, &defender, battle)

	// An invasion needs ground forces to land. Winning the space area with a fleet that
	// carries none leaves nothing to commit, so the invasion is skipped rather than
	// resolved as a run of empty phases.
	//
	// Committable means transportable, which is why structures are excluded: the Titans'
	// Hel-Titan is both a structure and a ground force, but its own rules text says it
	// cannot be transported, so it defends the planet it stands on and can never invade.
	// Deriving this from the unit profiles rather than naming Infantry and Mech means a
	// faction that turns some other unit into a transportable ground force is counted
	// without another change here.
	canCommit := countRole(attacker, isCarriedGroundForce) > 0

	if battle.Invade && result.SpaceWinner == battle.Attacker.Name && canCommit {
		resolveInvasion(&result, &attacker, &defender, battle.PlanetaryShield, rng)
	} else {
		reason := "Invasion was not selected."
		switch {
		case battle.Invade && result.Retreated == battle.Attacker.Name:
			reason = "The attacker retreated, so no ground forces can be committed."
		case battle.Invade && result.SpaceWinner != battle.Attacker.Name:
			reason = "The attacker did not win space combat, so invasion cannot begin."
		case battle.Invade && countRole(attacker, isGroundForce) > 0:
			reason = "The attacker's only ground forces are structures, and a structure cannot be transported, so there is nothing to commit."
		case battle.Invade:
			reason = "The attacker has no ground forces left to commit, so there is nothing to invade with."
		}
		result.Phases = append(result.Phases, snapshotPhase("Invasion · skipped", reason, attacker, defender))
	}

	result.AttackerUnits = cloneUnits(attacker.units)
	result.DefenderUnits = cloneUnits(defender.units)
	result.AttackerNames = UnitNames(battle.Attacker)
	result.DefenderNames = UnitNames(battle.Defender)
	result.AttackerLosses = totalDestroyed(result.Phases, func(phase Phase) PhaseSide { return phase.Attacker })
	result.DefenderLosses = totalDestroyed(result.Phases, func(phase Phase) PhaseSide { return phase.Defender })
	result.Notes = notesFor(battle, result)
	return result, nil
}

// totalDestroyed tallies every unit one side lost across the whole activation.
func totalDestroyed(phases []Phase, pick func(Phase) PhaseSide) map[UnitType]int {
	losses := map[UnitType]int{}
	for _, phase := range phases {
		for unit, count := range pick(phase).Damage.Destroyed {
			if count > 0 {
				losses[unit] += count
			}
		}
	}
	return losses
}

func notesFor(battle Battle, result Result) []string {
	notes := []string{
		"Level I unit profiles are used unless that unit's upgrade technology is selected.",
		"Technologies and faction abilities are used at every valid timing window.",
		"Fighters and ground forces ride in the space area and share one pool of capacity, counted from every surviving ship rather than carriers alone. Anything a side can no longer carry once space combat ends is removed. Defending ground forces garrison the planet instead whenever an invasion, a Planetary Shield, or a defending PDS puts one in play, and ground forces on a planet never count against capacity.",
	}
	switch {
	case result.Retreated != "":
		notes = append(notes, result.Retreated+" retreated, so its withdrawn ships are survivors rather than losses.")
	case battle.Attacker.Retreat.Planned() || battle.Defender.Retreat.Planned():
		notes = append(notes, "A retreat was planned but never triggered before combat ended.")
	default:
		notes = append(notes, "No retreats are declared; each retreat timing window is still shown.")
	}
	if len(battle.Attacker.CasualtyOrder) > 0 || len(battle.Defender.CasualtyOrder) > 0 {
		notes = append(notes, "A custom casualty order is in use. Opposing effects that restrict casualties still take precedence.")
	} else {
		notes = append(notes, "Casualties and Sustain Damage are assigned automatically.")
	}
	return notes
}

func resolveSpaceCannonOffense(result *Result, attacker, defender *sideState, rng roller) {
	description := "PDS units fire before space combat. Hits are assigned to ships."
	var attackerDice, defenderDice []Die
	var attackerHits, defenderHits int
	if blocksSpaceCannon(*defender) {
		description = defender.force.Name + "'s Quetzecoatl stops other players from using Space Cannon against its ships."
	} else {
		attackerDice, attackerHits = rollAbility(*attacker, *defender, spaceCannonAbility, 0, rng)
	}
	if blocksSpaceCannon(*attacker) {
		description = attacker.force.Name + "'s Quetzecoatl stops other players from using Space Cannon against its ships."
	} else {
		defenderDice, defenderHits = rollAbility(*defender, *attacker, spaceCannonAbility, 0, rng)
	}

	// Read before any hits land: assigning them is what removes the fighters and ships
	// that decide whether Graviton Laser System changed anything.
	effects := abilityEffects(*attacker, *defender, spaceCannonAbility, attackerDice)
	effects = append(effects, abilityEffects(*defender, *attacker, spaceCannonAbility, defenderDice)...)
	effects = append(effects, gravitonEffect(*attacker, *defender, attackerHits)...)
	effects = append(effects, gravitonEffect(*defender, *attacker, defenderHits)...)

	attackerDamage := applyHits(attacker, defenderHits, hitOptions{
		eligible: isShip, allowSustain: true, allowShields: true,
		sustainBlocked: blocksShipSustain(*defender),
		priority:       gravitonPriority(defender.force),
	})
	defenderDamage := applyHits(defender, attackerHits, hitOptions{
		eligible: isShip, allowSustain: true, allowShields: true,
		sustainBlocked: blocksShipSustain(*attacker),
		priority:       gravitonPriority(attacker.force),
	})

	result.Phases = append(result.Phases, Phase{
		Name:        "Space Cannon Offense",
		Description: description,
		Effects:     effects,
		Attacker:    phaseSide(attackerDice, attackerHits, attackerDamage, *attacker),
		Defender:    phaseSide(defenderDice, defenderHits, defenderDamage, *defender),
	})
}

func resolveSpaceCombat(result *Result, attacker, defender *sideState, rng roller) {
	if countRole(*attacker, isShip) == 0 || countRole(*defender, isShip) == 0 {
		result.Phases = append(result.Phases, snapshotPhase(
			"Space combat · skipped",
			"Both players must have ships remaining for space combat.",
			*attacker, *defender,
		))
		return
	}

	resolveStartOfSpaceCombat(result, attacker, defender, rng)

	if countRole(*attacker, isShip) == 0 || countRole(*defender, isShip) == 0 {
		return
	}

	attackerDice, attackerHits := rollAbility(*attacker, *defender, antiFighterAbility, 0, rng)
	defenderDice, defenderHits := rollAbility(*defender, *attacker, antiFighterAbility, 0, rng)
	attackerDamage := applyHits(attacker, defenderHits, hitOptions{eligible: isFighter})
	defenderDamage := applyHits(defender, attackerHits, hitOptions{eligible: isFighter})
	result.Phases = append(result.Phases, Phase{
		Name:        "Anti-Fighter Barrage",
		Description: "Each Destroyer fires once. Hits can only be assigned to Fighters.",
		Attacker:    phaseSide(attackerDice, attackerHits, attackerDamage, *attacker),
		Defender:    phaseSide(defenderDice, defenderHits, defenderDamage, *defender),
	})

	for round := 1; round <= maxRounds; round++ {
		if countRole(*attacker, isShip) == 0 || countRole(*defender, isShip) == 0 {
			break
		}

		// The defender announces first, which blocks the attacker from retreating this round.
		retreating, announcement := announceRetreats(*attacker, *defender, round)
		result.Phases = append(result.Phases, snapshotPhase(
			fmt.Sprintf("Space combat · round %d · Announce retreats", round),
			announcement,
			*attacker, *defender,
		))

		attackerDice, attackerHits = rollAbility(*attacker, *defender, combatAbility, round, rng)
		defenderDice, defenderHits = rollAbility(*defender, *attacker, combatAbility, round, rng)
		result.Phases = append(result.Phases, Phase{
			Name:        fmt.Sprintf("Space combat · round %d · Make combat rolls", round),
			Description: "Both fleets roll simultaneously.",
			Attacker:    phaseSide(attackerDice, attackerHits, Damage{}, *attacker),
			Defender:    phaseSide(defenderDice, defenderHits, Damage{}, *defender),
		})

		attackerDamage = applyHits(attacker, defenderHits, hitOptions{
			eligible: isShip, allowSustain: true, allowShields: true,
			sustainBlocked: blocksShipSustain(*defender),
			priority:       mindnetPriority(*defender),
		})
		defenderDamage = applyHits(defender, attackerHits, hitOptions{
			eligible: isShip, allowSustain: true, allowShields: true,
			sustainBlocked: blocksShipSustain(*attacker),
			priority:       mindnetPriority(*attacker),
		})
		repairWithDuraniumArmor(attacker, &attackerDamage)
		repairWithDuraniumArmor(defender, &defenderDamage)
		roundEffects := duraniumEffect(*attacker, attackerDamage)
		roundEffects = append(roundEffects, duraniumEffect(*defender, defenderDamage)...)
		result.Phases = append(result.Phases, Phase{
			Name:        fmt.Sprintf("Space combat · round %d · Assign hits", round),
			Description: "Sustain Damage, casualties, and Duranium Armor repairs are resolved simultaneously.",
			Effects:     roundEffects,
			Attacker:    phaseSide(nil, 0, attackerDamage, *attacker),
			Defender:    phaseSide(nil, 0, defenderDamage, *defender),
		})

		if countRole(*attacker, isShip) == 0 || countRole(*defender, isShip) == 0 {
			continue
		}

		description := "No declared retreat; begin another combat round."
		if retreating != "" {
			side := attacker
			if retreating == defender.force.Name {
				side = defender
			}
			if withdrawn := withdraw(side); withdrawn > 0 {
				result.Retreated = retreating
				description = fmt.Sprintf("%s retreats with %d ship(s), ending space combat.", retreating, withdrawn)
			}
		}
		result.Phases = append(result.Phases, snapshotPhase(
			fmt.Sprintf("Space combat · round %d · Retreat", round),
			description,
			*attacker, *defender,
		))
		if result.Retreated != "" {
			return
		}
	}
}

// announceRetreats resolves the announce step. The defender announces first, and a
// defender announcement prevents the attacker from announcing in the same round.
func announceRetreats(attacker, defender sideState, round int) (string, string) {
	if defender.force.Retreat.Triggered(round, countRole(defender, isShip)) {
		return defender.force.Name, defender.force.Name + " announces a retreat. The attacker cannot announce one this round."
	}
	if attacker.force.Retreat.Triggered(round, countRole(attacker, isShip)) {
		return attacker.force.Name, attacker.force.Name + " announces a retreat."
	}
	if attacker.force.Retreat.Planned() || defender.force.Retreat.Planned() {
		return "", "No retreat is announced this round."
	}
	return "", "Neither side is configured to retreat."
}

// withdraw removes a side's ships from the system. They survive, so they are not losses.
func withdraw(side *sideState) int {
	withdrawn := 0
	for _, unit := range ShipOrder {
		withdrawn += side.units[unit]
		side.units[unit] = 0
		side.damaged[unit] = 0
	}
	return withdrawn
}

// resolveCapacity enforces the capacity limit once space combat is over. Fighters and
// ground forces do not count against capacity *during* combat, and the check is made
// after the winner is known, so a side can win a space combat with units it then has to
// remove. That is why this runs immediately after the space winner is decided.
func resolveCapacity(result *Result, attacker, defender *sideState, battle Battle) {
	attackerDamage, attackerNote := capacityLosses(attacker, result.Retreated == attacker.force.Name, false)
	defenderDamage, defenderNote := capacityLosses(defender, result.Retreated == defender.force.Name, battle.DefenderHoldsPlanet())
	if attackerNote == "" && defenderNote == "" {
		return
	}

	result.Phases = append(result.Phases, Phase{
		Name:        "After space combat · Capacity",
		Description: strings.TrimSpace(attackerNote + " " + defenderNote),
		Attacker:    phaseSide(nil, 0, attackerDamage, *attacker),
		Defender:    phaseSide(nil, 0, defenderDamage, *defender),
	})
}

// fleetCapacity totals what a side's surviving ships can carry. Capacity is a property of
// individual ships rather than of carriers alone: an upgraded cruiser, a dreadnought, a
// war sun and every flagship all carry, as do faction ships such as the Argent Flight's
// Strike Wing Alpha. Reading it from the profiles means those are all counted without
// naming any unit here.
func fleetCapacity(side sideState) int {
	total := 0
	for unit, count := range side.units {
		if count <= 0 {
			continue
		}
		profile := Profile(side.force, unit)
		if profile.Ship {
			total += profile.Capacity * count
		}
	}
	return total
}

// isCarried reports whether a unit occupies capacity. Capacity is one shared pool for
// fighters and ground forces alike, so both compete for the same room.
func isCarried(profile UnitProfile) bool {
	return profile.Type == Fighter || isCarriedGroundForce(profile)
}

// capacityLosses removes whatever a side can no longer carry and explains the outcome.
//
// A side that retreated took its ships, and everything aboard them, out of the system. A
// defender holding a planet has its ground forces standing on the surface rather than in
// the space area, and ground forces on planets never count against capacity, so only its
// fighters are at risk there.
func capacityLosses(side *sideState, retreated, garrisoned bool) (Damage, string) {
	damage := newDamage()
	if retreated {
		carried := countRole(*side, isCarried)
		if carried == 0 {
			return damage, ""
		}
		return damage, fmt.Sprintf("%s withdrew its fleet, so the %s aboard leave the system with it.",
			side.force.Name, carriedCount(carried))
	}

	// A side that brought no ships never had anything in the space area: its ground
	// forces are standing on a planet, and ground forces on planets are exempt.
	if countUnits(side.force.Units, isShip, side.force) == 0 {
		return damage, ""
	}

	// Fighter II lifts fighters out of the capacity check entirely: excess fighters are
	// allowed to stay and count against the owner's fleet pool instead of being removed.
	// The fleet pool is a strategic limit outside the scope of a single battle, so here
	// the effect is simply that Fighter IIs are never the ones thrown overboard.
	fightersFly := fightersIgnoreCapacity(side.force)

	eligible := isCarried
	switch {
	case garrisoned && fightersFly:
		// The garrison stands on the planet and the fighters fly themselves, so nothing
		// is competing for room at all.
		eligible = func(UnitProfile) bool { return false }
	case garrisoned:
		// The garrison is on the planet, so only fighters are competing for room.
		eligible = func(profile UnitProfile) bool { return profile.Type == Fighter }
	case fightersFly:
		// Only the ground forces still need a berth.
		eligible = isCarriedGroundForce
	}

	capacity := fleetCapacity(*side)
	carried := countRole(*side, eligible)
	excess := carried - capacity
	if excess <= 0 {
		// Losing the whole fleet while the garrison lives through it is worth saying out
		// loud, because otherwise the troops look like they survived by accident.
		if garrisoned && countRole(*side, isShip) == 0 && countRole(*side, isCarriedGroundForce) > 0 {
			return damage, fmt.Sprintf("%s has no ships left, but its ground forces garrison the planet rather than the space area, so they do not count against capacity and hold.",
				side.force.Name)
		}
		if note := fleetPoolNote(*side, capacity, fightersFly, garrisoned); note != "" {
			return damage, note
		}
		return damage, ""
	}

	// The owning player chooses what to drop, so the side's casualty priority decides.
	removed := map[UnitType]int{}
	for _, unit := range casualtyOrder(*side, hitOptions{eligible: eligible}) {
		if excess <= 0 {
			break
		}
		take := min(side.units[unit], excess)
		damage.Destroyed[unit] += take
		removed[unit] += take
		side.units[unit] -= take
		if side.damaged[unit] > side.units[unit] {
			side.damaged[unit] = side.units[unit]
		}
		excess -= take
	}

	return damage, strings.TrimSpace(capacityNote(*side, capacity, carried, removed, garrisoned) + " " +
		fleetPoolNote(*side, capacity, fightersFly, garrisoned))
}

// fightersIgnoreCapacity reports whether a side's fighters are exempt from the capacity
// check. Fighter II reads "this unit may move without being transported; fighters in
// excess of your ships' capacity count against your fleet pool", so an upgraded fighter
// is never removed for want of a berth.
func fightersIgnoreCapacity(force Force) bool {
	return Profile(force, Fighter).Level >= 2
}

// fleetPoolNote explains fighters that survived only because they were upgraded. Saying
// nothing would make the capacity window look like it had simply missed them, and the
// excess is not free: it costs the owner fleet pool once the battle is over.
func fleetPoolNote(side sideState, capacity int, fightersFly, garrisoned bool) string {
	if !fightersFly {
		return ""
	}
	fighters := side.units[Fighter]
	if fighters == 0 {
		return ""
	}
	berths := capacity
	if !garrisoned {
		// Ground forces have first claim on the hold, since they are the ones that die
		// without it.
		berths -= countRole(side, isCarriedGroundForce)
	}
	excess := fighters - berths
	if excess <= 0 {
		return ""
	}
	return fmt.Sprintf("Fighter II keeps %s in the system beyond capacity, counting against %s's fleet pool instead.",
		pluralUnit(Profile(side.force, Fighter).Name, excess), side.force.Name)
}

// capacityNote explains a capacity removal in the battle log, naming the shortfall so the
// numbers can be checked rather than taken on trust.
func capacityNote(side sideState, capacity, carried int, removed map[UnitType]int, garrisoned bool) string {
	parts := make([]string, 0, len(removed))
	for _, unit := range UnitOrder {
		if removed[unit] > 0 {
			parts = append(parts, pluralUnit(Profile(side.force, unit).Name, removed[unit]))
		}
	}
	list := strings.Join(parts, " and ")

	if capacity == 0 {
		return fmt.Sprintf("%s has no ships left with capacity, so the %s it was carrying are removed: %s.",
			side.force.Name, carriedCount(carried), list)
	}
	note := fmt.Sprintf("%s was left carrying %d with only %d capacity, so %s are removed.",
		side.force.Name, carried, capacity, list)
	if garrisoned {
		note += " Ground forces on the planet do not count against capacity."
	}
	return note
}

// pluralUnit counts a unit by name. Most unit names are ordinary nouns that take a
// trailing "s", but several of the ones this can be handed already read as plurals and
// must be left alone.
func pluralUnit(name string, count int) string {
	if count == 1 || readsAsPlural(name) {
		return fmt.Sprintf("%d %s", count, name)
	}
	return fmt.Sprintf("%d %ss", count, name)
}

// readsAsPlural reports names that take no extra "s". "Spec Ops" and "Genesis" already
// end in one; "PDS" is an abbreviation; and "Infantry" is a mass noun that Twilight
// Imperium always writes bare, never as "Infantries".
func readsAsPlural(name string) bool {
	switch {
	case name == "":
		return true
	case strings.EqualFold(name[len(name)-1:], "s"):
		return true
	case strings.HasSuffix(name, "y"):
		return true
	default:
		return name == strings.ToUpper(name)
	}
}

func carriedCount(count int) string {
	if count == 1 {
		return "1 unit"
	}
	return fmt.Sprintf("%d units", count)
}

func resolveStartOfSpaceCombat(result *Result, attacker, defender *sideState, rng roller) {
	// Each side's Assault Cannon destroys an opposing ship, so the losses belong to the other side.
	defenderDamage := assaultCannon(attacker, defender)
	attackerDamage := assaultCannon(defender, attacker)

	// Read now, while these losses are the Assault Cannon's alone. Damage carries maps, so
	// the merges below would otherwise show through any copy taken here and an Ambush kill
	// would be reported as an Assault Cannon one.
	effects := assaultCannonEffect(*attacker, *defender, defenderDamage)
	effects = append(effects, assaultCannonEffect(*defender, *attacker, attackerDamage)...)
	attackerDice, attackerHits := ambush(*attacker, rng)
	defenderDice, defenderHits := ambush(*defender, rng)

	if attackerHits > 0 {
		merge(&defenderDamage, applyHits(defender, attackerHits, hitOptions{
			eligible: isShip, allowSustain: true,
			sustainBlocked: blocksShipSustain(*attacker),
		}))
	}
	if defenderHits > 0 {
		merge(&attackerDamage, applyHits(attacker, defenderHits, hitOptions{
			eligible: isShip, allowSustain: true,
			sustainBlocked: blocksShipSustain(*defender),
		}))
	}

	result.Phases = append(result.Phases, Phase{
		Name:        "Start of Space Combat",
		Description: "Resolve Assault Cannon, Mentak Ambush, and other start-of-combat abilities.",
		Effects:     effects,
		Attacker:    phaseSide(attackerDice, attackerHits, attackerDamage, *attacker),
		Defender:    phaseSide(defenderDice, defenderHits, defenderDamage, *defender),
	})
}

// assaultCannon destroys one of the opponent's non-fighter ships and reports the opponent's losses.
func assaultCannon(side, opponent *sideState) Damage {
	damage := newDamage()
	if !hasTech(side.force, "assault-cannon") {
		return damage
	}
	if countRole(*side, isNonFighterShip) < 3 {
		return damage
	}
	// The opponent chooses which of their ships to destroy, so their own casualty order
	// decides it. Assault Cannon destroys outright rather than assigning a hit, so
	// Sustain Damage cannot intervene and the ship is removed even if it could absorb one.
	for _, unit := range casualtyOrder(*opponent, hitOptions{eligible: isNonFighterShip}) {
		opponent.units[unit]--
		opponent.damaged[unit] = min(opponent.damaged[unit], opponent.units[unit])
		damage.Destroyed[unit]++
		break
	}
	return damage
}

// assaultCannonEffect names the technology behind a ship that vanished before a die was
// rolled, which is otherwise the most unexplained loss in the whole log.
func assaultCannonEffect(side, opponent sideState, damage Damage) []PhaseEffect {
	for _, unit := range UnitOrder {
		if damage.Destroyed[unit] == 0 {
			continue
		}
		return []PhaseEffect{{
			Side: side.force.Name,
			Name: "Assault Cannon",
			Detail: "destroyed " + opponent.force.Name + "'s " + Profile(opponent.force, unit).Name +
				" outright, with no roll and no Sustain Damage",
		}}
	}
	return nil
}

func ambush(side sideState, rng roller) ([]Die, int) {
	if !isFaction(side.force, "mentak-coalition") {
		return nil, 0
	}
	var dice []Die
	hits := 0
	remaining := 2
	for _, unit := range []UnitType{Cruiser, Destroyer} {
		profile := Profile(side.force, unit)
		for i := 0; i < side.units[unit] && remaining > 0; i++ {
			remaining--
			target := max(1, profile.Combat-rollBonus(side, unit, 1))
			value := rng.Intn(10) + 1
			hit := value >= target
			dice = append(dice, Die{Unit: unit, Ship: i + 1, Value: value, Target: target, Hit: hit})
			if hit {
				hits++
			}
		}
	}
	return dice, hits
}

func resolveInvasion(result *Result, attacker, defender *sideState, planetaryShield bool, rng roller) {
	resolveBombardment(result, attacker, defender, planetaryShield, "Invasion · Bombardment", rng)

	result.Phases = append(result.Phases, snapshotPhase(
		"Invasion · Commit Ground Forces",
		"All configured attacking ground forces are committed to the planet.",
		*attacker, *defender,
	))

	defenderDice, defenderHits := rollAbility(*defender, *attacker, spaceCannonAbility, 0, rng)
	// Graviton Laser System is deliberately absent here. It restricts hits to non-fighter
	// ships "if able", and the only units in range of Space Cannon Defense are the ground
	// forces being committed, so there is never anything for it to redirect them to.
	cannonEffects := abilityEffects(*defender, *attacker, spaceCannonAbility, defenderDice)
	attackerDamage := applyHits(attacker, defenderHits, hitOptions{eligible: isGroundForce, allowSustain: true})
	result.Phases = append(result.Phases, Phase{
		Name:        "Invasion · Space Cannon Defense",
		Description: "Defending PDS units fire at committed ground forces.",
		Effects:     cannonEffects,
		Attacker:    phaseSide(nil, 0, attackerDamage, *attacker),
		Defender:    phaseSide(defenderDice, defenderHits, Damage{}, *defender),
	})

	resolveMagenDefenseGrid(result, attacker, defender)

	for round := 1; round <= maxRounds; round++ {
		if countRole(*attacker, isGroundForce) == 0 || countRole(*defender, isGroundForce) == 0 {
			break
		}
		attackerDice, attackerHits := rollGroundCombat(*attacker, round, rng)
		defenderDice, defenderHits := rollGroundCombat(*defender, round, rng)
		result.Phases = append(result.Phases, Phase{
			Name:        fmt.Sprintf("Ground combat · round %d · Make combat rolls", round),
			Description: "Committed ground forces roll simultaneously.",
			Attacker:    phaseSide(attackerDice, attackerHits, Damage{}, *attacker),
			Defender:    phaseSide(defenderDice, defenderHits, Damage{}, *defender),
		})

		attackerDamage := applyHits(attacker, defenderHits, hitOptions{eligible: isGroundForce, allowSustain: true})
		defenderDamage := applyHits(defender, attackerHits, hitOptions{eligible: isGroundForce, allowSustain: true})
		repairWithDuraniumArmor(attacker, &attackerDamage)
		repairWithDuraniumArmor(defender, &defenderDamage)
		roundEffects := duraniumEffect(*attacker, attackerDamage)
		roundEffects = append(roundEffects, duraniumEffect(*defender, defenderDamage)...)
		result.Phases = append(result.Phases, Phase{
			Name:        fmt.Sprintf("Ground combat · round %d · Assign hits", round),
			Description: "Sustain Damage, casualties, and Duranium Armor repairs are resolved simultaneously.",
			Effects:     roundEffects,
			Attacker:    phaseSide(nil, 0, attackerDamage, *attacker),
			Defender:    phaseSide(nil, 0, defenderDamage, *defender),
		})

		if isFaction(attacker.force, "l1z1x-mindnet") && countRole(*defender, isGroundForce) > 0 {
			resolveBombardment(result, attacker, defender, planetaryShield,
				fmt.Sprintf("Ground combat · round %d · Harrow", round), rng)
		}
	}

	switch {
	case countRole(*attacker, isGroundForce) > 0 && countRole(*defender, isGroundForce) == 0:
		result.PlanetWinner = attacker.force.Name
	case countRole(*defender, isGroundForce) > 0:
		result.PlanetWinner = defender.force.Name
	default:
		result.PlanetWinner = "No one"
	}

	description := result.PlanetWinner + " controls the planet."
	structureDamage := newDamage()
	if result.PlanetWinner == attacker.force.Name {
		structureDamage.Destroyed[PDS] = defender.units[PDS]
		defender.units[PDS] = 0
	}
	if result.PlanetWinner == "No one" {
		description = "No ground forces survived to establish control."
	}
	result.Phases = append(result.Phases, Phase{
		Name:        "Invasion · Establish Control",
		Description: description,
		Attacker:    phaseSide(nil, 0, Damage{}, *attacker),
		Defender:    phaseSide(nil, 0, structureDamage, *defender),
	})
}

func resolveBombardment(result *Result, attacker, defender *sideState, planetaryShield bool, name string, rng roller) {
	if planetaryShield && attacker.units[WarSun] == 0 {
		result.Phases = append(result.Phases, snapshotPhase(
			name,
			"Planetary Shield prevents Bombardment. A War Sun would ignore the shield.",
			*attacker, *defender,
		))
		return
	}

	dice, hits := rollAbility(*attacker, *defender, bombardmentAbility, 0, rng)
	effects := abilityEffects(*attacker, *defender, bombardmentAbility, dice)
	damage := applyHits(defender, hits, hitOptions{eligible: isGroundForce, allowSustain: true})
	description := "Bombardment hits are assigned to defending ground forces."
	if hits > 0 && hasTech(attacker.force, "x-89-bacterial-weapon") {
		swept := 0
		for _, unit := range sortedUnitTypes(defender.force, defender.units, isGroundForce) {
			swept += defender.units[unit]
			damage.Destroyed[unit] += defender.units[unit]
			defender.units[unit] = 0
			defender.damaged[unit] = 0
		}
		description = "X-89 Bacterial Weapon destroys every ground force on the planet."
		if swept > 0 {
			effects = append(effects, PhaseEffect{
				Side:   attacker.force.Name,
				Name:   "X-89 Bacterial Weapon",
				Detail: fmt.Sprintf("destroyed the %s remaining on the planet after the Bombardment hit", carriedCount(swept)),
			})
		}
	}

	result.Phases = append(result.Phases, Phase{
		Name:        name,
		Description: description,
		Effects:     effects,
		Attacker:    phaseSide(dice, hits, Damage{}, *attacker),
		Defender:    phaseSide(nil, 0, damage, *defender),
	})
}

func resolveMagenDefenseGrid(result *Result, attacker, defender *sideState) {
	attackerDamage := newDamage()
	defenderDamage := newDamage()
	var effects []PhaseEffect

	if hasTech(defender.force, "magen-defense-grid") && defender.units[PDS] > 0 {
		merge(&attackerDamage, applyHits(attacker, 1, hitOptions{eligible: isGroundForce, allowSustain: true}))
		effects = append(effects, PhaseEffect{
			Side:   defender.force.Name,
			Name:   "Magen Defense Grid",
			Detail: "produced 1 hit against " + attacker.force.Name + "'s ground forces before the first round",
		})
	}
	if hasTech(attacker.force, "magen-defense-grid") && attacker.units[PDS] > 0 {
		merge(&defenderDamage, applyHits(defender, 1, hitOptions{eligible: isGroundForce, allowSustain: true}))
		effects = append(effects, PhaseEffect{
			Side:   attacker.force.Name,
			Name:   "Magen Defense Grid",
			Detail: "produced 1 hit against " + defender.force.Name + "'s ground forces before the first round",
		})
	}
	if len(effects) == 0 {
		return
	}

	result.Phases = append(result.Phases, Phase{
		Name:        "Ground combat · Magen Defense Grid",
		Description: "A structure on the planet produces 1 hit before ground combat begins.",
		Effects:     effects,
		Attacker:    phaseSide(nil, 0, attackerDamage, *attacker),
		Defender:    phaseSide(nil, 0, defenderDamage, *defender),
	})
}

func rollAbility(side, opponent sideState, kind ability, round int, rng roller) ([]Die, int) {
	var dice []Die
	hits := 0
	penalty := 0
	if kind == spaceCannonAbility && hasTech(opponent.force, "antimass-deflectors") {
		penalty = 1
	}

	best := 0
	bestUnit := PDS
	for _, unit := range UnitOrder {
		profile := Profile(side.force, unit)
		target, dicePerUnit := abilityProfile(profile, kind)
		if unit == Flagship && kind == combatAbility {
			dicePerUnit = flagshipCombatDice(side, opponent, dicePerUnit)
		}
		if target == 0 || dicePerUnit == 0 || side.units[unit] == 0 {
			continue
		}
		if kind == combatAbility {
			target = max(1, target-rollBonus(side, unit, round))
		}
		target += penalty
		if best == 0 || target < best {
			best = target
			bestUnit = unit
		}
		for ship := 1; ship <= side.units[unit]; ship++ {
			for range dicePerUnit {
				value := rng.Intn(10) + 1
				hit := value >= target
				dice = append(dice, Die{Unit: unit, Ship: ship, Value: value, Target: target, Hit: hit})
				if hit {
					hits++
				}
				hits += hylarimBonusHits(side, unit, kind, value)
			}
		}
	}

	// Plasma Scoring lets one of the firing units roll a single extra die, so the die is
	// attributed to the unit that would actually be chosen: the one that hits on the
	// lowest number. Naming the unit matters because a Bombardment has no PDS in it.
	if best > 0 && hasTech(side.force, "plasma-scoring") && (kind == spaceCannonAbility || kind == bombardmentAbility) {
		value := rng.Intn(10) + 1
		hit := value >= best
		dice = append(dice, Die{Unit: bestUnit, Value: value, Target: best, Hit: hit, Bonus: true})
		if hit {
			hits++
		}
	}
	return dice, hits
}

func rollGroundCombat(side sideState, round int, rng roller) ([]Die, int) {
	var dice []Die
	hits := 0
	for _, unit := range GroundOrder {
		profile := Profile(side.force, unit)
		if !profile.GroundForce {
			continue
		}
		dicePerUnit := profile.CombatDice
		if unit == Mech && isFaction(side.force, "naaz-rokha-alliance") && hasFlagship(side.force, side.units) {
			dicePerUnit++
		}
		for ship := 1; ship <= side.units[unit]; ship++ {
			for range dicePerUnit {
				target := max(1, profile.Combat-rollBonus(side, unit, round))
				value := rng.Intn(10) + 1
				hit := value >= target
				dice = append(dice, Die{Unit: unit, Ship: ship, Value: value, Target: target, Hit: hit})
				if hit {
					hits++
				}
			}
		}
	}
	return dice, hits
}

func abilityProfile(profile UnitProfile, kind ability) (int, int) {
	switch kind {
	case combatAbility:
		if profile.Ship {
			return profile.Combat, profile.CombatDice
		}
	case antiFighterAbility:
		return profile.AntiFighter, profile.AntiFighterDice
	case spaceCannonAbility:
		return profile.SpaceCannon, profile.SpaceCannonDice
	case bombardmentAbility:
		return profile.Bombardment, profile.BombardmentDice
	}
	return 0, 0
}

func rollBonus(side sideState, unit UnitType, round int) int {
	force := side.force
	bonus := 0
	switch force.Faction {
	case "sardakk-norr":
		bonus++
	case "universities-of-jol-nar":
		bonus--
	}
	// C'Morran N'orr boosts the Sardakk N'orr's other ships while the flagship survives.
	if isFaction(force, "sardakk-norr") && hasFlagship(force, side.units) &&
		unit != Flagship && BaseProfiles[unit].Ship {
		bonus++
	}
	for _, id := range force.Modifiers {
		switch id {
		case "morale-boost":
			if round == 1 {
				bonus++
			}
		case "fighter-prototype":
			if round == 1 && unit == Fighter {
				bonus += 2
			}
		case "prophecy-of-ixth":
			if unit == Fighter {
				bonus++
			}
		}
	}
	return bonus
}

// flagshipCombatDice resolves flagships whose dice count is not fixed. The Winnu's
// Salai Sai Corian rolls one die per opposing non-fighter ship.
func flagshipCombatDice(side, opponent sideState, dicePerUnit int) int {
	if isFaction(side.force, "winnu") && hasFlagship(side.force, side.units) {
		return countRole(opponent, isNonFighterShip)
	}
	return dicePerUnit
}

// hylarimBonusHits applies the J.N.S. Hylarim, whose natural 9s and 10s each produce 2 extra hits.
func hylarimBonusHits(side sideState, unit UnitType, kind ability, value int) int {
	if kind != combatAbility || unit != Flagship || value < 9 {
		return 0
	}
	if !isFaction(side.force, "universities-of-jol-nar") || !hasFlagship(side.force, side.units) {
		return 0
	}
	return 2
}

type hitOptions struct {
	eligible       func(UnitProfile) bool
	allowSustain   bool
	allowShields   bool
	sustainBlocked func(UnitType) bool
	priority       func(UnitProfile) bool
}

func applyHits(side *sideState, hits int, options hitOptions) Damage {
	damage := newDamage()
	if hits == 0 {
		return damage
	}
	if options.allowShields && hasModifier(side.force, "shields-holding") && !side.shieldsUsed {
		damage.Cancelled = min(2, hits)
		hits -= damage.Cancelled
		side.shieldsUsed = true
	}

	if options.allowSustain {
		for _, unit := range reverseUnitTypes(casualtyOrder(*side, options)) {
			profile := Profile(side.force, unit)
			blocked := options.sustainBlocked != nil && options.sustainBlocked(unit)
			if !profile.Sustain || blocked || (unit == WarSun && hasModifier(side.force, "publicize-weapon-schematics")) {
				continue
			}
			available := side.units[unit] - side.damaged[unit]
			used := min(available, hits)
			side.damaged[unit] += used
			damage.Sustained[unit] += used
			hits -= used
			if hits == 0 {
				return damage
			}
		}
	}

	for _, unit := range casualtyOrder(*side, options) {
		destroyed := min(side.units[unit], hits)
		side.units[unit] -= destroyed
		side.damaged[unit] = min(side.damaged[unit], side.units[unit])
		damage.Destroyed[unit] += destroyed
		hits -= destroyed
		if hits == 0 {
			return damage
		}
	}
	damage.Unassigned = hits
	return damage
}

// casualtyOrder lists eligible units cheapest first, applies the side's own casualty
// override, then moves prioritized units ahead when an opposing effect such as Graviton
// Laser System or the L1Z1X [0.0.1] restricts which units may be chosen as casualties.
func casualtyOrder(side sideState, options hitOptions) []UnitType {
	ordered := applyCasualtyOverride(side.force, sortedUnitTypes(side.force, side.units, options.eligible))
	if options.priority == nil {
		return ordered
	}
	var preferred, rest []UnitType
	for _, unit := range ordered {
		if options.priority(Profile(side.force, unit)) {
			preferred = append(preferred, unit)
			continue
		}
		rest = append(rest, unit)
	}
	return append(preferred, rest...)
}

// applyCasualtyOverride reorders eligible units to match the side's chosen casualty
// order. Units the player did not rank keep their default position after the ranked ones.
func applyCasualtyOverride(force Force, ordered []UnitType) []UnitType {
	if len(force.CasualtyOrder) == 0 {
		return ordered
	}
	eligible := make(map[UnitType]bool, len(ordered))
	for _, unit := range ordered {
		eligible[unit] = true
	}
	ranked := make([]UnitType, 0, len(ordered))
	for _, unit := range force.CasualtyOrder {
		if eligible[unit] {
			ranked = append(ranked, unit)
			eligible[unit] = false
		}
	}
	for _, unit := range ordered {
		if eligible[unit] {
			ranked = append(ranked, unit)
		}
	}
	return ranked
}

func repairWithDuraniumArmor(side *sideState, damage *Damage) {
	if !hasTech(side.force, "duranium-armor") {
		return
	}
	for _, unit := range reverseUnitTypes(sortedUnitTypes(side.force, side.units, anyUnit)) {
		if side.damaged[unit] > 0 && damage.Sustained[unit] == 0 {
			side.damaged[unit]--
			damage.Repaired[unit]++
			return
		}
	}
}

func newSideState(force Force) sideState {
	return sideState{
		force:   force,
		units:   cloneUnits(force.Units),
		damaged: map[UnitType]int{},
	}
}

func newDamage() Damage {
	return Damage{
		Destroyed: map[UnitType]int{},
		Sustained: map[UnitType]int{},
		Repaired:  map[UnitType]int{},
	}
}

func merge(into *Damage, from Damage) {
	for unit, count := range from.Destroyed {
		into.Destroyed[unit] += count
	}
	for unit, count := range from.Sustained {
		into.Sustained[unit] += count
	}
	for unit, count := range from.Repaired {
		into.Repaired[unit] += count
	}
	into.Cancelled += from.Cancelled
	into.Unassigned += from.Unassigned
}

func phaseSide(dice []Die, hits int, damage Damage, side sideState) PhaseSide {
	if damage.Destroyed == nil {
		damage = newDamage()
	}
	return PhaseSide{Dice: dice, Hits: hits, Damage: damage, Remaining: cloneUnits(side.units)}
}

func snapshotPhase(name, description string, attacker, defender sideState) Phase {
	return Phase{
		Name: name, Description: description,
		Attacker: phaseSide(nil, 0, Damage{}, attacker),
		Defender: phaseSide(nil, 0, Damage{}, defender),
	}
}

func winnerForRole(attacker, defender sideState, eligible func(UnitProfile) bool) string {
	attackerCount := countRole(attacker, eligible)
	defenderCount := countRole(defender, eligible)
	switch {
	case attackerCount > 0 && defenderCount == 0:
		return attacker.force.Name
	case defenderCount > 0 && attackerCount == 0:
		return defender.force.Name
	default:
		return "Draw"
	}
}

func countRole(side sideState, eligible func(UnitProfile) bool) int {
	return countUnits(side.units, eligible, side.force)
}

func totalPieces(force Force) int {
	total := 0
	for _, count := range force.Units {
		total += count
	}
	return total
}

// blocksShipSustain applies the Mentak Fourth Moon, which stops opposing ships from sustaining damage.
func blocksShipSustain(source sideState) func(UnitType) bool {
	active := isFaction(source.force, "mentak-coalition") && hasFlagship(source.force, source.units)
	return func(unit UnitType) bool {
		return active && BaseProfiles[unit].Ship
	}
}

// blocksSpaceCannon applies the Argent Flight Quetzecoatl, which denies Space Cannon against its ships.
func blocksSpaceCannon(target sideState) bool {
	return isFaction(target.force, "argent-flight") && hasFlagship(target.force, target.units)
}

// mindnetPriority applies the L1Z1X [0.0.1], whose hits must be assigned to non-fighter ships.
func mindnetPriority(source sideState) func(UnitProfile) bool {
	if !isFaction(source.force, "l1z1x-mindnet") || !hasFlagship(source.force, source.units) {
		return nil
	}
	return isNonFighterShip
}

func isFaction(force Force, id string) bool {
	return force.Faction == id
}

func gravitonPriority(source Force) func(UnitProfile) bool {
	if !hasTech(source, "graviton-laser-system") {
		return nil
	}
	return isNonFighterShip
}

// ---------------------------------------------------------------- effect reporting
//
// Each of these reports a technology only once it has demonstrably changed something.
// The alternative, listing every card a side owns, would tell a player that Graviton
// Laser System applied in a window where the target had no fighters to protect and the
// outcome would have been identical without it.

// hasBonusDie reports whether Plasma Scoring's extra die was actually rolled.
func hasBonusDie(dice []Die) bool {
	for _, die := range dice {
		if die.Bonus {
			return true
		}
	}
	return false
}

// abilityEffects covers the two technologies that change an ability roll itself: the
// extra die the shooter gained, and the penalty the target imposed on every die.
// Antimass Deflectors is Space Cannon only, which is why the kind is checked here.
func abilityEffects(shooter, target sideState, kind ability, dice []Die) []PhaseEffect {
	var effects []PhaseEffect
	if hasBonusDie(dice) {
		effects = append(effects, PhaseEffect{
			Side:   shooter.force.Name,
			Name:   "Plasma Scoring",
			Detail: "rolled 1 additional die for " + abilityName(kind),
		})
	}
	if len(dice) > 0 && kind == spaceCannonAbility && hasTech(target.force, "antimass-deflectors") {
		effects = append(effects, PhaseEffect{
			Side:   target.force.Name,
			Name:   "Antimass Deflectors",
			Detail: "applied −1 to every die " + shooter.force.Name + " rolled",
		})
	}
	return effects
}

// gravitonEffect reports Graviton Laser System only when it had something to change. The
// hits have to exist, and the target has to hold both fighters and non-fighter ships, or
// the restriction makes no difference to what is removed. It has to be read before the
// hits are applied, because applying them is what changes the fleet it inspects.
func gravitonEffect(shooter, target sideState, hits int) []PhaseEffect {
	if hits == 0 || !hasTech(shooter.force, "graviton-laser-system") {
		return nil
	}
	if countRole(target, isFighter) == 0 || countRole(target, isNonFighterShip) == 0 {
		return nil
	}
	return []PhaseEffect{{
		Side:   shooter.force.Name,
		Name:   "Graviton Laser System",
		Detail: "forced " + target.force.Name + " to assign the hits to non-fighter ships",
	}}
}

// duraniumEffect reports the repair that Duranium Armor actually made.
func duraniumEffect(side sideState, damage Damage) []PhaseEffect {
	for _, unit := range UnitOrder {
		if damage.Repaired[unit] == 0 {
			continue
		}
		return []PhaseEffect{{
			Side:   side.force.Name,
			Name:   "Duranium Armor",
			Detail: "repaired 1 damaged " + Profile(side.force, unit).Name,
		}}
	}
	return nil
}

func abilityName(kind ability) string {
	switch kind {
	case spaceCannonAbility:
		return "Space Cannon"
	case bombardmentAbility:
		return "Bombardment"
	case antiFighterAbility:
		return "Anti-Fighter Barrage"
	default:
		return "combat"
	}
}

func hasModifier(force Force, id string) bool {
	return slices.Contains(force.Modifiers, id)
}

func hasTech(force Force, id string) bool {
	return slices.Contains(force.Technologies, id)
}

func isShip(profile UnitProfile) bool {
	return profile.Ship
}

func isNonFighterShip(profile UnitProfile) bool {
	return profile.Ship && profile.Type != Fighter
}

func isGroundForce(profile UnitProfile) bool {
	return profile.GroundForce
}

// isCarriedGroundForce matches the ground forces that ride in the space area aboard
// ships. A structure such as the Titans' Hel-Titan also counts as a ground force, but it
// is built on a planet and never depends on a ship for capacity.
func isCarriedGroundForce(profile UnitProfile) bool {
	return profile.GroundForce && !profile.Structure
}

func isFighter(profile UnitProfile) bool {
	return profile.Type == Fighter
}

func anyUnit(UnitProfile) bool {
	return true
}

func reverseUnitTypes(types []UnitType) []UnitType {
	reversed := make([]UnitType, len(types))
	for i := range types {
		reversed[len(types)-1-i] = types[i]
	}
	return reversed
}
