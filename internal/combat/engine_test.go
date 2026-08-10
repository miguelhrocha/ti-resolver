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

// Capacity is a property of individual ships, not of carriers. Every value here comes
// from the unit's own profile, so a fleet with no carrier at all can still carry.
func TestCapacityComesFromEveryShipThatHasIt(t *testing.T) {
	plain := Force{Upgrades: map[UnitType]bool{}}
	upgraded := Force{Upgrades: map[UnitType]bool{Cruiser: true, Carrier: true, Dreadnought: true}}

	tests := []struct {
		name  string
		force Force
		unit  UnitType
		want  int
	}{
		{"a fighter carries nothing", plain, Fighter, 0},
		{"a destroyer carries nothing", plain, Destroyer, 0},
		{"a cruiser carries nothing until it is upgraded", plain, Cruiser, 0},
		{"an upgraded cruiser carries one", upgraded, Cruiser, 1},
		{"a carrier carries four", plain, Carrier, 4},
		{"an upgraded carrier carries six", upgraded, Carrier, 6},
		{"a dreadnought carries one", plain, Dreadnought, 1},
		{"the dreadnought upgrade does not add capacity", upgraded, Dreadnought, 1},
		{"a war sun carries six", plain, WarSun, 6},
		{"ground forces carry nothing", plain, Infantry, 0},
		{"a structure carries nothing", plain, PDS, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Profile(test.force, test.unit).Capacity; got != test.want {
				t.Errorf("capacity = %d, want %d", got, test.want)
			}
		})
	}
}

// Every flagship carries. Leaving one at zero would silently strand a fleet built
// around it, so all 25 are checked rather than a sample.
func TestEveryFlagshipHasCapacity(t *testing.T) {
	exceptions := map[string]int{
		"arborec": 5, "federation-of-sol": 12, "l1z1x-mindnet": 5,
		"naalu-collective": 6, "naaz-rokha-alliance": 4, "council-keleres": 6,
	}
	for id := range Factions {
		force := Force{Faction: id, Upgrades: map[UnitType]bool{}}
		profile := Profile(force, Flagship)
		want, ok := exceptions[id]
		if !ok {
			want = 3
		}
		if profile.Capacity != want {
			t.Errorf("%s flagship %q capacity = %d, want %d", id, profile.Name, profile.Capacity, want)
		}
	}
}

// A fleet without a single carrier still carries, which is the whole point of the fix.
func TestAFleetWithNoCarrierStillCarries(t *testing.T) {
	battle := Battle{
		// Two dreadnoughts carry one each, so both infantry have room.
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Dreadnought: 2, Infantry: 2}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 1}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.AttackerUnits[Infantry] == 0 {
		t.Fatal("dreadnought capacity was ignored and the troops were removed")
	}
	if hasPhaseContaining(result, "Capacity") {
		t.Error("a fleet inside its capacity should not trigger a capacity phase")
	}
}

// Losing the ship that was carrying the troops strands them even though other ships
// survive. This is the case the old whole-fleet-destroyed check could not see.
func TestLosingTheOnlyShipWithCapacityStrandsTheTroops(t *testing.T) {
	battle := Battle{
		// Destroyers carry nothing, so the carrier is the only room in the fleet and
		// the casualty override makes sure it is what goes.
		Attacker: Force{
			Name:          "Attacker",
			Units:         map[UnitType]int{Carrier: 1, Destroyer: 3, Infantry: 4},
			CasualtyOrder: []UnitType{Carrier},
		},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Cruiser: 2}},
		Invade:   true,
	}

	stranded := 0
	for seed := int64(1); seed <= 200; seed++ {
		result, err := Resolve(battle, rand.New(rand.NewSource(seed)))
		if err != nil {
			t.Fatal(err)
		}
		if result.SpaceWinner != "Attacker" || result.AttackerUnits[Carrier] > 0 {
			continue
		}
		stranded++
		if result.AttackerUnits[Infantry] != 0 {
			t.Fatalf("seed %d: %d infantry survived with no capacity to hold them",
				seed, result.AttackerUnits[Infantry])
		}
		if !hasPhaseContaining(result, "Capacity") {
			t.Fatalf("seed %d: troops were stranded without a capacity phase", seed)
		}
		if hasPhaseContaining(result, "Commit Ground Forces") {
			t.Fatalf("seed %d: stranded troops were still committed to a planet", seed)
		}
	}
	if stranded == 0 {
		t.Fatal("no seed destroyed the carrier while the attacker held the space area")
	}
}

// Capacity is one shared pool, so fighters and ground forces compete for the same room.
func TestFightersAndGroundForcesShareTheSamePool(t *testing.T) {
	battle := Battle{
		// One carrier carries 4, but 3 fighters and 3 infantry want 6 places.
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Carrier: 1, Fighter: 3, Infantry: 3}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 1}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}

	phase := phaseNamed(t, result, "Capacity")
	removed := phase.Attacker.Damage.Destroyed[Fighter] + phase.Attacker.Damage.Destroyed[Infantry]
	if removed != 2 {
		t.Fatalf("removed %d units, want 2 over a capacity of 4", removed)
	}
	if left := result.AttackerUnits[Fighter] + result.AttackerUnits[Infantry]; left != 4 {
		t.Fatalf("%d units left aboard, want exactly the capacity of 4", left)
	}
	if !strings.Contains(phase.Description, "only 4 capacity") {
		t.Errorf("description = %q, want it to name the shortfall", phase.Description)
	}
}

// A fighter and an infantry share the cheapest casualty rank, and units are held in a
// map, so without a fixed tiebreak the same battle would resolve differently run to run.
// This only became reachable once capacity put both in the same pool.
func TestTiedCasualtyRanksResolveTheSameWayEveryTime(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Carrier: 1, Fighter: 3, Infantry: 3}},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 1}},
	}

	first, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 50; attempt++ {
		again, err := Resolve(battle, rand.New(rand.NewSource(4)))
		if err != nil {
			t.Fatal(err)
		}
		if again.AttackerUnits[Fighter] != first.AttackerUnits[Fighter] ||
			again.AttackerUnits[Infantry] != first.AttackerUnits[Infantry] {
			t.Fatalf("attempt %d removed %d fighters/%d infantry, first run removed %d/%d",
				attempt, again.AttackerUnits[Fighter], again.AttackerUnits[Infantry],
				first.AttackerUnits[Fighter], first.AttackerUnits[Infantry])
		}
	}
}

// The owning player chooses what to drop, so the casualty priority decides it.
func TestTheCasualtyOrderChoosesWhatCapacityRemoves(t *testing.T) {
	fleet := func(order []UnitType) Force {
		return Force{
			Name:          "Attacker",
			Units:         map[UnitType]int{Carrier: 1, Fighter: 3, Infantry: 3},
			CasualtyOrder: order,
		}
	}

	// By default the cheapest go first, and a fighter ranks at or below infantry.
	byDefault, err := Resolve(Battle{Attacker: fleet(nil), Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 1}}}, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if byDefault.AttackerUnits[Infantry] != 3 {
		t.Errorf("infantry = %d, want the 3 kept by default", byDefault.AttackerUnits[Infantry])
	}

	// Asking to lose infantry first has to reverse that.
	overridden, err := Resolve(
		Battle{Attacker: fleet([]UnitType{Infantry}), Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 1}}},
		rand.New(rand.NewSource(4)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if overridden.AttackerUnits[Infantry] != 1 {
		t.Errorf("infantry = %d, want 1 after losing 2 to the override", overridden.AttackerUnits[Infantry])
	}
	if overridden.AttackerUnits[Fighter] != 3 {
		t.Errorf("fighters = %d, want all 3 protected by the override", overridden.AttackerUnits[Fighter])
	}
}

// Ground forces on a planet are exempt, but the fighters overhead are not.
func TestAGarrisonIsExemptButItsFightersAreNot(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{WarSun: 3}},
		// The defender holds the planet, so only its 2 fighters need room and it has none.
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Fighter: 2, Infantry: 5}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	if result.DefenderUnits[Infantry] != 5 {
		t.Errorf("garrison = %d, want all 5 exempt on the planet", result.DefenderUnits[Infantry])
	}
	if result.DefenderUnits[Fighter] != 0 {
		t.Errorf("fighters = %d, want 0: nothing was left to carry them", result.DefenderUnits[Fighter])
	}
}

// The four faction ships that carry a different amount from the unit they replace.
func TestFactionShipsWithNonStandardCapacity(t *testing.T) {
	tests := []struct {
		faction  string
		unit     UnitType
		upgraded bool
		want     int
	}{
		{"federation-of-sol", Carrier, false, 6},
		{"federation-of-sol", Carrier, true, 8},
		{"titans-of-ul", Cruiser, false, 1},
		{"titans-of-ul", Cruiser, true, 2},
		{"argent-flight", Destroyer, false, 1},
		{"argent-flight", Destroyer, true, 1},
		{"l1z1x-mindnet", Dreadnought, false, 2},
		{"l1z1x-mindnet", Dreadnought, true, 2},
		// Units that keep the capacity of what they replace.
		{"sardakk-norr", Dreadnought, false, 1},
		{"embers-of-muaat", WarSun, false, 6},
		{"naalu-collective", Fighter, false, 0},
	}
	for _, test := range tests {
		force := Force{Faction: test.faction, Upgrades: map[UnitType]bool{test.unit: test.upgraded}}
		profile := Profile(force, test.unit)
		if profile.Capacity != test.want {
			t.Errorf("%s %s capacity = %d, want %d", test.faction, profile.Name, profile.Capacity, test.want)
		}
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
	if !strings.Contains(phase.Description, "no ships left with capacity") {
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
		// The Advanced Carrier is on Sol's faction sheet at both levels: it fights like a
		// standard carrier and is told apart by capacity alone until the II upgrade.
		{faction: "federation-of-sol", unit: Carrier, name: "Advanced Carrier", combat: 9, sustain: false,
			check: func(t *testing.T, profile UnitProfile) {
				if profile.Capacity != 6 {
					t.Errorf("Advanced Carrier I capacity = %d, want 6", profile.Capacity)
				}
			}},
		{faction: "federation-of-sol", unit: Carrier, upgraded: true, name: "Advanced Carrier", combat: 9, sustain: true,
			check: func(t *testing.T, profile UnitProfile) {
				if profile.Capacity != 8 {
					t.Errorf("Advanced Carrier II capacity = %d, want 8", profile.Capacity)
				}
			}},
		{faction: "federation-of-sol", unit: Infantry, name: "Spec Ops", combat: 7},
		{faction: "federation-of-sol", unit: Infantry, upgraded: true, name: "Spec Ops", combat: 6},

		// The Super-Dreadnought carries 2 where a standard dreadnought carries 1, at both
		// levels; only the level II technology fights and bombards better.
		{faction: "l1z1x-mindnet", unit: Dreadnought, name: "Super-Dreadnought", combat: 5, sustain: true,
			check: func(t *testing.T, profile UnitProfile) {
				if profile.Capacity != 2 {
					t.Errorf("Super-Dreadnought I capacity = %d, want 2", profile.Capacity)
				}
				if profile.Bombardment != 5 {
					t.Errorf("Super-Dreadnought I bombardment = %d+, want the standard 5+", profile.Bombardment)
				}
			}},
		{faction: "l1z1x-mindnet", unit: Dreadnought, upgraded: true, name: "Super-Dreadnought", combat: 4, sustain: true,
			check: func(t *testing.T, p UnitProfile) {
				if p.Bombardment != 4 || p.BombardmentDice != 1 {
					t.Errorf("Super-Dreadnought II bombardment = %d+ x%d, want 4+ x1", p.Bombardment, p.BombardmentDice)
				}
				if p.Capacity != 2 {
					t.Errorf("Super-Dreadnought II capacity = %d, want 2", p.Capacity)
				}
			}},

		// The Saturn Engine carries where a standard cruiser cannot: 1 at level I, where a
		// standard Cruiser I carries nothing, and 2 at level II.
		{faction: "titans-of-ul", unit: Cruiser, name: "Saturn Engine", combat: 7, sustain: false,
			check: func(t *testing.T, profile UnitProfile) {
				if profile.Capacity != 1 {
					t.Errorf("Saturn Engine I capacity = %d, want 1", profile.Capacity)
				}
			}},
		{faction: "titans-of-ul", unit: Cruiser, upgraded: true, name: "Saturn Engine", combat: 6, sustain: true,
			check: func(t *testing.T, profile UnitProfile) {
				if profile.Capacity != 2 {
					t.Errorf("Saturn Engine II capacity = %d, want 2", profile.Capacity)
				}
			}},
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
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Carrier: 1, Cruiser: 2, Infantry: 3}},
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

// ---------------------------------------------------------------- technology reporting

// effectNamed finds a reported technology in a phase, so a test can assert both that the
// card fired and that it was attributed to the right side.
func effectNamed(t *testing.T, phase Phase, name string) PhaseEffect {
	t.Helper()
	for _, effect := range phase.Effects {
		if effect.Name == name {
			return effect
		}
	}
	t.Fatalf("phase %q reported %d effects, none of them %q: %+v", phase.Name, len(phase.Effects), name, phase.Effects)
	return PhaseEffect{}
}

func hasEffect(phase Phase, name string) bool {
	for _, effect := range phase.Effects {
		if effect.Name == name {
			return true
		}
	}
	return false
}

// A technology that changed the outcome has to say so in the window where it acted.
// Without this a player sees a fleet lose ships it had no reason to lose and cannot tell
// whether the resolver applied their card at all.
func TestTechnologiesAreReportedInTheWindowTheyActed(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:         "Attacker",
			Units:        map[UnitType]int{Fighter: 3, Cruiser: 2},
			Technologies: []string{"antimass-deflectors"},
		},
		Defender: Force{
			Name:         "Defender",
			Units:        map[UnitType]int{PDS: 2, Cruiser: 1},
			Technologies: []string{"graviton-laser-system", "plasma-scoring"},
		},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}

	phase := phaseNamed(t, result, "Space Cannon Offense")
	if got := effectNamed(t, phase, "Graviton Laser System").Side; got != "Defender" {
		t.Errorf("Graviton Laser System credited to %q, want the side that owns it", got)
	}
	if got := effectNamed(t, phase, "Plasma Scoring").Side; got != "Defender" {
		t.Errorf("Plasma Scoring credited to %q, want the side that owns it", got)
	}
	// Antimass Deflectors belongs to the side being shot at, not the side rolling.
	if got := effectNamed(t, phase, "Antimass Deflectors").Side; got != "Attacker" {
		t.Errorf("Antimass Deflectors credited to %q, want the side that owns it", got)
	}
}

// Owning a card is not the same as it having done something. Graviton Laser System only
// changes anything when the target has fighters to protect and non-fighter ships to
// redirect the hits onto, and reporting it otherwise would be a lie about the roll.
func TestATechnologyThatChangedNothingIsNotReported(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 3}},
		Defender: Force{
			Name:         "Defender",
			Units:        map[UnitType]int{PDS: 2, Cruiser: 1},
			Technologies: []string{"graviton-laser-system"},
		},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(4)))
	if err != nil {
		t.Fatal(err)
	}
	phase := phaseNamed(t, result, "Space Cannon Offense")
	if hasEffect(phase, "Graviton Laser System") {
		t.Error("Graviton Laser System was reported against a fleet with no fighters, where it cannot change which unit is removed")
	}
}

// Assault Cannon destroys a ship before a single die is rolled, which is the least
// explicable loss in the log unless it is named.
func TestAssaultCannonIsNamedForTheShipItDestroys(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:         "Attacker",
			Units:        map[UnitType]int{Cruiser: 4},
			Technologies: []string{"assault-cannon"},
		},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Dreadnought: 2, Cruiser: 2}},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(1)))
	if err != nil {
		t.Fatal(err)
	}
	effect := effectNamed(t, phaseNamed(t, result, "Start of Space Combat"), "Assault Cannon")
	if effect.Side != "Attacker" {
		t.Errorf("Assault Cannon credited to %q, want Attacker", effect.Side)
	}
	if !strings.Contains(effect.Detail, "Cruiser") {
		t.Errorf("Assault Cannon detail %q does not name the ship that was destroyed", effect.Detail)
	}
}

// The card says the opponent destroys one of their own non-fighter ships, so the choice
// is theirs and their casualty priority decides it. Ignoring the override let a player
// drag Cruiser to the bottom of their list and still lose it first.
func TestAssaultCannonLetsTheOpponentChooseTheShip(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:         "Attacker",
			Units:        map[UnitType]int{Cruiser: 4},
			Technologies: []string{"assault-cannon"},
		},
		Defender: Force{
			Name:          "Defender",
			Units:         map[UnitType]int{Dreadnought: 2, Cruiser: 2},
			CasualtyOrder: []UnitType{Dreadnought, Cruiser},
		},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(1)))
	if err != nil {
		t.Fatal(err)
	}
	destroyed := phaseNamed(t, result, "Start of Space Combat").Defender.Damage.Destroyed
	if destroyed[Dreadnought] != 1 || destroyed[Cruiser] != 0 {
		t.Errorf("Assault Cannon destroyed %v, want the Dreadnought the defender ranked first", destroyed)
	}
}

// Plasma Scoring gives the extra die to one of the units that is firing. Labelling it a
// PDS was wrong for a Bombardment, where no PDS is involved at all.
func TestThePlasmaScoringDieBelongsToAFiringUnit(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:         "Attacker",
			Units:        map[UnitType]int{Dreadnought: 2, Carrier: 1, Infantry: 2},
			Technologies: []string{"plasma-scoring"},
		},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 3}},
		Invade:   true,
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(3)))
	if err != nil {
		t.Fatal(err)
	}
	phase := phaseNamed(t, result, "Bombardment")
	var bonus []Die
	for _, die := range phase.Attacker.Dice {
		if die.Bonus {
			bonus = append(bonus, die)
		}
	}
	if len(bonus) != 1 {
		t.Fatalf("got %d bonus dice, want exactly 1", len(bonus))
	}
	if bonus[0].Unit != Dreadnought {
		t.Errorf("the Plasma Scoring die was rolled by %s, want the Dreadnought that is bombarding", bonus[0].Unit)
	}
	if !hasEffect(phase, "Plasma Scoring") {
		t.Error("the Bombardment window does not report Plasma Scoring")
	}
}

// Every technology in the catalogue should be able to show itself in the log. This is a
// guard against adding an eighth card that resolves silently.
func TestEveryCombatTechnologyCanReportItself(t *testing.T) {
	covered := map[string]bool{}

	// The owner matters: the cards that key off Space Cannon can only fire for the side
	// holding the PDS, and Antimass Deflectors only reports for the side being shot at.
	for _, testCase := range []struct {
		technology     string
		phase          string
		defenderOwnsIt bool
		battle         Battle
	}{
		{"graviton-laser-system", "Space Cannon Offense", true, Battle{
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Fighter: 3, Cruiser: 2}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{PDS: 2, Cruiser: 1}},
		}},
		{"plasma-scoring", "Space Cannon Offense", true, Battle{
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 2}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{PDS: 2, Cruiser: 1}},
		}},
		{"antimass-deflectors", "Space Cannon Offense", false, Battle{
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 2}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{PDS: 2, Cruiser: 1}},
		}},
		{"assault-cannon", "Start of Space Combat", false, Battle{
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Cruiser: 4}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{Cruiser: 2}},
		}},
		{"duranium-armor", "Assign hits", false, Battle{
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Dreadnought: 3}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{Dreadnought: 3}},
		}},
		{"magen-defense-grid", "Magen Defense Grid", true, Battle{
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Carrier: 1, Infantry: 3}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 2, PDS: 1}},
			Invade:   true,
		}},
		{"x-89-bacterial-weapon", "Bombardment", false, Battle{
			Attacker: Force{Name: "Attacker", Units: map[UnitType]int{Dreadnought: 3, Carrier: 1, Infantry: 3}},
			Defender: Force{Name: "Defender", Units: map[UnitType]int{Infantry: 4}},
			Invade:   true,
		}},
	} {
		t.Run(testCase.technology, func(t *testing.T) {
			battle := testCase.battle
			if testCase.defenderOwnsIt {
				battle.Defender.Technologies = []string{testCase.technology}
			} else {
				battle.Attacker.Technologies = []string{testCase.technology}
			}

			// Seeded battles are not all alike, so look for the card across a spread of
			// them rather than tying the assertion to one lucky roll.
			for seed := int64(1); seed <= 40; seed++ {
				result, err := Resolve(battle, rand.New(rand.NewSource(seed)))
				if err != nil {
					t.Fatal(err)
				}
				for _, phase := range result.Phases {
					if strings.Contains(phase.Name, testCase.phase) && hasEffect(phase, Technologies[testCase.technology].Name) {
						return
					}
				}
			}
			t.Errorf("%s never reported itself in a %q window across 40 seeds", testCase.technology, testCase.phase)
		})
		covered[testCase.technology] = true
	}

	// Adding an eighth card should not be able to slip past this test by simply not being
	// listed above. A technology that cannot show itself in the log is invisible to the
	// player, which is the whole failure this test exists to prevent.
	for id := range Technologies {
		if !covered[id] {
			t.Errorf("%s is offered in the form but no case here proves it can report itself in the log", id)
		}
	}
}

// Antimass Deflectors is the one card reported against the side that did not roll, so it
// gets its own check that it appears whenever the opponent actually fires Space Cannon.
func TestAntimassDeflectorsIsReportedAgainstTheShooter(t *testing.T) {
	battle := Battle{
		Attacker: Force{
			Name:         "Attacker",
			Units:        map[UnitType]int{Cruiser: 2},
			Technologies: []string{"antimass-deflectors"},
		},
		Defender: Force{Name: "Defender", Units: map[UnitType]int{PDS: 2, Cruiser: 1}},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(2)))
	if err != nil {
		t.Fatal(err)
	}
	effect := effectNamed(t, phaseNamed(t, result, "Space Cannon Offense"), "Antimass Deflectors")
	if !strings.Contains(effect.Detail, "Defender") {
		t.Errorf("detail %q does not name the side whose dice were reduced", effect.Detail)
	}
}

// The log shows each window as a before and after count, and it derives the before by
// adding back what the window destroyed. That only reads as a continuous story if a
// force never changes size for any reason other than losing units: the strength one
// window ends with has to be the strength the next one starts with. A future rule that
// added or moved units without recording them as destroyed would silently make the
// running total jump.
func TestAForceOnlyEverShrinksByWhatAWindowDestroyed(t *testing.T) {
	battles := map[string]Battle{
		"space and invasion": {
			Attacker: Force{Name: "A", Units: map[UnitType]int{Dreadnought: 2, Cruiser: 2, Fighter: 4, Carrier: 1, Infantry: 3},
				Technologies: []string{"assault-cannon", "plasma-scoring"}},
			Defender: Force{Name: "D", Units: map[UnitType]int{Destroyer: 2, Fighter: 3, PDS: 2, Infantry: 3, Cruiser: 1},
				Technologies: []string{"magen-defense-grid", "duranium-armor"}},
			Invade: true,
		},
		"over capacity": {
			Attacker: Force{Name: "A", Units: map[UnitType]int{Carrier: 1, Fighter: 8, Infantry: 6}},
			Defender: Force{Name: "D", Units: map[UnitType]int{Destroyer: 2, PDS: 1, Infantry: 2}},
			Invade:   true,
		},
		"bombardment wipes the planet": {
			Attacker: Force{Name: "A", Units: map[UnitType]int{Dreadnought: 4, Carrier: 1, Infantry: 4},
				Technologies: []string{"x-89-bacterial-weapon"}},
			Defender: Force{Name: "D", Units: map[UnitType]int{Infantry: 5}},
			Invade:   true,
		},
		"retreat": {
			Attacker: Force{Name: "A", Units: map[UnitType]int{Cruiser: 3, Fighter: 2}, Retreat: Retreat{Round: 2}},
			Defender: Force{Name: "D", Units: map[UnitType]int{Dreadnought: 2, Fighter: 3}},
		},
	}

	for name, battle := range battles {
		t.Run(name, func(t *testing.T) {
			for seed := int64(0); seed < 25; seed++ {
				result, err := Resolve(battle, rand.New(rand.NewSource(seed)))
				if err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				for _, side := range []struct {
					name  string
					start map[UnitType]int
					pick  func(Phase) PhaseSide
				}{
					{"attacker", battle.Attacker.Units, func(p Phase) PhaseSide { return p.Attacker }},
					{"defender", battle.Defender.Units, func(p Phase) PhaseSide { return p.Defender }},
				} {
					// The log reads each window as "what stood here before" against "what
					// stands here now", chaining one window's survivors into the next
					// window's opening count. A force may shrink by dying or by retreating,
					// but it must never grow, and it must never destroy units it never had.
					before := side.start
					for _, phase := range result.Phases {
						current := side.pick(phase)
						for _, unit := range UnitOrder {
							was, is := before[unit], current.Remaining[unit]
							destroyed := current.Damage.Destroyed[unit]
							if is > was {
								t.Fatalf("seed %d: %s entered %q with %d %s but leaves holding %d",
									seed, side.name, phase.Name, was, unit, is)
							}
							if destroyed > was {
								t.Fatalf("seed %d: %q destroyed %d %s the %s never had (%d present)",
									seed, phase.Name, destroyed, unit, side.name, was)
							}
							if was-is < destroyed {
								t.Fatalf("seed %d: %q says the %s lost %d %s, but the count only fell from %d to %d",
									seed, phase.Name, side.name, destroyed, unit, was, is)
							}
						}
						before = current.Remaining
					}
				}
			}
		})
	}
}

func countUnitsIn(units map[UnitType]int) int {
	total := 0
	for _, count := range units {
		total += count
	}
	return total
}

// Fighter II reads "fighters in excess of your ships' capacity count against your fleet
// pool", so an upgraded fighter is never thrown overboard for want of a berth. Ground
// forces have no such clause and still have to fit.
func TestFighterIIStaysInTheSystemBeyondCapacity(t *testing.T) {
	cases := []struct {
		name          string
		units         map[UnitType]int
		wantDestroyed map[UnitType]int
	}{
		{
			name:          "more fighters than the hold can take",
			units:         map[UnitType]int{Carrier: 1, Fighter: 6},
			wantDestroyed: map[UnitType]int{},
		},
		{
			name:          "ground forces keep their berths and the fighters overflow",
			units:         map[UnitType]int{Carrier: 1, Fighter: 6, Infantry: 3},
			wantDestroyed: map[UnitType]int{},
		},
		{
			// Only the ground forces are over the line, and Fighter II does nothing for
			// them: two infantry still have to go.
			name:          "ground forces alone exceed capacity",
			units:         map[UnitType]int{Carrier: 1, Fighter: 2, Infantry: 6},
			wantDestroyed: map[UnitType]int{Infantry: 2},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			battle := Battle{
				Attacker: Force{Name: "A", Units: test.units, Upgrades: map[UnitType]bool{Fighter: true}},
				Defender: Force{Name: "D", Units: map[UnitType]int{Destroyer: 1}},
			}
			result, err := Resolve(battle, rand.New(rand.NewSource(2)))
			if err != nil {
				t.Fatal(err)
			}
			for _, phase := range result.Phases {
				if phase.Name != "After space combat · Capacity" {
					continue
				}
				for _, unit := range UnitOrder {
					if got := phase.Attacker.Damage.Destroyed[unit]; got != test.wantDestroyed[unit] {
						t.Errorf("capacity removed %d %s, want %d", got, unit, test.wantDestroyed[unit])
					}
				}
			}
		})
	}
}

// The same fleet without the upgrade must still lose the overflow, otherwise the fix
// above would have quietly switched the rule off for everyone.
func TestFightersWithoutTheUpgradeStillFallOutOfAFullHold(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "A", Units: map[UnitType]int{Carrier: 1, Fighter: 6}},
		Defender: Force{Name: "D", Units: map[UnitType]int{Destroyer: 1}},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(2)))
	if err != nil {
		t.Fatal(err)
	}
	var removed int
	for _, phase := range result.Phases {
		if phase.Name == "After space combat · Capacity" {
			removed = phase.Attacker.Damage.Destroyed[Fighter]
		}
	}
	if removed != 2 {
		t.Errorf("six fighters in a hold of four should cost 2 fighters, got %d", removed)
	}
}

// Overflowing fighters are not free: they cost fleet pool once the battle is over. Saying
// nothing would make the capacity window look like it had simply overlooked them.
func TestTheLogExplainsWhyTheExtraFightersSurvived(t *testing.T) {
	battle := Battle{
		Attacker: Force{Name: "A", Units: map[UnitType]int{Carrier: 1, Fighter: 6},
			Upgrades: map[UnitType]bool{Fighter: true}},
		Defender: Force{Name: "D", Units: map[UnitType]int{Destroyer: 1}},
	}
	result, err := Resolve(battle, rand.New(rand.NewSource(2)))
	if err != nil {
		t.Fatal(err)
	}
	var note string
	for _, phase := range result.Phases {
		if phase.Name == "After space combat · Capacity" {
			note = phase.Description
		}
	}
	if !strings.Contains(note, "fleet pool") || !strings.Contains(note, "2 Fighters") {
		t.Errorf("the capacity window should explain the two overflowing fighters, got %q", note)
	}
}

// A name that already reads as a plural must not collect a second "s". "Infantrys" and
// "PDSs" both shipped in the capacity note before this was checked.
func TestUnitCountsReadAsEnglish(t *testing.T) {
	for _, test := range []struct{ name, want string }{
		{"Fighter", "2 Fighters"},
		{"Infantry", "2 Infantry"},
		{"PDS", "2 PDS"},
		{"Spec Ops", "2 Spec Ops"},
		{"Mech", "2 Mechs"},
		{"Letani Warrior", "2 Letani Warriors"},
		{"Hel-Titan", "2 Hel-Titans"},
		{"War Sun", "2 War Suns"},
	} {
		if got := pluralUnit(test.name, 2); got != test.want {
			t.Errorf("pluralUnit(%q, 2) = %q, want %q", test.name, got, test.want)
		}
		if got := pluralUnit(test.name, 1); got != "1 "+test.name {
			t.Errorf("pluralUnit(%q, 1) = %q, want %q", test.name, got, "1 "+test.name)
		}
	}
}

// Every unit any faction can field has to survive being counted, so a future faction unit
// cannot quietly reintroduce "Infantrys".
func TestNoFactionUnitNameGainsADoubledPlural(t *testing.T) {
	for faction := range Factions {
		force := Force{Faction: faction}
		for _, unit := range UnitOrder {
			name := Profile(force, unit).Name
			counted := pluralUnit(name, 3)
			if strings.HasSuffix(counted, "ss") || strings.HasSuffix(counted, "ys") ||
				strings.HasSuffix(counted, "Ss") {
				t.Errorf("%s %s counts as %q", faction, unit, counted)
			}
		}
	}
}
