package combat

import (
	"fmt"
	"maps"
	"sort"
)

type UnitType string

const (
	Fighter     UnitType = "fighter"
	Destroyer   UnitType = "destroyer"
	Cruiser     UnitType = "cruiser"
	Carrier     UnitType = "carrier"
	Dreadnought UnitType = "dreadnought"
	WarSun      UnitType = "war_sun"
	Flagship    UnitType = "flagship"
	Infantry    UnitType = "infantry"
	Mech        UnitType = "mech"
	PDS         UnitType = "pds"
)

type UnitProfile struct {
	Type            UnitType
	Name            string
	Level           int
	Combat          int
	CombatDice      int
	AntiFighter     int
	AntiFighterDice int
	SpaceCannon     int
	SpaceCannonDice int
	Bombardment     int
	BombardmentDice int
	Sustain         bool
	// Capacity is how many fighters and ground forces this unit can carry. It is a
	// single shared pool: one fighter and one infantry each consume one point.
	Capacity    int
	Casualty    int
	Ship        bool
	GroundForce bool
	Structure   bool
	CanUpgrade  bool
}

var BaseProfiles = map[UnitType]UnitProfile{
	Fighter: {
		Type: Fighter, Name: "Fighter", Level: 1, Combat: 9, CombatDice: 1,
		Casualty: 10, Ship: true, CanUpgrade: true,
	},
	Destroyer: {
		Type: Destroyer, Name: "Destroyer", Level: 1, Combat: 9, CombatDice: 1,
		AntiFighter: 9, AntiFighterDice: 2, Casualty: 40, Ship: true, CanUpgrade: true,
	},
	Cruiser: {
		Type: Cruiser, Name: "Cruiser", Level: 1, Combat: 7, CombatDice: 1,
		Casualty: 50, Ship: true, CanUpgrade: true,
	},
	Carrier: {
		Type: Carrier, Name: "Carrier", Level: 1, Combat: 9, CombatDice: 1,
		Capacity: 4, Casualty: 60, Ship: true, CanUpgrade: true,
	},
	Dreadnought: {
		Type: Dreadnought, Name: "Dreadnought", Level: 1, Combat: 5, CombatDice: 1,
		Bombardment: 5, BombardmentDice: 1, Sustain: true, Capacity: 1, Casualty: 70,
		Ship: true, CanUpgrade: true,
	},
	WarSun: {
		Type: WarSun, Name: "War Sun", Level: 1, Combat: 3, CombatDice: 3,
		Bombardment: 3, BombardmentDice: 3, Sustain: true, Capacity: 6, Casualty: 90, Ship: true,
	},
	Flagship: {
		Type: Flagship, Name: "Flagship", Level: 1, Combat: 7, CombatDice: 2,
		Sustain: true, Capacity: 3, Casualty: 80, Ship: true,
	},
	Infantry: {
		Type: Infantry, Name: "Infantry", Level: 1, Combat: 8, CombatDice: 1,
		Casualty: 10, GroundForce: true, CanUpgrade: true,
	},
	Mech: {
		Type: Mech, Name: "Mech", Level: 1, Combat: 6, CombatDice: 1,
		Sustain: true, Casualty: 30, GroundForce: true,
	},
	PDS: {
		Type: PDS, Name: "PDS", Level: 1, SpaceCannon: 6, SpaceCannonDice: 1,
		Casualty: 100, Structure: true, CanUpgrade: true,
	},
}

var UpgradedProfiles = map[UnitType]UnitProfile{
	Fighter: {
		Type: Fighter, Name: "Fighter", Level: 2, Combat: 8, CombatDice: 1,
		Casualty: 10, Ship: true, CanUpgrade: true,
	},
	Destroyer: {
		Type: Destroyer, Name: "Destroyer", Level: 2, Combat: 8, CombatDice: 1,
		AntiFighter: 6, AntiFighterDice: 3, Casualty: 40, Ship: true, CanUpgrade: true,
	},
	Cruiser: {
		Type: Cruiser, Name: "Cruiser", Level: 2, Combat: 6, CombatDice: 1,
		Capacity: 1, Casualty: 50, Ship: true, CanUpgrade: true,
	},
	Carrier: {
		Type: Carrier, Name: "Carrier", Level: 2, Combat: 9, CombatDice: 1,
		Capacity: 6, Casualty: 60, Ship: true, CanUpgrade: true,
	},
	Dreadnought: {
		Type: Dreadnought, Name: "Dreadnought", Level: 2, Combat: 5, CombatDice: 1,
		Bombardment: 5, BombardmentDice: 1, Sustain: true, Capacity: 1, Casualty: 70,
		Ship: true, CanUpgrade: true,
	},
	Infantry: {
		Type: Infantry, Name: "Infantry", Level: 2, Combat: 7, CombatDice: 1,
		Casualty: 10, GroundForce: true, CanUpgrade: true,
	},
	PDS: {
		Type: PDS, Name: "PDS", Level: 2, SpaceCannon: 5, SpaceCannonDice: 1,
		Casualty: 100, Structure: true, CanUpgrade: true,
	},
}

var UnitOrder = []UnitType{
	Fighter,
	Destroyer,
	Cruiser,
	Carrier,
	Dreadnought,
	Flagship,
	WarSun,
	Infantry,
	Mech,
	PDS,
}

var ShipOrder = []UnitType{
	Fighter,
	Destroyer,
	Cruiser,
	Carrier,
	Dreadnought,
	Flagship,
	WarSun,
}

var GroundOrder = []UnitType{Infantry, Mech, PDS}

// CasualtyDefaultOrder lists every unit in the order the engine destroys them by
// default, cheapest first. It seeds the advanced casualty override in the interface.
func CasualtyDefaultOrder() []UnitType {
	order := make([]UnitType, len(UnitOrder))
	copy(order, UnitOrder)
	sort.SliceStable(order, func(i, j int) bool {
		return BaseProfiles[order[i]].Casualty < BaseProfiles[order[j]].Casualty
	})
	return order
}

// Retreat describes when a side announces a retreat. A retreat is announced at the
// start of a combat round and carried out at that round's Retreat step.
type Retreat struct {
	// Round announces a retreat at the start of this combat round. Zero never retreats.
	Round int
	// WhenShipsAtOrBelow announces a retreat at the start of any round that begins with
	// this many ships or fewer. Zero disables the check.
	WhenShipsAtOrBelow int
}

// Planned reports whether the side intends to retreat at all.
func (r Retreat) Planned() bool {
	return r.Round > 0 || r.WhenShipsAtOrBelow > 0
}

// Triggered reports whether a retreat is announced at the start of the given round.
func (r Retreat) Triggered(round, ships int) bool {
	if ships == 0 {
		return false
	}
	if r.Round > 0 && round >= r.Round {
		return true
	}
	return r.WhenShipsAtOrBelow > 0 && ships <= r.WhenShipsAtOrBelow
}

type Force struct {
	Name         string
	Faction      string
	Units        map[UnitType]int
	Upgrades     map[UnitType]bool
	Modifiers    []string
	Technologies []string
	Retreat      Retreat
	// CasualtyOrder overrides which units this side loses first. Units left out keep
	// their default position, cheapest first, after the listed ones.
	CasualtyOrder []UnitType
}

type Battle struct {
	Attacker        Force
	Defender        Force
	Invade          bool
	PlanetaryShield bool
}

// DefenderHoldsPlanet reports whether the defending ground forces garrison a planet in
// the system rather than riding in the space area. A structure can only be built on a
// planet you control, and both the invasion step and Planetary Shield describe a planet
// the defender holds, so any of the three keeps the defending troops on the ground.
// The attacker is by definition moving into the system, so its ground forces are always
// aboard ships.
func (b Battle) DefenderHoldsPlanet() bool {
	return b.Invade || b.PlanetaryShield || b.Defender.Units[PDS] > 0
}

// Die is one roll by one unit. Ship is the 1-based index of the unit that rolled it, so
// a fleet's dice can be traced back to the individual ship rather than to the type: three
// cruisers roll three separate dice, and this says which cruiser rolled which. Ship is 0
// for a die no single unit owns, such as the extra Plasma Scoring die.
type Die struct {
	Unit   UnitType
	Ship   int
	Value  int
	Target int
	Hit    bool
	Bonus  bool
}

type Damage struct {
	Destroyed  map[UnitType]int
	Sustained  map[UnitType]int
	Repaired   map[UnitType]int
	Cancelled  int
	Unassigned int
}

type PhaseSide struct {
	Dice      []Die
	Hits      int
	Damage    Damage
	Remaining map[UnitType]int
}

// PhaseEffect names a rule that changed what happened in one window of the battle.
// Owning a technology is not enough to be listed here: an effect is only recorded once it
// has actually altered a roll, a hit assignment, or a unit. A card that was held but
// never mattered would otherwise read as though it had done something.
type PhaseEffect struct {
	// Side is the force the card belongs to, which is often not the side it acted on.
	Side   string
	Name   string
	Detail string
}

type Phase struct {
	Name        string
	Description string
	// Effects attributes the outcome of this window to the technologies behind it.
	Effects  []PhaseEffect
	Attacker PhaseSide
	Defender PhaseSide
}

type Result struct {
	SpaceWinner   string
	PlanetWinner  string
	Phases        []Phase
	AttackerUnits map[UnitType]int
	DefenderUnits map[UnitType]int
	// AttackerLosses and DefenderLosses tally every unit destroyed during the whole
	// activation. Effects that capture or salvage destroyed units read these.
	AttackerLosses map[UnitType]int
	DefenderLosses map[UnitType]int
	// Retreated names the side that withdrew, if any.
	Retreated string
	// AttackerNames and DefenderNames hold each side's unit names, which differ per
	// faction: flagships, Hel-Titans, Spec Ops, and Super-Dreadnoughts all rename units.
	AttackerNames map[UnitType]string
	DefenderNames map[UnitType]string
	Notes         []string
}

// UnitNames lists the display name of every unit for a force.
func UnitNames(force Force) map[UnitType]string {
	names := make(map[UnitType]string, len(UnitOrder))
	for _, unit := range UnitOrder {
		names[unit] = Profile(force, unit).Name
	}
	return names
}

func Profile(force Force, unit UnitType) UnitProfile {
	profile := BaseProfiles[unit]
	if force.Upgrades[unit] {
		if upgraded, ok := UpgradedProfiles[unit]; ok {
			profile = upgraded
		}
	}
	if faction, ok := Factions[force.Faction]; ok && faction.unitOverride != nil {
		profile = faction.unitOverride(profile)
	}
	if unit == Flagship {
		if flagship, ok := flagshipOf(force); ok {
			profile = applyFlagship(profile, flagship)
		}
	}
	return profile
}

// applyFlagship replaces the generic flagship stats with the faction's unique flagship.
func applyFlagship(profile UnitProfile, flagship FlagshipProfile) UnitProfile {
	profile.Name = flagship.Name
	profile.Combat = flagship.Combat
	profile.CombatDice = flagship.CombatDice
	profile.AntiFighter = flagship.AntiFighter
	profile.AntiFighterDice = flagship.AntiFighterDice
	profile.SpaceCannon = flagship.SpaceCannon
	profile.SpaceCannonDice = flagship.SpaceCannonDice
	profile.Bombardment = flagship.Bombardment
	profile.BombardmentDice = flagship.BombardmentDice
	profile.Capacity = flagship.Capacity
	profile.Sustain = true
	return profile
}

func (f Force) Validate() error {
	if f.Name == "" {
		return fmt.Errorf("force name is required")
	}
	for unit, count := range f.Units {
		if _, ok := BaseProfiles[unit]; !ok {
			return fmt.Errorf("%s has unknown unit %q", f.Name, unit)
		}
		if count < 0 || count > 99 {
			return fmt.Errorf("%s %s count must be between 0 and 99", f.Name, unit)
		}
	}
	for unit, upgraded := range f.Upgrades {
		if upgraded && !BaseProfiles[unit].CanUpgrade {
			return fmt.Errorf("%s cannot upgrade %s", f.Name, BaseProfiles[unit].Name)
		}
	}
	for _, id := range f.Modifiers {
		if _, ok := Modifiers[id]; !ok {
			return fmt.Errorf("%s has unknown modifier %q", f.Name, id)
		}
	}
	if f.Faction != "" {
		if _, ok := Factions[f.Faction]; !ok {
			return fmt.Errorf("%s has unknown faction %q", f.Name, f.Faction)
		}
	}
	for _, id := range f.Technologies {
		if _, ok := Technologies[id]; !ok {
			return fmt.Errorf("%s has unknown technology %q", f.Name, id)
		}
	}
	if f.Retreat.Round < 0 || f.Retreat.Round > maxRounds {
		return fmt.Errorf("%s retreat round must be between 0 and %d", f.Name, maxRounds)
	}
	if f.Retreat.WhenShipsAtOrBelow < 0 || f.Retreat.WhenShipsAtOrBelow > 99 {
		return fmt.Errorf("%s retreat threshold must be between 0 and 99", f.Name)
	}
	seen := map[UnitType]bool{}
	for _, unit := range f.CasualtyOrder {
		if _, ok := BaseProfiles[unit]; !ok {
			return fmt.Errorf("%s has unknown unit %q in its casualty order", f.Name, unit)
		}
		if seen[unit] {
			return fmt.Errorf("%s lists %s twice in its casualty order", f.Name, BaseProfiles[unit].Name)
		}
		seen[unit] = true
	}
	return nil
}

func cloneUnits(units map[UnitType]int) map[UnitType]int {
	cloned := make(map[UnitType]int, len(units))
	maps.Copy(cloned, units)
	return cloned
}

func countUnits(units map[UnitType]int, eligible func(UnitProfile) bool, force Force) int {
	total := 0
	for unit, count := range units {
		if eligible(Profile(force, unit)) {
			total += count
		}
	}
	return total
}

// unitRank fixes a canonical position for every unit type so that equal casualty ranks
// resolve the same way every time.
var unitRank = func() map[UnitType]int {
	rank := make(map[UnitType]int, len(UnitOrder))
	for index, unit := range UnitOrder {
		rank[unit] = index
	}
	return rank
}()

func sortedUnitTypes(force Force, units map[UnitType]int, eligible func(UnitProfile) bool) []UnitType {
	types := make([]UnitType, 0, len(units))
	for unit, count := range units {
		if count > 0 && eligible(Profile(force, unit)) {
			types = append(types, unit)
		}
	}
	// Ranks can tie — a fighter and an infantry are both the cheapest thing a player
	// owns — and the units come out of a map, so ties must be broken on something
	// stable or the same battle would resolve differently from one run to the next.
	sort.Slice(types, func(i, j int) bool {
		left, right := Profile(force, types[i]), Profile(force, types[j])
		if left.Casualty != right.Casualty {
			return left.Casualty < right.Casualty
		}
		return unitRank[types[i]] < unitRank[types[j]]
	})
	return types
}
