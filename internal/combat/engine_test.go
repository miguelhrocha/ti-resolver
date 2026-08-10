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

func TestLossesTallyEveryDestroyedUnit(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 3, Fighter: 2, Infantry: 2}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Cruiser: 3, Fighter: 2, Infantry: 2}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}

	for _, side := range []struct {
		name      string
		start     map[UnitType]int
		losses    map[UnitType]int
		survivors map[UnitType]int
	}{
		{"attacker", battle.Attacker.Units, result.AttackerLosses, result.AttackerUnits},
		{"defender", battle.Defender.Units, result.DefenderLosses, result.DefenderUnits},
	} {
		for unit, started := range side.start {
			if got := side.losses[unit] + side.survivors[unit]; got != started {
				t.Errorf("%s %s: %d lost + %d survived = %d, want %d",
					side.name, unit, side.losses[unit], side.survivors[unit], got, started)
			}
		}
	}

	total := 0
	for _, count := range result.AttackerLosses {
		total += count
	}
	for _, count := range result.DefenderLosses {
		total += count
	}
	if total == 0 {
		t.Fatal("expected at least one unit to be destroyed")
	}
}

func TestRetreatedShipsCountAsSurvivorsNotLosses(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:    "Attacker",
			Units:   map[UnitType]int{Carrier: 2, Fighter: 3, Infantry: 2},
			Retreat: Retreat{Round: 1},
		},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Dreadnought: 2}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(6)))
	if err != nil {
		t.Fatal(err)
	}

	if result.Retreated != "Attacker" {
		t.Fatalf("retreated = %q, want Attacker", result.Retreated)
	}
	if result.SpaceWinner != "Defender" {
		t.Fatalf("space winner = %q, want Defender", result.SpaceWinner)
	}
	if countShips := result.AttackerUnits[Carrier] + result.AttackerUnits[Fighter]; countShips != 0 {
		t.Fatalf("retreating ships remained in the system: %d", countShips)
	}
	// Ships that withdrew are not destroyed, so they must not appear as losses.
	survivingCarriers := 2 - result.AttackerLosses[Carrier]
	if survivingCarriers < 1 {
		t.Fatalf("carriers lost = %d, want fewer than 2", result.AttackerLosses[Carrier])
	}

	var retreatPhase Phase
	for _, phase := range result.Phases {
		if strings.Contains(phase.Name, "Retreat") && strings.Contains(phase.Description, "retreats with") {
			retreatPhase = phase
		}
	}
	if retreatPhase.Name == "" {
		t.Fatal("expected a retreat phase describing the withdrawal")
	}
	last := result.Phases[len(result.Phases)-1]
	if !strings.Contains(last.Description, "attacker retreated") {
		t.Fatalf("last phase = %q / %q, want the invasion to be skipped because of the retreat", last.Name, last.Description)
	}
}

func TestDefenderRetreatBlocksTheAttackerAnnouncement(t *testing.T) {
	attacker, defender := "Attacker", "Defender"
	// Carriers hit on 9+ and there are far more of them than possible hits in one round,
	// so both fleets are guaranteed to still be in the system at the Retreat step.
	both := Battle{
		Attacker: Force{Name: attacker, Units: map[UnitType]int{Carrier: 20}, Retreat: Retreat{Round: 1}},
		Defender: Force{Name: defender, Units: map[UnitType]int{Carrier: 20}, Retreat: Retreat{Round: 1}},
	}
	result, err := Resolve(both, rand.New(rand.NewSource(8)))
	if err != nil {
		t.Fatal(err)
	}
	if result.Retreated != defender {
		t.Fatalf("retreated = %q, want the defender to announce first", result.Retreated)
	}
	if result.SpaceWinner != attacker {
		t.Fatalf("space winner = %q, want %q", result.SpaceWinner, attacker)
	}
}

// phaseNamed finds the phase whose name contains the given fragment.
func phaseNamed(t *testing.T, result Result, fragment string) Phase {
	t.Helper()
	for _, phase := range result.Phases {
		if strings.Contains(phase.Name, fragment) {
			return phase
		}
	}
	t.Fatalf("no phase named %q in %d phases", fragment, len(result.Phases))
	return Phase{}
}

// hasPhaseContaining reports whether any phase name contains the fragment. It matches on
// a substring, unlike hasPhase, so a whole run such as "Ground combat" can be asserted
// absent without naming every round.
func hasPhaseContaining(result Result, fragment string) bool {
	for _, phase := range result.Phases {
		if strings.Contains(phase.Name, fragment) {
			return true
		}
	}
	return false
}

// An invasion is a landing. Clearing the space area with a fleet carrying no ground
// forces leaves nothing to land, so the whole invasion sequence is skipped rather than
// rolled out as bombardment, space cannon defense and control over an empty planet.
func TestAnInvasionWithNothingToLandIsSkipped(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 3}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Carrier: 1, Infantry: 2}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.SpaceWinner != "Attacker" {
		t.Fatalf("space winner = %q, want Attacker: the test needs a won space combat", result.SpaceWinner)
	}

	phase := phaseNamed(t, result, "Invasion · skipped")
	if !strings.Contains(phase.Description, "no ground forces") {
		t.Errorf("description = %q, want it to say there is nothing to commit", phase.Description)
	}
	for _, absent := range []string{"Bombardment", "Commit Ground Forces", "Space Cannon Defense", "Ground combat", "Establish Control"} {
		if hasPhaseContaining(result, absent) {
			t.Errorf("a skipped invasion still produced a %q phase", absent)
		}
	}
	if result.PlanetWinner != "" {
		t.Errorf("planet winner = %q, want nobody: the planet was never contested", result.PlanetWinner)
	}
	// The defending garrison is untouched, so the planet stays exactly as it was.
	if result.DefenderUnits[Infantry] != 2 {
		t.Errorf("defending infantry = %d, want 2 left alone", result.DefenderUnits[Infantry])
	}
}

// The skip decision has to read the state left after space combat, not the fleet that
// entered, because ground forces are destroyed with the fleet carrying them. Rather than
// hunt for one seed, this walks a wide range of them and holds the invariant on every
// outcome: an invasion runs exactly when the attacker still has something to commit.
func TestTheInvasionCheckReadsThePostCombatFleet(t *testing.T) {
	skipped, invaded := 0, 0
	for seed := int64(1); seed <= 200; seed++ {
		battle := Battle{
			// A close fight, so the seeds produce both outcomes: the attacker sometimes
			// takes the space area with its troops and sometimes loses the whole fleet.
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Carrier: 1, Destroyer: 2, Infantry: 3}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{Cruiser: 2, Destroyer: 1}},
			Invade:   true,
		}
		result, err := Resolve(battle, rand.New(rand.NewSource(seed)))
		if err != nil {
			t.Fatal(err)
		}

		wonSpace := result.SpaceWinner == "Attacker"
		landing := result.AttackerUnits[Infantry] > 0
		switch {
		case wonSpace && landing:
			invaded++
			if hasPhaseContaining(result, "Invasion · skipped") {
				t.Fatalf("seed %d: the attacker held the space area with troops aboard but did not invade", seed)
			}
		default:
			skipped++
			if !hasPhaseContaining(result, "Invasion · skipped") {
				t.Fatalf("seed %d: an invasion ran with space winner %q and %d infantry left",
					seed, result.SpaceWinner, result.AttackerUnits[Infantry])
			}
			if hasPhaseContaining(result, "Commit Ground Forces") {
				t.Fatalf("seed %d: ground forces were committed after a skipped invasion", seed)
			}
		}
	}
	// A run that only ever produced one outcome would pass without testing anything.
	if skipped == 0 || invaded == 0 {
		t.Fatalf("outcomes were one-sided: %d skipped, %d invaded", skipped, invaded)
	}
}

// A fleet wiped out in space takes its troops with it, so there is nothing left to land
// even though the attacker entered the system with a full complement of infantry.
func TestAWipedOutFleetLeavesNothingToInvadeWith(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Destroyer: 1, Infantry: 4}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{WarSun: 2}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.AttackerUnits[Infantry] != 0 {
		t.Fatalf("attacking infantry = %d, want 0 lost with the fleet", result.AttackerUnits[Infantry])
	}
	if hasPhaseContaining(result, "Commit Ground Forces") {
		t.Error("infantry destroyed with the fleet were still committed to a planet")
	}
	if !hasPhaseContaining(result, "Invasion · skipped") {
		t.Error("the invasion should have been skipped")
	}
}

// A single Mech is a landing force in its own right. The rule is "nothing to commit",
// not "no infantry".
func TestAMechAloneCanStillInvade(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 3, Mech: 1}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Carrier: 1, Infantry: 1}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.SpaceWinner != "Attacker" {
		t.Fatalf("space winner = %q, want Attacker", result.SpaceWinner)
	}
	if hasPhaseContaining(result, "Invasion · skipped") {
		t.Fatal("a mech was treated as nothing to commit")
	}
	if !hasPhaseContaining(result, "Commit Ground Forces") {
		t.Error("the invasion did not commit any ground forces")
	}
}

// The Titans' Hel-Titan is a structure and a ground force at once, but its own rules
// text says it cannot be transported: it defends the planet it stands on and can never
// be committed to an invasion. Counting every ground force would let it invade.
func TestAHelTitanCannotInvadeBecauseItCannotBeTransported(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Faction: "titans-of-ul", Units: map[UnitType]int{WarSun: 3, PDS: 2}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Carrier: 1, Infantry: 2}},
		Invade:   true,
	}
	// The premise: this faction really does make its PDS a ground force.
	profile := Profile(battle.Attacker, PDS)
	if !profile.GroundForce || !profile.Structure {
		t.Fatalf("Hel-Titan profile is %+v, want both a ground force and a structure", profile)
	}

	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.SpaceWinner != "Attacker" {
		t.Fatalf("space winner = %q, want Attacker", result.SpaceWinner)
	}

	phase := phaseNamed(t, result, "Invasion · skipped")
	if !strings.Contains(phase.Description, "cannot be transported") {
		t.Errorf("description = %q, want it to explain the transport restriction", phase.Description)
	}
	if hasPhaseContaining(result, "Commit Ground Forces") {
		t.Error("a Hel-Titan was committed to an invasion")
	}
}

// A defending Hel-Titan is on its own planet, so it still fights the invasion. Excluding
// structures must only apply to what the attacker can bring.
func TestADefendingHelTitanStillHoldsThePlanet(t *testing.T) {
	battle := Battle{
		// Carriers, not War Suns: Bombardment would wipe the Hel-Titans out before the
		// ground combat this test is about ever started.
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Carrier: 3, Infantry: 4}},
		Defender: Force{Name: "Defender", Faction: "titans-of-ul", Units: map[UnitType]int{PDS: 2}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.SpaceWinner != "Attacker" {
		t.Fatalf("space winner = %q, want Attacker", result.SpaceWinner)
	}
	if hasPhaseContaining(result, "Invasion · skipped") {
		t.Fatal("the attacker had infantry, so the invasion should have happened")
	}
	if !hasPhaseContaining(result, "Ground combat") {
		t.Error("a defending Hel-Titan should have to be fought on the ground")
	}
}

// The reasons are ordered: a retreat and a lost space combat both explain themselves
// better than "nothing to commit", even though a retreating fleet also has nothing left.
func TestTheReasonAnInvasionWasSkippedNamesTheRealCause(t *testing.T) {
	lost := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 1}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{WarSun: 3, Infantry: 2}},
		Invade:   true,
	}
	result, err := Resolve(lost, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if got := phaseNamed(t, result, "Invasion · skipped").Description; !strings.Contains(got, "did not win space combat") {
		t.Errorf("losing the space combat was reported as %q", got)
	}

	notAsked := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 3}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Carrier: 1}},
	}
	result, err = Resolve(notAsked, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if got := phaseNamed(t, result, "Invasion · skipped").Description; !strings.Contains(got, "not selected") {
		t.Errorf("an unasked invasion was reported as %q", got)
	}
}

func TestADestroyedFleetTakesItsGroundForcesWithIt(t *testing.T) {
	// The attacker brings troops it cannot land, and loses the fleet carrying them.
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Carrier: 1, Infantry: 4, Mech: 1}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{WarSun: 3}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.SpaceWinner != "Defender" {
		t.Fatalf("space winner = %q, want Defender", result.SpaceWinner)
	}
	if result.AttackerUnits[Infantry] != 0 || result.AttackerUnits[Mech] != 0 {
		t.Fatalf("stranded ground forces survived: %v", result.AttackerUnits)
	}
	if result.AttackerLosses[Infantry] != 4 || result.AttackerLosses[Mech] != 1 {
		t.Fatalf("losses = %v, want every ground force counted", result.AttackerLosses)
	}

	phase := phaseNamed(t, result, "Capacity")
	if phase.Attacker.Damage.Destroyed[Infantry] != 4 {
		t.Fatalf("capacity phase destroyed %d infantry, want 4", phase.Attacker.Damage.Destroyed[Infantry])
	}
	if !strings.Contains(phase.Description, "no capacity of their own") {
		t.Fatalf("description = %q, want it to explain the capacity rule", phase.Description)
	}
}

func TestDefendingGroundForcesGarrisonThePlanet(t *testing.T) {
	// The defending fleet is wiped out, but its troops are on the planet, so the
	// invasion still has to be fought.
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 3, Infantry: 4}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Carrier: 1, Infantry: 3}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.SpaceWinner != "Attacker" {
		t.Fatalf("space winner = %q, want Attacker", result.SpaceWinner)
	}
	phase := phaseNamed(t, result, "Capacity")
	if len(phase.Defender.Damage.Destroyed) != 0 {
		t.Fatalf("garrison was destroyed: %v", phase.Defender.Damage.Destroyed)
	}
	if !strings.Contains(phase.Description, "garrison the planet") {
		t.Fatalf("description = %q, want it to explain the garrison", phase.Description)
	}
	if result.PlanetWinner == "" {
		t.Fatal("the invasion must still be resolved against the garrison")
	}
}

func TestADefendingFleetWithNoPlanetLosesItsGroundForces(t *testing.T) {
	// No invasion, no shield and no PDS: nothing puts a planet under the defender, so
	// its troops are riding in the space area like anyone else's.
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 3}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Carrier: 1, Infantry: 3}},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.DefenderUnits[Infantry] != 0 {
		t.Fatalf("defender infantry = %d, want 0", result.DefenderUnits[Infantry])
	}
	if result.DefenderLosses[Infantry] != 3 {
		t.Fatalf("defender infantry losses = %d, want 3", result.DefenderLosses[Infantry])
	}
}

func TestARetreatingFleetCarriesItsGroundForcesOut(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:    "Attacker",
			Units:   map[UnitType]int{Carrier: 2, Infantry: 4},
			Retreat: Retreat{Round: 1},
		},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Dreadnought: 2}},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(6)))
	if err != nil {
		t.Fatal(err)
	}
	if result.Retreated != "Attacker" {
		t.Fatalf("retreated = %q, want Attacker", result.Retreated)
	}
	if result.AttackerUnits[Infantry] != 4 {
		t.Fatalf("infantry = %d, want all 4 to withdraw with the fleet", result.AttackerUnits[Infantry])
	}
	if result.AttackerLosses[Infantry] != 0 {
		t.Fatalf("withdrawn infantry counted as losses: %d", result.AttackerLosses[Infantry])
	}
	if phase := phaseNamed(t, result, "Capacity"); !strings.Contains(phase.Description, "leave the system with it") {
		t.Fatalf("description = %q, want it to explain the withdrawal", phase.Description)
	}
}

func TestGroundForcesThatNeverHadAFleetAreLeftAlone(t *testing.T) {
	// A side that brought no ships was not transporting anything, so there is nothing
	// for a capacity check to strand.
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 2}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 3}},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.DefenderUnits[Infantry] != 3 {
		t.Fatalf("defender infantry = %d, want 3", result.DefenderUnits[Infantry])
	}
	for _, phase := range result.Phases {
		if strings.Contains(phase.Name, "Capacity") {
			t.Fatalf("unexpected capacity phase: %q", phase.Description)
		}
	}
}

func TestAHelTitanIsNotStrandedByALostFleet(t *testing.T) {
	// The Titans' PDS counts as a ground force, but it is a structure on a planet and
	// never depended on a ship.
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 4}},
		Defender: Force{
			Name:    "Defender",
			Faction: "titans-of-ul",
			Units:   map[UnitType]int{Carrier: 1, PDS: 2},
		},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.DefenderUnits[PDS] != 2 {
		t.Fatalf("Hel-Titans = %d, want 2 to survive the loss of the fleet", result.DefenderUnits[PDS])
	}
}

func TestRetreatThresholdTriggersOnShipCount(t *testing.T) {
	side := Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 3}, Retreat: Retreat{WhenShipsAtOrBelow: 2}}
	if side.Retreat.Triggered(1, 3) {
		t.Fatal("3 ships is above the threshold of 2")
	}
	if !side.Retreat.Triggered(1, 2) {
		t.Fatal("2 ships must trigger the threshold")
	}
	if side.Retreat.Triggered(1, 0) {
		t.Fatal("a side with no ships cannot retreat")
	}

	never := Retreat{}
	if never.Planned() || never.Triggered(5, 1) {
		t.Fatal("an empty retreat plan never triggers")
	}
}

func TestCasualtyOverrideChoosesWhichUnitsDieFirst(t *testing.T) {
	units := map[UnitType]int{Fighter: 2, Cruiser: 2}

	byDefault := newSideState(Force{Name: "Default", Units: cloneUnits(units)})
	damage := applyHits(&byDefault, 2, hitOptions{eligible: isShip})
	if damage.Destroyed[Fighter] != 2 {
		t.Fatalf("default casualties = %#v, want the fighters destroyed first", damage.Destroyed)
	}

	overridden := newSideState(Force{
		Name:          "Override",
		Units:         cloneUnits(units),
		CasualtyOrder: []UnitType{Cruiser, Fighter},
	})
	damage = applyHits(&overridden, 2, hitOptions{eligible: isShip})
	if damage.Destroyed[Cruiser] != 2 || damage.Destroyed[Fighter] != 0 {
		t.Fatalf("overridden casualties = %#v, want the cruisers destroyed first", damage.Destroyed)
	}
	if overridden.units[Fighter] != 2 {
		t.Fatalf("fighters remaining = %d, want 2", overridden.units[Fighter])
	}
}

func TestCasualtyOverrideKeepsUnrankedUnitsInDefaultOrder(t *testing.T) {
	side := newSideState(Force{
		Name:          "Override",
		Units:         map[UnitType]int{Fighter: 1, Destroyer: 1, Cruiser: 1, Dreadnought: 1},
		CasualtyOrder: []UnitType{Dreadnought},
	})

	order := casualtyOrder(side, hitOptions{eligible: isShip})
	want := []UnitType{Dreadnought, Fighter, Destroyer, Cruiser}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}

func TestOpposingRestrictionsOutrankTheCasualtyOverride(t *testing.T) {
	// Graviton Laser System forces non-fighter ships to be chosen even when the owner
	// asked to lose fighters first.
	side := newSideState(Force{
		Name:          "Override",
		Units:         map[UnitType]int{Fighter: 2, Cruiser: 1},
		CasualtyOrder: []UnitType{Fighter, Cruiser},
	})

	damage := applyHits(&side, 1, hitOptions{
		eligible: isShip,
		priority: gravitonPriority(Force{Technologies: []string{"graviton-laser-system"}}),
	})
	if damage.Destroyed[Cruiser] != 1 {
		t.Fatalf("damage = %#v, want the cruiser destroyed", damage.Destroyed)
	}
}

func TestCasualtyOverrideIsValidated(t *testing.T) {
	unknown := Force{Name: "Attacker", CasualtyOrder: []UnitType{"battlecruiser"}}
	if err := unknown.Validate(); err == nil {
		t.Fatal("expected an unknown unit in the casualty order to be rejected")
	}
	duplicate := Force{Name: "Attacker", CasualtyOrder: []UnitType{Cruiser, Cruiser}}
	if err := duplicate.Validate(); err == nil {
		t.Fatal("expected a duplicated unit in the casualty order to be rejected")
	}
	badRound := Force{Name: "Attacker", Retreat: Retreat{Round: -1}}
	if err := badRound.Validate(); err == nil {
		t.Fatal("expected a negative retreat round to be rejected")
	}
}

// The Federation of Sol replaces two standard units, which is easy to break silently
// because the override is applied in Profile rather than in the engine itself.
// Every unique unit, at both levels. The level matters: several unique units only
// arrive as a technology, and claiming them from the start would inflate the fleet.
func TestFactionUniqueUnitProfiles(t *testing.T) {
	tests := []struct {
		faction  string
		unit     UnitType
		upgraded bool
		name     string
		combat   int
		sustain  bool
		check    func(*testing.T, UnitProfile)
	}{
		// Advanced Carrier II is a technology, so Sol starts with a plain carrier.
		{faction: "federation-of-sol", unit: Carrier, name: "Carrier", combat: 9, sustain: false},
		{faction: "federation-of-sol", unit: Carrier, upgraded: true, name: "Advanced Carrier", combat: 9, sustain: true},
		{faction: "federation-of-sol", unit: Infantry, name: "Spec Ops", combat: 7},
		{faction: "federation-of-sol", unit: Infantry, upgraded: true, name: "Spec Ops", combat: 6},

		// Super-Dreadnought II fights and bombards one better; the level I unit is standard.
		{faction: "l1z1x-mindnet", unit: Dreadnought, name: "Dreadnought", combat: 5, sustain: true},
		{faction: "l1z1x-mindnet", unit: Dreadnought, upgraded: true, name: "Super-Dreadnought", combat: 4, sustain: true,
			check: func(t *testing.T, p UnitProfile) {
				if p.Bombardment != 4 || p.BombardmentDice != 1 {
					t.Errorf("Super-Dreadnought II bombardment = %d+ x%d, want 4+ x1", p.Bombardment, p.BombardmentDice)
				}
			}},

		// Saturn Engine II is a technology; the Titans' starting cruiser is standard.
		{faction: "titans-of-ul", unit: Cruiser, name: "Cruiser", combat: 7, sustain: false},
		{faction: "titans-of-ul", unit: Cruiser, upgraded: true, name: "Saturn Engine", combat: 6, sustain: true},
		{faction: "titans-of-ul", unit: PDS, name: "Hel-Titan", combat: 7, sustain: true,
			check: func(t *testing.T, p UnitProfile) {
				if !p.GroundForce {
					t.Error("Hel-Titan must fight as a ground force")
				}
			}},

		{faction: "naalu-collective", unit: Fighter, name: "Hybrid Crystal Fighter", combat: 8},
		{faction: "naalu-collective", unit: Fighter, upgraded: true, name: "Hybrid Crystal Fighter", combat: 7},

		// The Exotrireme is unique from the start and trades one bombardment die for two better ones.
		{faction: "sardakk-norr", unit: Dreadnought, name: "Exotrireme", combat: 5, sustain: true,
			check: func(t *testing.T, p UnitProfile) {
				if p.Bombardment != 4 || p.BombardmentDice != 2 {
					t.Errorf("Exotrireme bombardment = %d+ x%d, want 4+ x2", p.Bombardment, p.BombardmentDice)
				}
			}},
		{faction: "sardakk-norr", unit: Dreadnought, upgraded: true, name: "Exotrireme", combat: 5, sustain: true},

		// Strike Wing Alpha fights better at both levels but barrages like a standard destroyer.
		{faction: "argent-flight", unit: Destroyer, name: "Strike Wing Alpha", combat: 8,
			check: func(t *testing.T, p UnitProfile) {
				if p.AntiFighter != 9 || p.AntiFighterDice != 2 {
					t.Errorf("Strike Wing Alpha AFB = %d+ x%d, want 9+ x2", p.AntiFighter, p.AntiFighterDice)
				}
			}},
		{faction: "argent-flight", unit: Destroyer, upgraded: true, name: "Strike Wing Alpha", combat: 7,
			check: func(t *testing.T, p UnitProfile) {
				if p.AntiFighter != 6 || p.AntiFighterDice != 3 {
					t.Errorf("Strike Wing Alpha II AFB = %d+ x%d, want 6+ x3", p.AntiFighter, p.AntiFighterDice)
				}
			}},

		// These two differ only in name; their combat profile must stay standard.
		{faction: "embers-of-muaat", unit: WarSun, name: "Prototype War Sun", combat: 3, sustain: true},
		{faction: "arborec", unit: Infantry, name: "Letani Warrior", combat: 8},
		{faction: "arborec", unit: Infantry, upgraded: true, name: "Letani Warrior", combat: 7},
	}

	for _, test := range tests {
		level := "I"
		if test.upgraded {
			level = "II"
		}
		t.Run(test.faction+"/"+string(test.unit)+"/"+level, func(t *testing.T) {
			force := Force{Faction: test.faction, Upgrades: map[UnitType]bool{test.unit: test.upgraded}}
			profile := Profile(force, test.unit)
			if profile.Name != test.name {
				t.Errorf("name = %q, want %q", profile.Name, test.name)
			}
			if profile.Combat != test.combat {
				t.Errorf("combat = %d+, want %d+", profile.Combat, test.combat)
			}
			if profile.Sustain != test.sustain {
				t.Errorf("sustain = %v, want %v", profile.Sustain, test.sustain)
			}
			if test.check != nil {
				test.check(t, profile)
			}
		})
	}
}

func TestFederationOfSolFlagship(t *testing.T) {
	sol := Force{Faction: "federation-of-sol", Upgrades: map[UnitType]bool{}}
	if got := Profile(sol, Flagship); got.Name != "Genesis" || got.Combat != 5 || got.CombatDice != 2 {
		t.Errorf("Genesis = %q combat %d x%d, want Genesis combat 5 x2", got.Name, got.Combat, got.CombatDice)
	}
}

// A faction with no override of its own must roll exactly the standard profile.
func TestFactionsWithoutOverridesUseStandardProfiles(t *testing.T) {
	plain := Force{Faction: "yin-brotherhood", Upgrades: map[UnitType]bool{}}
	for _, unit := range UnitOrder {
		if unit == Flagship {
			continue
		}
		if got, want := Profile(plain, unit), BaseProfiles[unit]; got.Name != want.Name || got.Combat != want.Combat || got.Sustain != want.Sustain {
			t.Errorf("%s = %q combat %d sustain %v, want %q combat %d sustain %v",
				unit, got.Name, got.Combat, got.Sustain, want.Name, want.Combat, want.Sustain)
		}
	}
	// Carrier II is a movement and capacity upgrade; only Sol's version sustains damage.
	upgraded := Force{Faction: "yin-brotherhood", Upgrades: map[UnitType]bool{Carrier: true}}
	if Profile(upgraded, Carrier).Sustain {
		t.Error("a standard Carrier II must not have Sustain Damage")
	}
}

// UniqueUnits drives the interface, so it has to agree with what Profile actually rolls.
func TestUniqueUnitsDescribeTheRealProfiles(t *testing.T) {
	notes := Factions["federation-of-sol"].UniqueUnits()
	joined := strings.Join(notes, " | ")
	for _, want := range []string{"Advanced Carrier II replaces Carrier II", "Sustain Damage", "Spec Ops I replaces Infantry I", "combat 7+"} {
		if !strings.Contains(joined, want) {
			t.Errorf("UniqueUnits() = %q, missing %q", joined, want)
		}
	}
	if len(Factions["yin-brotherhood"].UniqueUnits()) != 0 {
		t.Error("a faction with no unique units must report none")
	}
	// An upgrade-only unit must be named with its mark so nobody fields it from the start.
	if joined := strings.Join(Factions["titans-of-ul"].UniqueUnits(), " | "); !strings.Contains(joined, "Saturn Engine II replaces Cruiser II") {
		t.Errorf("UniqueUnits() = %q, want the Saturn Engine marked as an upgrade", joined)
	}
	// Every faction that overrides units must describe them, or the interface lies.
	for id, faction := range Factions {
		if faction.unitOverride != nil && len(faction.UniqueUnits()) == 0 {
			t.Errorf("%s overrides units but describes none", id)
		}
	}
}

// scriptedRoller returns the values it was given, in order, so a test can prove exactly
// which die each ship received rather than inferring it from a random stream.
type scriptedRoller struct {
	values []int
	next   int
}

func (r *scriptedRoller) Intn(n int) int {
	if r.next >= len(r.values) {
		return 0
	}
	value := r.values[r.next]
	r.next++
	return value - 1
}

// Every ship rolls its own die. Three cruisers must consume three separate values from
// the roller and keep them apart, never sharing one roll or collapsing to a best result.
func TestEachShipRollsItsOwnDie(t *testing.T) {
	rng := &scriptedRoller{values: []int{2, 9, 4}}
	side := newSideState(Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 3}})
	opponent := newSideState(Force{Name: "Defender", Units: map[UnitType]int{Carrier: 4}})

	dice, hits := rollAbility(side, opponent, combatAbility, 1, rng)

	if len(dice) != 3 {
		t.Fatalf("%d dice for 3 cruisers, want 3", len(dice))
	}
	if rng.next != 3 {
		t.Fatalf("%d rolls drawn for 3 cruisers, want 3", rng.next)
	}
	for i, want := range []int{2, 9, 4} {
		if dice[i].Value != want {
			t.Errorf("cruiser %d rolled %d, want %d", i+1, dice[i].Value, want)
		}
		if dice[i].Ship != i+1 {
			t.Errorf("die %d belongs to ship %d, want ship %d", i, dice[i].Ship, i+1)
		}
	}
	// Only the 9 clears a cruiser's 7, so the best roll was not shared with the others.
	if hits != 1 {
		t.Fatalf("%d hits, want 1: one good roll was applied to every ship", hits)
	}
}

// A unit that rolls several dice keeps them all under the same ship, so a War Sun's
// volley is not mistaken for three separate War Suns.
func TestMultiDiceUnitsKeepTheirDiceTogether(t *testing.T) {
	rng := &scriptedRoller{values: []int{5, 6, 7, 8, 9, 10}}
	side := newSideState(Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 2}})
	opponent := newSideState(Force{Name: "Defender", Units: map[UnitType]int{Carrier: 6}})

	dice, _ := rollAbility(side, opponent, combatAbility, 1, rng)

	if len(dice) != 6 {
		t.Fatalf("%d dice for 2 war suns at 3 dice each, want 6", len(dice))
	}
	for i, die := range dice {
		if want := i/3 + 1; die.Ship != want {
			t.Errorf("die %d (value %d) belongs to ship %d, want ship %d", i, die.Value, die.Ship, want)
		}
	}
}

// Ground forces are rolled per unit too, so the invasion log can name which infantry
// rolled which number.
func TestGroundForcesAreNumberedPerUnit(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 2, Infantry: 3}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 2}},
		Invade:   true,
	}

	result, err := Resolve(battle, rand.New(rand.NewSource(7)))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	dice := phaseNamed(t, result, "Ground combat").Attacker.Dice
	if len(dice) != 3 {
		t.Fatalf("%d dice for 3 infantry, want 3", len(dice))
	}
	for i, die := range dice {
		if die.Ship != i+1 {
			t.Errorf("die %d belongs to unit %d, want unit %d", i, die.Ship, i+1)
		}
	}
}

// The extra Plasma Scoring die is granted by the technology, not rolled by a unit, so it
// must not be attributed to a ship that never rolled it.
func TestThePlasmaScoringDieBelongsToNoShip(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 1}},
		Defender: Force{
			Name: "Defender", Units: map[UnitType]int{PDS: 2, Infantry: 1},
			Technologies: []string{"plasma-scoring"},
		},
	}

	result, err := Resolve(battle, rand.New(rand.NewSource(3)))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	dice := phaseNamed(t, result, "Space Cannon Offense").Defender.Dice
	if len(dice) != 3 {
		t.Fatalf("%d dice for 2 PDS plus plasma scoring, want 3", len(dice))
	}
	for i, die := range dice[:2] {
		if die.Ship != i+1 || die.Bonus {
			t.Errorf("PDS die %d = ship %d bonus %v, want ship %d and not a bonus", i, die.Ship, die.Bonus, i+1)
		}
	}
	if !dice[2].Bonus || dice[2].Ship != 0 {
		t.Errorf("plasma scoring die = ship %d bonus %v, want ship 0 and a bonus", dice[2].Ship, dice[2].Bonus)
	}
}

// Numbering ships must not disturb the order dice are drawn from the generator, or every
// previously shared seed would replay a different battle.
func TestShipNumberingDoesNotDisturbTheDiceStream(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 2, Cruiser: 3, Fighter: 4}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Dreadnought: 3, Fighter: 5}},
	}

	values := func() []int {
		result, err := Resolve(battle, rand.New(rand.NewSource(99)))
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		var all []int
		for _, phase := range result.Phases {
			for _, die := range append(phase.Attacker.Dice, phase.Defender.Dice...) {
				all = append(all, die.Value)
			}
		}
		return all
	}

	first, second := values(), values()
	if len(first) == 0 {
		t.Fatal("no dice were rolled")
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("die %d differs between runs of the same seed: %d then %d", i, first[i], second[i])
		}
	}
}
