package combat

import (
	"math/rand"
	"sort"
	"strings"
	"testing"
)

func TestProfilesDefaultToLevelOne(t *testing.T) {
	force := Force{Upgrades: map[UnitType]bool{}}
	if got := Profile(force, Fighter); got.Level != 1 || got.Combat != 9 {
		t.Fatalf("base fighter = %#v, want level I combat 9", got)
	}

	force.Upgrades[Fighter] = true
	if got := Profile(force, Fighter); got.Level != 2 || got.Combat != 8 {
		t.Fatalf("upgraded fighter = %#v, want level II combat 8", got)
	}
}

func TestFactionsAreSortedIgnoringLeadingThe(t *testing.T) {
	factions := SortedFactions()
	if len(factions) != len(Factions) {
		t.Fatalf("sorted factions = %d, want %d", len(factions), len(Factions))
	}
	for i := 1; i < len(factions); i++ {
		if sortName(factions[i-1].Name) > sortName(factions[i].Name) {
			t.Fatalf("%q sorted before %q", factions[i-1].Name, factions[i].Name)
		}
	}
	if factions[0].Name != "The Arborec" {
		t.Fatalf("first faction = %q, want The Arborec", factions[0].Name)
	}
}

func TestFactionUnitOverrideAppliesToUpgrades(t *testing.T) {
	titans := Force{Faction: "titans-of-ul", Upgrades: map[UnitType]bool{}}
	pds := Profile(titans, PDS)
	if !pds.Sustain || !pds.GroundForce || pds.Combat != 7 {
		t.Fatalf("Hel-Titan = %#v, want sustain, ground force, combat 7", pds)
	}

	titans.Upgrades[PDS] = true
	if got := Profile(titans, PDS); got.Combat != 6 || got.SpaceCannon != 5 {
		t.Fatalf("upgraded Hel-Titan = %#v, want combat 6 and space cannon 5", got)
	}
}

func TestAntimassDeflectorsWorsenSpaceCannon(t *testing.T) {
	shooter := newSideState(Force{Name: "PDS", Units: map[UnitType]int{PDS: 1}})
	protected := newSideState(Force{Technologies: []string{"antimass-deflectors"}})

	dice, _ := rollAbility(shooter, protected, spaceCannonAbility, 0, rand.New(rand.NewSource(1)))
	if len(dice) != 1 {
		t.Fatalf("dice = %d, want 1", len(dice))
	}
	if dice[0].Target != 7 {
		t.Fatalf("space cannon target = %d, want 7", dice[0].Target)
	}
}

func TestPlasmaScoringAddsOneDie(t *testing.T) {
	side := newSideState(Force{
		Name:         "Attacker",
		Units:        map[UnitType]int{PDS: 1},
		Technologies: []string{"plasma-scoring"},
	})

	dice, _ := rollAbility(side, newSideState(Force{}), spaceCannonAbility, 0, rand.New(rand.NewSource(2)))
	if len(dice) != 2 {
		t.Fatalf("dice = %d, want 2", len(dice))
	}
}

func TestAssaultCannonDestroysNonFighterShip(t *testing.T) {
	attacker := newSideState(Force{
		Name:         "Attacker",
		Units:        map[UnitType]int{Cruiser: 3},
		Technologies: []string{"assault-cannon"},
	})
	defender := newSideState(Force{
		Name:  "Defender",
		Units: map[UnitType]int{Fighter: 2, Dreadnought: 1},
	})

	damage := assaultCannon(&attacker, &defender)
	if damage.Destroyed[Dreadnought] != 1 {
		t.Fatalf("destroyed = %#v, want 1 dreadnought", damage.Destroyed)
	}
	if defender.units[Fighter] != 2 {
		t.Fatalf("fighters = %d, want 2 untouched", defender.units[Fighter])
	}
}

// The Assault Cannon loss must be reported against the side that lost the ship.
func TestAssaultCannonLossIsReportedForTheOpponent(t *testing.T) {
	attacker := newSideState(Force{
		Name:         "Attacker",
		Units:        map[UnitType]int{Cruiser: 3},
		Technologies: []string{"assault-cannon"},
	})
	defender := newSideState(Force{Name: "Defender", Units: map[UnitType]int{Dreadnought: 1, Fighter: 1}})
	result := &Result{}

	resolveStartOfSpaceCombat(result, &attacker, &defender, rand.New(rand.NewSource(4)))

	phase := result.Phases[0]
	if phase.Defender.Damage.Destroyed[Dreadnought] != 1 {
		t.Errorf("defender destroyed = %#v, want 1 dreadnought", phase.Defender.Damage.Destroyed)
	}
	if len(phase.Attacker.Damage.Destroyed) != 0 {
		t.Errorf("attacker destroyed = %#v, want none", phase.Attacker.Damage.Destroyed)
	}
}

func TestGravitonLaserSystemSpareFighters(t *testing.T) {
	side := newSideState(Force{Name: "Defender", Units: map[UnitType]int{Fighter: 2, Cruiser: 1}})

	damage := applyHits(&side, 1, hitOptions{eligible: isShip, priority: isNonFighterShip})
	if damage.Destroyed[Cruiser] != 1 || damage.Destroyed[Fighter] != 0 {
		t.Fatalf("destroyed = %#v, want the cruiser", damage.Destroyed)
	}
}

func TestDuraniumArmorRepairsOneUnit(t *testing.T) {
	side := newSideState(Force{
		Name:         "Defender",
		Units:        map[UnitType]int{Dreadnought: 1, Carrier: 1},
		Upgrades:     map[UnitType]bool{Carrier: true},
		Technologies: []string{"duranium-armor"},
	})
	side.damaged[Carrier] = 1

	damage := applyHits(&side, 1, hitOptions{eligible: isShip, allowSustain: true})
	repairWithDuraniumArmor(&side, &damage)

	if damage.Sustained[Dreadnought] != 1 {
		t.Fatalf("sustained = %#v, want the dreadnought", damage.Sustained)
	}
	if damage.Repaired[Carrier] != 1 || side.damaged[Carrier] != 0 {
		t.Fatalf("repaired = %#v, damaged carrier = %d", damage.Repaired, side.damaged[Carrier])
	}
}

func TestX89BacterialWeaponClearsThePlanet(t *testing.T) {
	attacker := newSideState(Force{
		Name:         "Attacker",
		Units:        map[UnitType]int{WarSun: 1},
		Technologies: []string{"x-89-bacterial-weapon"},
	})
	defender := newSideState(Force{Name: "Defender", Units: map[UnitType]int{Infantry: 6}})
	result := &Result{}

	resolveBombardment(result, &attacker, &defender, false, "Invasion · Bombardment", rand.New(rand.NewSource(3)))

	if defender.units[Infantry] != 0 {
		t.Fatalf("surviving infantry = %d, want 0", defender.units[Infantry])
	}
}

func TestResolveIncludesSpaceAndInvasionStages(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:     "Attacker",
			Faction:  "sardakk-norr",
			Units:    map[UnitType]int{WarSun: 1, Infantry: 3, Mech: 1},
			Upgrades: map[UnitType]bool{},
		},
		Defender: Force{
			Name:     "Defender",
			Faction:  "universities-of-jol-nar",
			Units:    map[UnitType]int{Fighter: 1, Infantry: 2, PDS: 1},
			Upgrades: map[UnitType]bool{},
		},
		Invade:          true,
		PlanetaryShield: true,
	}

	result, err := Resolve(battle, rand.New(rand.NewSource(1)))
	if err != nil {
		t.Fatal(err)
	}
	required := []string{
		"Space Cannon Offense",
		"Start of Space Combat",
		"Anti-Fighter Barrage",
		"Invasion · Bombardment",
		"Invasion · Commit Ground Forces",
		"Invasion · Space Cannon Defense",
		"Invasion · Establish Control",
	}
	for _, name := range required {
		if !hasPhase(result.Phases, name) {
			t.Errorf("missing phase %q", name)
		}
	}
}

func TestResolveRejectsUnknownFactionAndTechnology(t *testing.T) {
	base := Force{Name: "Attacker", Units: map[UnitType]int{Fighter: 1}}

	unknownFaction := base
	unknownFaction.Faction = "not-a-faction"
	if err := unknownFaction.Validate(); err == nil {
		t.Error("expected an error for an unknown faction")
	}

	unknownTech := base
	unknownTech.Technologies = []string{"not-a-technology"}
	if err := unknownTech.Validate(); err == nil {
		t.Error("expected an error for an unknown technology")
	}
}

func TestFourthMoonPreventsShipSustain(t *testing.T) {
	side := newSideState(Force{Name: "Defender", Units: map[UnitType]int{Dreadnought: 1}})

	damage := applyHits(&side, 1, hitOptions{
		eligible:       isShip,
		allowSustain:   true,
		sustainBlocked: func(UnitType) bool { return true },
	})
	if damage.Destroyed[Dreadnought] != 1 {
		t.Fatalf("destroyed dreadnoughts = %d, want 1", damage.Destroyed[Dreadnought])
	}
}

func TestShieldsHoldingIsUsedOnce(t *testing.T) {
	side := newSideState(Force{
		Name:      "Defender",
		Units:     map[UnitType]int{Fighter: 4},
		Modifiers: []string{"shields-holding"},
	})
	options := hitOptions{eligible: isShip, allowShields: true}

	first := applyHits(&side, 2, options)
	second := applyHits(&side, 2, options)
	if first.Cancelled != 2 {
		t.Fatalf("first cancellation = %d, want 2", first.Cancelled)
	}
	if second.Destroyed[Fighter] != 2 {
		t.Fatalf("second destroyed fighters = %d, want 2", second.Destroyed[Fighter])
	}
}

func hasPhase(phases []Phase, name string) bool {
	for _, phase := range phases {
		if phase.Name == name {
			return true
		}
	}
	return false
}

func TestFlagshipProfileFollowsFaction(t *testing.T) {
	generic := Profile(Force{}, Flagship)
	if generic.Name != "Flagship" || generic.Combat != 7 || generic.CombatDice != 2 {
		t.Fatalf("generic flagship = %#v", generic)
	}

	saar := Profile(Force{Faction: "clan-of-saar"}, Flagship)
	if saar.Name != "Son of Ragh" || saar.Combat != 5 || saar.CombatDice != 2 {
		t.Fatalf("Son of Ragh = %#v", saar)
	}
	if saar.AntiFighter != 6 || saar.AntiFighterDice != 4 {
		t.Fatalf("Son of Ragh barrage = %d (x%d), want 6 (x4)", saar.AntiFighter, saar.AntiFighterDice)
	}

	xxcha := Profile(Force{Faction: "xxcha-kingdom"}, Flagship)
	if xxcha.SpaceCannon != 5 || xxcha.SpaceCannonDice != 3 {
		t.Fatalf("Loncarra Ssodu space cannon = %d (x%d), want 5 (x3)", xxcha.SpaceCannon, xxcha.SpaceCannonDice)
	}
	if !xxcha.Sustain {
		t.Fatal("every flagship has Sustain Damage")
	}
}

func TestEveryFactionHasAFlagship(t *testing.T) {
	for id, faction := range Factions {
		if faction.Flagship.Name == "" {
			t.Errorf("%s has no flagship", id)
			continue
		}
		if faction.Flagship.Combat == 0 || faction.Flagship.CombatDice == 0 {
			t.Errorf("%s flagship %q has no combat roll", id, faction.Flagship.Name)
		}
		if !strings.Contains(faction.Flagship.Stats(), "Sustain Damage") {
			t.Errorf("%s flagship stats = %q, want Sustain Damage", id, faction.Flagship.Stats())
		}
	}
}

func TestCMorranNorrBoostsOtherShipsOnlyWhileTheFlagshipSurvives(t *testing.T) {
	force := Force{Faction: "sardakk-norr", Units: map[UnitType]int{Cruiser: 1, Flagship: 1}}
	side := newSideState(force)

	// Unrelenting (+1) and C'Morran N'orr (+1) both apply to the cruiser.
	if bonus := rollBonus(side, Cruiser, 1); bonus != 2 {
		t.Fatalf("cruiser bonus with flagship = %d, want 2", bonus)
	}
	if bonus := rollBonus(side, Flagship, 1); bonus != 1 {
		t.Fatalf("flagship bonus = %d, want 1", bonus)
	}

	side.units[Flagship] = 0
	if bonus := rollBonus(side, Cruiser, 1); bonus != 1 {
		t.Fatalf("cruiser bonus after the flagship dies = %d, want 1", bonus)
	}
}

func TestFourthMoonStopsOpposingShipsFromSustaining(t *testing.T) {
	mentak := newSideState(Force{Faction: "mentak-coalition", Units: map[UnitType]int{Flagship: 1}})
	target := newSideState(Force{Name: "Target", Units: map[UnitType]int{Dreadnought: 1}})

	damage := applyHits(&target, 1, hitOptions{
		eligible: isShip, allowSustain: true, sustainBlocked: blocksShipSustain(mentak),
	})
	if damage.Destroyed[Dreadnought] != 1 || damage.Sustained[Dreadnought] != 0 {
		t.Fatalf("damage = %#v, want the dreadnought destroyed", damage)
	}

	mentak.units[Flagship] = 0
	survivor := newSideState(Force{Name: "Target", Units: map[UnitType]int{Dreadnought: 1}})
	damage = applyHits(&survivor, 1, hitOptions{
		eligible: isShip, allowSustain: true, sustainBlocked: blocksShipSustain(mentak),
	})
	if damage.Sustained[Dreadnought] != 1 {
		t.Fatalf("damage = %#v, want the dreadnought to sustain", damage)
	}
}

func TestSalaiSaiCorianRollsOneDiePerOpposingNonFighterShip(t *testing.T) {
	winnu := newSideState(Force{Faction: "winnu", Units: map[UnitType]int{Flagship: 1}})
	opponent := newSideState(Force{Units: map[UnitType]int{Cruiser: 3, Fighter: 4}})

	dice, _ := rollAbility(winnu, opponent, combatAbility, 1, rand.New(rand.NewSource(3)))
	if len(dice) != 3 {
		t.Fatalf("dice = %d, want 3", len(dice))
	}
}

func TestHylarimTurnsNaturalNinesIntoExtraHits(t *testing.T) {
	jolNar := newSideState(Force{Faction: "universities-of-jol-nar", Units: map[UnitType]int{Flagship: 1}})
	opponent := newSideState(Force{Units: map[UnitType]int{Cruiser: 1}})

	dice, hits := rollAbility(jolNar, opponent, combatAbility, 1, rand.New(rand.NewSource(7)))
	expected := 0
	for _, die := range dice {
		if die.Hit {
			expected++
		}
		if die.Value >= 9 {
			expected += 2
		}
	}
	if hits != expected {
		t.Fatalf("hits = %d, want %d for dice %#v", hits, expected, dice)
	}
}

func TestQuetzecoatlDeniesSpaceCannonOffense(t *testing.T) {
	attacker := Force{Name: "Attacker", Units: map[UnitType]int{PDS: 4, Cruiser: 1}}
	defender := Force{
		Name:    "Argent",
		Faction: "argent-flight",
		Units:   map[UnitType]int{Flagship: 1, Fighter: 2},
	}

	result, err := Resolve(Battle{Attacker: attacker, Defender: defender}, rand.New(rand.NewSource(5)))
	if err != nil {
		t.Fatal(err)
	}
	phase := result.Phases[0]
	if phase.Name != "Space Cannon Offense" {
		t.Fatalf("first phase = %q", phase.Name)
	}
	if len(phase.Attacker.Dice) != 0 {
		t.Fatalf("attacker rolled %d space cannon dice, want 0", len(phase.Attacker.Dice))
	}
	if !strings.Contains(phase.Description, "Quetzecoatl") {
		t.Fatalf("description = %q, want it to mention Quetzecoatl", phase.Description)
	}
}

func TestViszElVirAddsADieToEveryMech(t *testing.T) {
	side := newSideState(Force{
		Faction: "naaz-rokha-alliance",
		Units:   map[UnitType]int{Mech: 2, Flagship: 1},
	})

	dice, _ := rollGroundCombat(side, 1, rand.New(rand.NewSource(9)))
	if len(dice) != 4 {
		t.Fatalf("mech dice = %d, want 4", len(dice))
	}

	side.units[Flagship] = 0
	dice, _ = rollGroundCombat(side, 1, rand.New(rand.NewSource(9)))
	if len(dice) != 2 {
		t.Fatalf("mech dice without the flagship = %d, want 2", len(dice))
	}
}

// TestEveryFactionPairingResolves guards the faction and flagship hooks against panics,
// stalemates, and unassigned hits across the whole catalog.
func TestEveryFactionPairingResolves(t *testing.T) {
	units := map[UnitType]int{
		Fighter: 2, Destroyer: 1, Cruiser: 1, Carrier: 1,
		Dreadnought: 1, Flagship: 1, WarSun: 1,
		Infantry: 2, Mech: 1, PDS: 1,
	}
	ids := make([]string, 0, len(Factions))
	for id := range Factions {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, attackerID := range ids {
		for _, defenderID := range ids {
			battle := Battle{
				Attacker: Force{Name: "Attacker", Faction: attackerID, Units: cloneUnits(units)},
				Defender: Force{Name: "Defender", Faction: defenderID, Units: cloneUnits(units)},
				Invade:   true,
			}
			result, err := Resolve(battle, rand.New(rand.NewSource(11)))
			if err != nil {
				t.Fatalf("%s vs %s: %v", attackerID, defenderID, err)
			}
			if result.SpaceWinner == "" {
				t.Fatalf("%s vs %s: no space winner", attackerID, defenderID)
			}
			if len(result.Phases) == 0 {
				t.Fatalf("%s vs %s: no phases", attackerID, defenderID)
			}
		}
	}
}
