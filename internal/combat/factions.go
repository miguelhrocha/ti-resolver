package combat

import (
	"sort"
	"strconv"
	"strings"
)

// FlagshipProfile describes a faction's unique flagship. Every flagship costs 8 resources and
// has Sustain Damage, so only the values that differ between factions are stored here.
type FlagshipProfile struct {
	Name            string
	Combat          int
	CombatDice      int
	AntiFighter     int
	AntiFighterDice int
	SpaceCannon     int
	SpaceCannonDice int
	Bombardment     int
	BombardmentDice int
	// Capacity is the flagship's own capacity. Most flagships carry 3; the exceptions
	// are set explicitly on the factions that have them.
	Capacity int
	Ability  string
	// Modelled reports whether the engine implements the flagship's special ability.
	Modelled bool
}

// Stats renders the flagship's combat line for the interface.
func (f FlagshipProfile) Stats() string {
	if f.Name == "" {
		return ""
	}
	parts := []string{formatRoll("Combat", f.Combat, f.CombatDice)}
	if f.AntiFighter > 0 {
		parts = append(parts, formatRoll("AFB", f.AntiFighter, f.AntiFighterDice))
	}
	if f.SpaceCannon > 0 {
		parts = append(parts, formatRoll("Space Cannon", f.SpaceCannon, f.SpaceCannonDice))
	}
	if f.Bombardment > 0 {
		parts = append(parts, formatRoll("Bombardment", f.Bombardment, f.BombardmentDice))
	}
	parts = append(parts, "Sustain Damage")
	return strings.Join(parts, " · ")
}

func formatRoll(label string, value, dice int) string {
	roll := label + " " + strconv.Itoa(value) + "+"
	if dice > 1 {
		roll += " ×" + strconv.Itoa(dice)
	}
	return roll
}

type Faction struct {
	ID        string
	Name      string
	Expansion string
	Abilities []string
	Flagship  FlagshipProfile

	// Applied lists the combat-relevant faction abilities the engine resolves on its
	// own. Unique units are derived from unitOverride instead, so the two cannot drift.
	Applied []string

	unitOverride func(UnitProfile) UnitProfile
}

// UniqueUnits describes how a faction's units differ from the standard ones, derived
// from the override itself so this can never disagree with what the engine rolls. Both
// levels are inspected because several unique units arrive only as a technology.
func (f Faction) UniqueUnits() []string {
	if f.unitOverride == nil {
		return nil
	}
	var unique []string
	for _, unit := range UnitOrder {
		if unit == Flagship {
			continue
		}
		levels := []UnitProfile{BaseProfiles[unit]}
		if upgraded, ok := UpgradedProfiles[unit]; ok {
			levels = append(levels, upgraded)
		}
		var plain []string
		for _, profile := range levels {
			if entry := f.describeOverride(profile, false); entry != "" {
				plain = append(plain, entry)
			}
		}
		if len(plain) == 0 {
			continue
		}
		// When every level reads the same, one line says it. Otherwise each level is
		// named with its mark, so an upgrade-only unit is never claimed from the start.
		if len(plain) == len(levels) && identical(plain) {
			unique = append(unique, plain[0])
			continue
		}
		for _, profile := range levels {
			if entry := f.describeOverride(profile, true); entry != "" {
				unique = append(unique, entry)
			}
		}
	}
	return unique
}

func identical(entries []string) bool {
	for _, entry := range entries {
		if entry != entries[0] {
			return false
		}
	}
	return true
}

// describeOverride reports how one unit profile changes, or "" when it is untouched.
func (f Faction) describeOverride(base UnitProfile, withMark bool) string {
	changed := f.unitOverride(base)
	var differences []string
	if changed.Combat != base.Combat && changed.Combat > 0 {
		differences = append(differences, "combat "+strconv.Itoa(changed.Combat)+"+")
	}
	if changed.Sustain && !base.Sustain {
		differences = append(differences, "Sustain Damage")
	}
	if changed.AntiFighter != base.AntiFighter && changed.AntiFighter > 0 {
		differences = append(differences, formatRoll("AFB", changed.AntiFighter, changed.AntiFighterDice))
	}
	if (changed.Bombardment != base.Bombardment || changed.BombardmentDice != base.BombardmentDice) && changed.Bombardment > 0 {
		differences = append(differences, formatRoll("Bombardment", changed.Bombardment, changed.BombardmentDice))
	}
	if changed.SpaceCannon != base.SpaceCannon && changed.SpaceCannon > 0 {
		differences = append(differences, formatRoll("Space Cannon", changed.SpaceCannon, changed.SpaceCannonDice))
	}
	if changed.GroundForce && !base.GroundForce {
		differences = append(differences, "fights as a ground force")
	}
	if len(differences) == 0 && changed.Name == base.Name {
		return ""
	}
	mark := ""
	if withMark {
		mark = " " + levelMark(base.Level)
	}
	entry := changed.Name + mark + " replaces " + base.Name + mark
	if len(differences) > 0 {
		entry += " (" + strings.Join(differences, ", ") + ")"
	}
	return entry
}

func levelMark(level int) string {
	if level >= 2 {
		return "II"
	}
	return "I"
}

// AppliedSummary is the one-line description of the faction-wide rules the resolver
// applies on its own. Unique units are deliberately left out: the fleet rows already
// name them and show their stat line where the counts are entered, so repeating the
// list here only duplicates what the visitor can already see.
func (f Faction) AppliedSummary() string {
	return strings.Join(f.Applied, " · ")
}

const (
	baseGame = "Base"
	pok      = "PoK"
	codex    = "Codex"
)

var Factions = map[string]Faction{
	"arborec": {
		ID: "arborec", Name: "The Arborec", Expansion: baseGame,
		Abilities: []string{"Mitosis places an infantry on a controlled planet each status phase."},
		Flagship: FlagshipProfile{
			Name: "Duha Menaimon", Capacity: 5, Combat: 7, CombatDice: 2,
			Ability: "After you activate this system, you may produce up to 5 units in it.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			// Letani Warriors fight exactly like infantry; they differ only in production.
			if profile.Type == Infantry {
				profile.Name = "Letani Warrior"
			}
			return profile
		},
	},
	"argent-flight": {
		ID: "argent-flight", Name: "The Argent Flight", Expansion: pok,
		Abilities: []string{"Zeal gives an extra vote and lets destroyers be produced with any unit."},
		Flagship: FlagshipProfile{
			Name: "Quetzecoatl", Capacity: 3, Combat: 7, CombatDice: 2, Modelled: true,
			Ability: "Other players cannot use Space Cannon against your ships in this system.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			// Strike Wing Alpha fights one better than a standard destroyer at both levels
			// and, uniquely among destroyers, has capacity.
			if profile.Type == Destroyer {
				profile.Name = "Strike Wing Alpha"
				profile.Capacity = 1
				profile.Combat--
			}
			return profile
		},
	},
	"barony-of-letnev": {
		ID: "barony-of-letnev", Name: "The Barony of Letnev", Expansion: baseGame,
		Abilities: []string{"Munitions Reserves lets you re-roll dice by spending trade goods."},
		Flagship: FlagshipProfile{
			Name: "Arc Secundus", Capacity: 3, Combat: 5, CombatDice: 2, Bombardment: 5, BombardmentDice: 3,
			Ability: "Other players' units in this system lose Planetary Shield. Repairs at the start of each combat round.",
		},
	},
	"clan-of-saar": {
		ID: "clan-of-saar", Name: "The Clan of Saar", Expansion: baseGame,
		Abilities: []string{"Scavenge gains a trade good whenever you gain control of a planet."},
		Flagship: FlagshipProfile{
			Name: "Son of Ragh", Capacity: 3, Combat: 5, CombatDice: 2, AntiFighter: 6, AntiFighterDice: 4,
			Ability: "Anti-Fighter Barrage 6 (×4).",
		},
	},
	"council-keleres": {
		ID: "council-keleres", Name: "The Council Keleres", Expansion: codex,
		Abilities: []string{"The Tribunii copy another faction's starting technology and commodities."},
		Flagship: FlagshipProfile{
			Name: "Artemiris", Capacity: 6, Combat: 7, CombatDice: 2,
			Ability: "Other players must spend 2 influence to activate the system that contains this ship.",
		},
	},
	"embers-of-muaat": {
		ID: "embers-of-muaat", Name: "The Embers of Muaat", Expansion: baseGame,
		Abilities: []string{"Star Forge produces fighters and infantry from a war sun's system."},
		Flagship: FlagshipProfile{
			Name: "The Inferno", Capacity: 3, Combat: 5, CombatDice: 2,
			Ability: "Spend 1 token from your strategy pool to place a cruiser in this system.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			// The Prototype War Sun differs only in cost and movement, not in combat.
			if profile.Type == WarSun {
				profile.Name = "Prototype War Sun"
			}
			return profile
		},
	},
	"emirates-of-hacan": {
		ID: "emirates-of-hacan", Name: "The Emirates of Hacan", Expansion: baseGame,
		Abilities: []string{"Masters of Trade ignore the cost of trade agreements and deals."},
		Flagship: FlagshipProfile{
			Name: "Wrath of Kenara", Capacity: 3, Combat: 7, CombatDice: 2,
			Ability: "Spend 1 trade good during combat to apply +1 to this unit's combat rolls.",
		},
	},
	"empyrean": {
		ID: "empyrean", Name: "The Empyrean", Expansion: pok,
		Abilities: []string{"Voidborn treats nebulae as if you controlled them."},
		Flagship: FlagshipProfile{
			Name: "Dynamo", Capacity: 3, Combat: 5, CombatDice: 2,
			Ability: "Spend 2 influence to repair a unit that used Sustain Damage in this or an adjacent system.",
		},
	},
	"federation-of-sol": {
		ID: "federation-of-sol", Name: "The Federation of Sol", Expansion: baseGame,
		Abilities: []string{"Orbital Drop places 2 infantry on a controlled planet; Versatile gains an extra command token."},
		Flagship: FlagshipProfile{
			Name: "Genesis", Capacity: 12, Combat: 5, CombatDice: 2,
			Ability: "Place 1 infantry from your reinforcements in this system at the end of each status phase.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			// The Advanced Carrier is on Sol's faction sheet at both levels. It fights
			// exactly like a standard carrier and carries two more, so before capacity
			// was modelled the level I unit was indistinguishable from a plain carrier.
			// Sustain Damage arrives only with the level II technology.
			if profile.Type == Carrier {
				profile.Name = "Advanced Carrier"
				profile.Capacity += 2
				if profile.Level == 2 {
					profile.Sustain = true
				}
			}
			if profile.Type == Infantry {
				profile.Name = "Spec Ops"
				profile.Combat = profile.Combat - 1
			}
			return profile
		},
	},
	"ghosts-of-creuss": {
		ID: "ghosts-of-creuss", Name: "The Ghosts of Creuss", Expansion: baseGame,
		Abilities: []string{"Quantum Entanglement and Slipstream reshape adjacency."},
		Flagship: FlagshipProfile{
			Name: "Hil Colish", Capacity: 3, Combat: 5, CombatDice: 1,
			Ability: "This ship's system contains a delta wormhole. It can move out of systems that contain other players' ships.",
		},
	},
	"l1z1x-mindnet": {
		ID: "l1z1x-mindnet", Name: "The L1Z1X Mindnet", Expansion: baseGame,
		Abilities: []string{"Harrow bombards the planet again after each round of ground combat."},
		Applied:   []string{"Harrow repeats bombardment after every round of ground combat."},
		Flagship: FlagshipProfile{
			Name: "[0.0.1]", Capacity: 5, Combat: 5, CombatDice: 2, Modelled: true,
			Ability: "Hits produced by this ship and your dreadnoughts must be assigned to non-fighter ships if able.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			// The Super-Dreadnought is on the faction sheet at both levels and carries
			// one more than a standard dreadnought. Only the level II technology fights
			// and bombards better, so the level I unit is a capacity upgrade alone.
			if profile.Type == Dreadnought {
				profile.Name = "Super-Dreadnought"
				profile.Capacity = 2
				if profile.Level == 2 {
					profile.Combat = 4
					profile.Bombardment = 4
				}
			}
			return profile
		},
	},
	"mahact-gene-sorcerers": {
		ID: "mahact-gene-sorcerers", Name: "The Mahact Gene-Sorcerers", Expansion: pok,
		Abilities: []string{"Edict captures other players' command tokens into your fleet pool."},
		Flagship: FlagshipProfile{
			Name: "Arvicon Rex", Capacity: 3, Combat: 5, CombatDice: 2,
			Ability: "Apply +2 to this unit's combat rolls when the opponent's command token is not in your fleet pool.",
		},
	},
	"mentak-coalition": {
		ID: "mentak-coalition", Name: "The Mentak Coalition", Expansion: baseGame,
		Abilities: []string{"Ambush fires up to 2 cruisers or destroyers at the start of space combat."},
		Applied:   []string{"Ambush fires up to 2 cruisers or destroyers before the first round."},
		Flagship: FlagshipProfile{
			Name: "Fourth Moon", Capacity: 3, Combat: 7, CombatDice: 2, Modelled: true,
			Ability: "Other players' ships in this system cannot use Sustain Damage.",
		},
	},
	"naalu-collective": {
		ID: "naalu-collective", Name: "The Naalu Collective", Expansion: baseGame,
		Abilities: []string{"Telepathic and Foresight give initiative and a free retreat."},
		Flagship: FlagshipProfile{
			Name: "Matriarch", Capacity: 6, Combat: 9, CombatDice: 2,
			Ability: "Fighters in this system can participate in ground combat. They are removed if they do not survive.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			if profile.Type == Fighter {
				profile.Name = "Hybrid Crystal Fighter"
				profile.Combat = profile.Combat - 1
			}
			return profile
		},
	},
	"naaz-rokha-alliance": {
		ID: "naaz-rokha-alliance", Name: "The Naaz-Rokha Alliance", Expansion: pok,
		Abilities: []string{"Distant Suns explores planets twice while you have a mech there."},
		Flagship: FlagshipProfile{
			Name: "Visz el Vir", Capacity: 4, Combat: 9, CombatDice: 2, Modelled: true,
			Ability: "Your mechs in this system roll 1 additional die during combat.",
		},
	},
	"nekro-virus": {
		ID: "nekro-virus", Name: "The Nekro Virus", Expansion: baseGame,
		Abilities: []string{"Technological Singularity steals technology after winning combat."},
		Flagship: FlagshipProfile{
			Name: "The Alastor", Capacity: 3, Combat: 9, CombatDice: 2,
			Ability: "Your ground forces in this system participate in space combat.",
		},
	},
	"nomad": {
		ID: "nomad", Name: "The Nomad", Expansion: pok,
		Abilities: []string{"The Company keeps all three agents unlocked from the start."},
		Flagship: FlagshipProfile{
			Name: "Memoria", Capacity: 3, Combat: 7, CombatDice: 2, AntiFighter: 8, AntiFighterDice: 3,
			Ability: "Treated as adjacent to systems that contain your mechs. Anti-Fighter Barrage 8 (×3).",
		},
	},
	"sardakk-norr": {
		ID: "sardakk-norr", Name: "The Sardakk N'orr", Expansion: baseGame,
		Abilities: []string{"Unrelenting applies +1 to all combat rolls."},
		Applied:   []string{"Unrelenting adds +1 to every combat roll."},
		Flagship: FlagshipProfile{
			Name: "C'Morran N'orr", Capacity: 3, Combat: 6, CombatDice: 2, Modelled: true,
			Ability: "Apply +1 to the results of your other ships' combat rolls in this system.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			// The Exotrireme trades the standard single bombardment die for two better
			// ones. Unrelenting does not apply to bombardment, only to combat rolls.
			if profile.Type == Dreadnought {
				profile.Name = "Exotrireme"
				profile.Bombardment = 4
				profile.BombardmentDice = 2
			}
			return profile
		},
	},
	"titans-of-ul": {
		ID: "titans-of-ul", Name: "The Titans of Ul", Expansion: pok,
		Abilities: []string{"Terragenesis and Awaken turn PDS units into mobile ships."},
		Flagship: FlagshipProfile{
			Name: "Ouranos", Capacity: 3, Combat: 7, CombatDice: 2,
			Ability: "Deploy: replace 1 of your PDS in an activated system with this unit.",
		},
		unitOverride: func(profile UnitProfile) UnitProfile {
			// The Saturn Engine is a cruiser that carries: 1 at level I, where a standard
			// cruiser carries nothing, and 2 at level II, which also gains Sustain Damage.
			if profile.Type == Cruiser {
				profile.Name = "Saturn Engine"
				profile.Capacity = profile.Level
				if profile.Level == 2 {
					profile.Sustain = true
				}
			}
			if profile.Type == PDS {
				profile.Name = "Hel-Titan"
				profile.Sustain = true
				profile.CombatDice = 1
				profile.GroundForce = true
				// Hel-Titan I fights at 7, Hel-Titan II at 6.
				profile.Combat = 8 - profile.Level
			}
			return profile
		},
	},
	"universities-of-jol-nar": {
		ID: "universities-of-jol-nar", Name: "The Universities of Jol-Nar", Expansion: baseGame,
		Abilities: []string{"Fragile applies -1 to all combat rolls.", "Brilliant re-rolls technology skips."},
		Applied:   []string{"Fragile subtracts 1 from every combat roll."},
		Flagship: FlagshipProfile{
			Name: "J.N.S. Hylarim", Capacity: 3, Combat: 6, CombatDice: 2, Modelled: true,
			Ability: "Each die that rolls a natural 9 or 10 produces 2 additional hits.",
		},
	},
	"vuilraith-cabal": {
		ID: "vuilraith-cabal", Name: "The Vuil'Raith Cabal", Expansion: pok,
		Abilities: []string{"Devour captures units that are destroyed in your systems."},
		Flagship: FlagshipProfile{
			Name: "The Terror Between", Capacity: 3, Combat: 5, CombatDice: 2, Bombardment: 5, BombardmentDice: 1,
			Ability: "Capture all other non-structure units destroyed in this system, including your own.",
		},
	},
	"winnu": {
		ID: "winnu", Name: "The Winnu", Expansion: baseGame,
		Abilities: []string{"Blood Ties and Reclamation trade on the Mecatol Rex legacy."},
		Flagship: FlagshipProfile{
			Name: "Salai Sai Corian", Capacity: 3, Combat: 7, CombatDice: 1, Modelled: true,
			Ability: "This ship rolls a number of dice equal to the number of your opponent's non-fighter ships.",
		},
	},
	"xxcha-kingdom": {
		ID: "xxcha-kingdom", Name: "The Xxcha Kingdom", Expansion: baseGame,
		Abilities: []string{"Peace Accords and Quash use diplomacy instead of dice."},
		Flagship: FlagshipProfile{
			Name: "Loncarra Ssodu", Capacity: 3, Combat: 7, CombatDice: 2, SpaceCannon: 5, SpaceCannonDice: 3,
			Ability: "Space Cannon 5 (×3). It may fire into adjacent systems.",
		},
	},
	"yin-brotherhood": {
		ID: "yin-brotherhood", Name: "The Yin Brotherhood", Expansion: baseGame,
		Abilities: []string{"Indoctrination and Devotion convert and sacrifice infantry."},
		Flagship: FlagshipProfile{
			Name: "Van Hauge", Capacity: 3, Combat: 9, CombatDice: 2,
			Ability: "When this unit is destroyed, destroy all units in this system.",
		},
	},
	"yssaril-tribes": {
		ID: "yssaril-tribes", Name: "The Yssaril Tribes", Expansion: baseGame,
		Abilities: []string{"Stall Tactics and Scheming manipulate the action card hand."},
		Flagship: FlagshipProfile{
			Name: "Y'sia Y'ssrila", Capacity: 3, Combat: 5, CombatDice: 2,
			Ability: "This ship can move through systems that contain other players' ships.",
		},
	},
}

// SortedFactions lists every faction alphabetically, ignoring a leading "The".
func SortedFactions() []Faction {
	factions := make([]Faction, 0, len(Factions))
	for _, faction := range Factions {
		factions = append(factions, faction)
	}
	sort.Slice(factions, func(i, j int) bool {
		return sortName(factions[i].Name) < sortName(factions[j].Name)
	})
	return factions
}

func sortName(name string) string {
	return strings.ToLower(strings.TrimPrefix(name, "The "))
}

// flagshipOf returns the flagship of a force's faction, if it has one.
func flagshipOf(force Force) (FlagshipProfile, bool) {
	faction, ok := Factions[force.Faction]
	if !ok || faction.Flagship.Name == "" {
		return FlagshipProfile{}, false
	}
	return faction.Flagship, true
}

// hasFlagship reports whether a live unit map still contains the faction's flagship.
func hasFlagship(force Force, units map[UnitType]int) bool {
	if _, ok := flagshipOf(force); !ok {
		return false
	}
	return units[Flagship] > 0
}
