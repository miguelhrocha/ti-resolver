package combat

import (
	"fmt"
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
	Casualty        int
	Ship            bool
	GroundForce     bool
	Structure       bool
	CanUpgrade      bool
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
		Casualty: 60, Ship: true, CanUpgrade: true,
	},
	Dreadnought: {
		Type: Dreadnought, Name: "Dreadnought", Level: 1, Combat: 5, CombatDice: 1,
		Bombardment: 5, BombardmentDice: 1, Sustain: true, Casualty: 70, Ship: true, CanUpgrade: true,
	},
	WarSun: {
		Type: WarSun, Name: "War Sun", Level: 1, Combat: 3, CombatDice: 3,
		Bombardment: 3, BombardmentDice: 3, Sustain: true, Casualty: 90, Ship: true,
	},
	Flagship: {
		Type: Flagship, Name: "Flagship", Level: 1, Combat: 7, CombatDice: 2,
		Sustain: true, Casualty: 80, Ship: true,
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
		Casualty: 50, Ship: true, CanUpgrade: true,
	},
	Carrier: {
		Type: Carrier, Name: "Carrier", Level: 2, Combat: 9, CombatDice: 1,
		Sustain: true, Casualty: 60, Ship: true, CanUpgrade: true,
	},
	Dreadnought: {
		Type: Dreadnought, Name: "Dreadnought", Level: 2, Combat: 5, CombatDice: 1,
		Bombardment: 5, BombardmentDice: 1, Sustain: true, Casualty: 70, Ship: true, CanUpgrade: true,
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

type Force struct {
	Name         string
	Faction      string
	Units        map[UnitType]int
	Upgrades     map[UnitType]bool
	Modifiers    []string
	Technologies []string
}

type Battle struct {
	Attacker        Force
	Defender        Force
	Invade          bool
	PlanetaryShield bool
}

type Die struct {
	Unit   UnitType
	Value  int
	Target int
	Hit    bool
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

type Phase struct {
	Name        string
	Description string
	Attacker    PhaseSide
	Defender    PhaseSide
}

type Result struct {
	SpaceWinner   string
	PlanetWinner  string
	Phases        []Phase
	AttackerUnits map[UnitType]int
	DefenderUnits map[UnitType]int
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
	return nil
}

func cloneUnits(units map[UnitType]int) map[UnitType]int {
	cloned := make(map[UnitType]int, len(units))
	for unit, count := range units {
		cloned[unit] = count
	}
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

func sortedUnitTypes(force Force, units map[UnitType]int, eligible func(UnitProfile) bool) []UnitType {
	types := make([]UnitType, 0, len(units))
	for unit, count := range units {
		if count > 0 && eligible(Profile(force, unit)) {
			types = append(types, unit)
		}
	}
	sort.Slice(types, func(i, j int) bool {
		return Profile(force, types[i]).Casualty < Profile(force, types[j]).Casualty
	})
	return types
}
