package web

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	mathrand "math/rand"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/miguelhrocha/ti-resolver/internal/combat"
)

type App struct {
	templates *template.Template
	iconIndex map[string]string
	random    io.Reader
	// Assets are read, hashed and compressed once in New, so the embedded filesystems
	// themselves are not needed again after start-up.
	staticAssets map[string]staticAsset
	iconAssets   map[string]staticAsset
}

type pageData struct {
	Sides     []forceData
	Canonical string
	// SocialImage is empty unless a card image has actually been supplied. An og:image
	// pointing at a missing file is worse than none: the platforms cache the failure.
	SocialImage string
}

type forceData struct {
	Prefix         string
	Label          string
	Role           string
	Blurb          string
	ShipOrder      []combat.UnitType
	GroundOrder    []combat.UnitType
	Profiles       map[combat.UnitType]combat.UnitProfile
	Force          combat.Force
	Factions       []combat.Faction
	Technologies   []combat.Technology
	Categories     []combat.ModifierCategory
	ModifierGroups map[combat.ModifierCategory][]combat.Modifier
	CasualtyOrder  []combat.UnitType
	RetreatRounds  []int
}

// genericFlagship describes the flagship row before a faction is chosen.
const genericFlagship = "Choose a faction to load its flagship"

type resultData struct {
	Result   combat.Result
	Profiles map[combat.UnitType]combat.UnitProfile
	Seed     int64
	// Verdicts holds the outcome cards, already merged where one side won everything.
	Verdicts []verdictData
	// Factions records what each side's faction contributed, so the parts a visitor
	// still has to adjudicate by hand are stated next to the outcome they affect
	// rather than cluttering the form before anything has been rolled.
	Factions []factionNoteData
	// Sides maps a role to the faction playing it, so the battle log can say who the
	// attacker actually was instead of leaving both columns anonymous.
	Sides map[string]string
	// Log is the phase list grouped into stages for display. The engine emits one flat
	// sequence, which reads as an undifferentiated wall of near-identical rows.
	Log []stageData
}

// stageData is a run of consecutive phases that happen in the same place. Splitting the
// log this way lets the space fight and the invasion be told apart at a glance instead
// of only by reading each phase name.
type stageData struct {
	// Arena keys the colour and glyph, matching the verdict cards: space or planet.
	Arena  string
	Label  string
	Phases []phaseLineData
}

type phaseLineData struct {
	// Step is the phase's 1-based position in the whole activation, not within a stage,
	// so the numbers still describe the real order of play.
	Step        int
	Name        string
	Description string
	// Round is 0 for phases that are not part of a numbered combat round.
	Round         int
	AttackerHits  int
	DefenderHits  int
	AttackerRolls bool
	DefenderRolls bool
	Phase         combat.Phase
	// AttackerBefore and DefenderBefore are each force as it stood when the window
	// opened. They are chained from the previous window rather than derived from what
	// this one destroyed, because a force can also leave the board by retreating, and
	// units that withdrew are not casualties.
	AttackerBefore map[combat.UnitType]int
	DefenderBefore map[combat.UnitType]int
}

type factionNoteData struct {
	Side    string
	Faction string
	// Applied is empty when the faction has no automatic combat rule.
	Applied string
	// Flagship is only reported when the side actually fielded one.
	Flagship         string
	FlagshipAbility  string
	FlagshipModelled bool
}

type errorData struct {
	Title   string
	Message string
}

type unitInputData struct {
	Prefix         string
	Unit           combat.UnitType
	Group          string
	Profile        combat.UnitProfile
	UpgradeProfile combat.UnitProfile
	Count          int
	Upgraded       bool
	// Carried marks a unit that occupies capacity rather than providing it. Fighters and
	// ground forces share one pool, so the fleet readout counts them together.
	Carried bool
	// Unique marks a unit the chosen faction replaces, which is what earns it the
	// faction glyph instead of the generic one.
	Unique bool
	// Image is a URL when operator supplied artwork exists, otherwise empty and
	// IconRef names a built-in sprite.
	Image   string
	IconRef string
}

type phaseSideData struct {
	Label   string
	Faction string
	Side    combat.PhaseSide
	Names   map[combat.UnitType]string
	// Before and After are the size of this force on either side of the window, and Lost
	// is the difference. The engine reports what remains, so the strength the force went
	// in with is recovered by adding back what the window destroyed.
	BeforeUnits map[combat.UnitType]int
	Before      int
	After       int
	Lost        int
}

// verdictData renders one outcome card. Decisive marks an outcome an actual player won,
// which is what earns the crossed swords and the victory styling. Arena names the
// battlefield and drives the card's glyph and colour, so two cards sitting side by side
// are told apart by sight rather than by reading the label.
type verdictData struct {
	Label    string
	Name     string
	Faction  string
	Arena    string
	Claim    string
	Decisive bool
}

type unitListData struct {
	Units map[combat.UnitType]int
	Names map[combat.UnitType]string
}

type diceData struct {
	Groups []diceGroupData
	Names  map[combat.UnitType]string
}

// diceGroupData collects the dice one unit rolled. A unit that rolls more than one die
// per round keeps them together, so a War Sun's three dice read as one ship's volley
// rather than as three ships.
type diceGroupData struct {
	Unit  combat.UnitType
	Name  string
	Ship  int
	Label string
	Dice  []combat.Die
	Hits  int
	// Bonus marks a group granted by a technology rather than rolled by a ship in the
	// normal course of the phase, so the log can show it as a card's doing.
	Bonus bool
}

type damageData struct {
	Damage combat.Damage
	Names  map[combat.UnitType]string
}

// New builds the application. iconsFS is optional: when it contains files named
// factions/<faction-id>.<ext> or units/<unit>.<ext> those images replace the built-in
// glyphs, which lets an operator supply artwork they are licensed to use.
func New(templatesFS, staticFS, iconsFS fs.FS) (*App, error) {
	iconIndex := indexIcons(iconsFS)
	funcs := template.FuncMap{
		"factionIcon":     func(id string) string { return iconIndex["factions/"+id] },
		"unitIcon":        func(unit combat.UnitType) string { return iconIndex["units/"+string(unit)] },
		"genericFlagship": func() string { return genericFlagship },
		"lower":           strings.ToLower,
		// unitInput resolves a unit row against the force that is actually selected, so
		// the name, the statistics and the icon all come from the same engine call that
		// will roll the dice. Levels are read explicitly rather than from the force so a
		// row can show its level I profile and its level II upgrade side by side.
		"unitInput": func(prefix string, unit combat.UnitType, group string, force combat.Force) unitInputData {
			profile := combat.Profile(atLevel(force, unit, false), unit)
			upgrade := combat.Profile(atLevel(force, unit, true), unit)
			standard := combat.BaseProfiles[unit]
			unique := force.Faction != "" && (profile.Name != standard.Name || upgrade.Name != standard.Name)
			data := unitInputData{
				Prefix: prefix, Unit: unit, Group: group,
				Profile: profile, UpgradeProfile: upgrade,
				Count: force.Units[unit], Upgraded: force.Upgrades[unit],
				Carried: occupiesCapacity(profile),
				Unique:  unique,
			}
			// Faction specific artwork wins, then the faction glyph for a unique unit,
			// then the generic unit art.
			if image := iconIndex["units/"+force.Faction+"-"+string(unit)]; image != "" {
				data.Image = image
			} else if unique {
				if image := iconIndex["factions/"+force.Faction]; image != "" {
					data.Image = image
				} else {
					data.IconRef = "#f-" + force.Faction
				}
			} else if image := iconIndex["units/"+string(unit)]; image != "" {
				data.Image = image
			} else {
				data.IconRef = "#u-" + string(unit)
			}
			return data
		},
		"phaseSide": func(label, faction string, side combat.PhaseSide, names map[combat.UnitType]string, before map[combat.UnitType]int) phaseSideData {
			return phaseSideData{
				Label: label, Faction: faction, Side: side, Names: names,
				BeforeUnits: before,
				Before:      countUnits(before),
				After:       countUnits(side.Remaining),
				Lost:        countUnits(side.Damage.Destroyed),
			}
		},
		"unitDeltas": unitDeltas,
		"unitList": func(units map[combat.UnitType]int, names map[combat.UnitType]string) unitListData {
			return unitListData{Units: units, Names: names}
		},
		"diceList": func(dice []combat.Die, names map[combat.UnitType]string) diceData {
			return diceData{Groups: diceGroups(dice, names), Names: names}
		},
		"damageList": func(damage combat.Damage, names map[combat.UnitType]string) damageData {
			return damageData{Damage: damage, Names: names}
		},
		"unitCSV": func(units []combat.UnitType) string {
			ids := make([]string, 0, len(units))
			for _, unit := range units {
				ids = append(ids, string(unit))
			}
			return strings.Join(ids, ",")
		},
		"nameOf": func(names map[combat.UnitType]string, unit combat.UnitType) string {
			if name, ok := names[unit]; ok && name != "" {
				return name
			}
			return combat.BaseProfiles[unit].Name
		},
		"unitCount": func(units map[combat.UnitType]int) int {
			total := 0
			for _, count := range units {
				total += count
			}
			return total
		},
		"hasNotes": hasNotes,
		"hasDamage": func(damage combat.Damage) bool {
			if damage.Cancelled > 0 || damage.Unassigned > 0 {
				return true
			}
			for _, counts := range []map[combat.UnitType]int{damage.Destroyed, damage.Sustained, damage.Repaired} {
				for _, count := range counts {
					if count > 0 {
						return true
					}
				}
			}
			return false
		},
	}
	templates, err := template.New("").Funcs(funcs).ParseFS(templatesFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	// Compressing and hashing the assets once at startup keeps it off the request path
	// entirely: every visitor is then served bytes that are already prepared.
	staticAssets, err := precompress(staticFS)
	if err != nil {
		return nil, fmt.Errorf("prepare static assets: %w", err)
	}
	var iconAssets map[string]staticAsset
	if iconsFS != nil {
		if iconAssets, err = precompress(iconsFS); err != nil {
			return nil, fmt.Errorf("prepare icon assets: %w", err)
		}
	}

	return &App{
		templates:    templates,
		iconIndex:    iconIndex,
		random:       rand.Reader,
		staticAssets: staticAssets,
		iconAssets:   iconAssets,
	}, nil
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.index)
	mux.HandleFunc("POST /battle/resolve", a.resolve)
	mux.HandleFunc("GET /battle/units", a.unitRows)
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /robots.txt", robots)
	mux.HandleFunc("GET /sitemap.xml", sitemap)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/icon.svg", http.StatusMovedPermanently)
	})
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheable(serveStatic(a.staticAssets))))
	if a.iconAssets != nil {
		mux.Handle("GET /icons/", http.StripPrefix("/icons/", cacheable(serveStatic(a.iconAssets))))
	}
	// Static assets carry their own pre-compressed bodies, so only the rendered HTML is
	// compressed on the way out.
	return secureHeaders(compressResponses(mux))
}

// health is a cheap readiness probe, so a platform health check does not have to render
// the whole page on every poll.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, "ok")
}

// cacheable lets browsers reuse the assets between visits. Embedded files carry a zero
// modification time, so net/http can send neither Last-Modified nor an ETag and every
// visitor would otherwise re-download the stylesheet and both libraries every time. The
// window is short because the asset URLs are not fingerprinted, so a deploy has to be
// able to take effect without anyone clearing a cache.
func cacheable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		next.ServeHTTP(w, r)
	})
}

// contentSecurityPolicy is deliberately strict. The page has no inline <script> and no
// inline event handlers: all behaviour lives in static/app.js, so 'unsafe-inline' and
// 'unsafe-eval' are not needed. htmx is served from this origin rather than a CDN, so no third party
// script source has to be allowed. data: is required for the select caret, which CSS
// draws with an inline SVG.
const contentSecurityPolicy = "default-src 'none'; " +
	"script-src 'self'; " +
	"style-src 'self'; " +
	"img-src 'self' data:; " +
	"connect-src 'self'; " +
	"form-action 'self'; " +
	"base-uri 'none'; " +
	"frame-ancestors 'none'"

// secureHeaders applies defence-in-depth headers. HSTS is only sent when the request
// actually arrived over TLS, either directly or through a proxy that terminated it.
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", contentSecurityPolicy)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		if servedOverTLS(r) {
			// Browsers ignore this header on plain HTTP, so a spoofed forwarded
			// header cannot be used to lock anyone out.
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func servedOverTLS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if index := strings.IndexByte(proto, ','); index >= 0 {
		proto = proto[:index]
	}
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

// unitDeltaData is one unit type as a window changed it: how many stood at the start,
// how many remain, and how many of the difference were destroyed rather than withdrawn.
type unitDeltaData struct {
	Unit   combat.UnitType
	Name   string
	Before int
	After  int
	Lost   int
}

// Changed reports whether the window touched this unit type at all.
func (d unitDeltaData) Changed() bool { return d.Before != d.After }

type unitDeltaListData struct {
	Deltas []unitDeltaData
	// Empty is true only when there is nothing at all to show. A force that was wiped
	// out still has rows explaining what it lost, and printing "None" above them would
	// contradict the very list underneath it.
	Empty bool
}

// unitDeltas pairs what a force has left with what it started the window holding, so a
// row can read "3 Fighter, one destroyed, 2 left" instead of only showing the survivors.
// A unit type wiped out entirely is absent from Remaining, so the two maps are merged
// rather than iterating either one alone: otherwise the last of a type would vanish from
// the log in the very window that killed it.
func unitDeltas(before, after, destroyed map[combat.UnitType]int, names map[combat.UnitType]string) unitDeltaListData {
	list := unitDeltaListData{}
	for _, unit := range combat.UnitOrder {
		start, end := before[unit], after[unit]
		if start == 0 && end == 0 {
			continue
		}
		name := names[unit]
		if name == "" {
			name = combat.BaseProfiles[unit].Name
		}
		// Only count what the window actually killed. A force can also shrink by
		// retreating or by being left behind without capacity, and calling those
		// casualties would put a red minus on ships that flew away intact.
		lost := destroyed[unit]
		if fell := start - end; lost > fell {
			lost = fell
		}
		if lost < 0 {
			lost = 0
		}
		list.Deltas = append(list.Deltas, unitDeltaData{
			Unit: unit, Name: name, Before: start, After: end, Lost: lost,
		})
	}
	list.Empty = len(list.Deltas) == 0
	return list
}

// countUnits totals a unit map. Every unit on the board counts, not just ships: during
// the invasion the losses that matter are infantry, and a count that ignored them would
// stay flat through the whole ground combat.
func countUnits(units map[combat.UnitType]int) int {
	total := 0
	for _, count := range units {
		total += count
	}
	return total
}

// hasNotes reports whether anything is left to say about a window once the units it
// destroyed have been listed on their own. Without it the secondary line would render as
// an empty paragraph in every window whose only outcome was a loss.
func hasNotes(damage combat.Damage) bool {
	if damage.Cancelled > 0 || damage.Unassigned > 0 {
		return true
	}
	for _, counts := range []map[combat.UnitType]int{damage.Sustained, damage.Repaired} {
		for _, count := range counts {
			if count > 0 {
				return true
			}
		}
	}
	return false
}

// occupiesCapacity reports whether a unit takes up room in a fleet rather than providing
// it. Fighters and ground forces share a single pool, and structures are built on a
// planet, so they never ride along. This mirrors the engine's own rule so the readout in
// the form agrees with the result the engine produces.
func occupiesCapacity(profile combat.UnitProfile) bool {
	return profile.Type == combat.Fighter || (profile.GroundForce && !profile.Structure)
}

// atLevel returns a copy of the force with one unit pinned to a level, so a row can ask
// the engine for both the level I and the level II profile without disturbing the
// selections the visitor has actually made.
func atLevel(force combat.Force, unit combat.UnitType, upgraded bool) combat.Force {
	pinned := force
	pinned.Upgrades = map[combat.UnitType]bool{unit: upgraded}
	return pinned
}

// unitRows re-renders one side's unit rows for the faction now selected. It exists so
// unit names, statistics and icons keep coming from the engine rather than being
// duplicated in the browser, where they would drift from what the dice actually use.
func (a *App) unitRows(w http.ResponseWriter, r *http.Request) {
	prefix := r.URL.Query().Get("prefix")
	if prefix != "attacker" && prefix != "defender" {
		a.renderError(w, http.StatusBadRequest, "Unknown side", "That side does not exist.")
		return
	}
	force, err := parseForce(r, prefix, prefix)
	if err != nil {
		// A malformed count must not blank the fleet: keep the faction and let the
		// resolve step report the problem, which is where it can be acted on.
		force = combat.Force{
			Faction:  r.FormValue(prefix + "_faction"),
			Units:    map[combat.UnitType]int{},
			Upgrades: map[combat.UnitType]bool{},
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.templates.ExecuteTemplate(w, "unit-groups", forceData{
		Prefix:      prefix,
		ShipOrder:   combat.ShipOrder,
		GroundOrder: combat.GroundOrder,
		Profiles:    combat.BaseProfiles,
		Force:       force,
	}); err != nil {
		a.renderError(w, http.StatusInternalServerError, "Render failed", "The fleet could not be redrawn.")
	}
}

// socialImage returns the absolute URL of the share card, or an empty string when the
// deployment has not supplied one. The file is optional so the repository does not have
// to carry a large binary that most self-hosters would replace anyway.
func (a *App) socialImage(r *http.Request) string {
	if _, ok := a.staticAssets[socialImageName]; !ok {
		return ""
	}
	base := baseURL(r)
	if base == "" {
		return ""
	}
	return base + "/static/" + socialImageName
}

func (a *App) index(w http.ResponseWriter, r *http.Request) {
	base := forceData{
		ShipOrder:      combat.ShipOrder,
		GroundOrder:    combat.GroundOrder,
		Profiles:       combat.BaseProfiles,
		Force:          combat.Force{Units: map[combat.UnitType]int{}, Upgrades: map[combat.UnitType]bool{}},
		Factions:       combat.SortedFactions(),
		Technologies:   combat.SortedTechnologies(),
		Categories:     combat.ModifierCategories(),
		CasualtyOrder:  combat.CasualtyDefaultOrder(),
		RetreatRounds:  []int{1, 2, 3, 4, 5},
		ModifierGroups: combat.ModifierGroups(),
	}
	attacker := base
	attacker.Prefix = "attacker"
	attacker.Label = "Attacker"
	attacker.Role = "Active player"
	attacker.Blurb = "Moves in, shoots first in Space Cannon Offense, and commits ground forces."
	defender := base
	defender.Prefix = "defender"
	defender.Label = "Defender"
	defender.Role = "Holds the system"
	defender.Blurb = "Fires Space Cannon Defense and announces retreats before the attacker."

	if err := a.templates.ExecuteTemplate(w, "index.html", pageData{
		Sides:       []forceData{attacker, defender},
		Canonical:   canonicalURL(r),
		SocialImage: a.socialImage(r),
	}); err != nil {
		http.Error(w, "render page", http.StatusInternalServerError)
	}
}

// maxRequestBody bounds the form. The largest honest submission is a few kilobytes, so
// this only stops a client from making the server buffer something absurd.
const maxRequestBody = 64 << 10

func (a *App) resolve(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	if err := r.ParseForm(); err != nil {
		a.renderError(w, http.StatusBadRequest, "That submission could not be read",
			"The form data was malformed or too large.")
		return
	}
	battle, err := parseBattle(r)
	if err != nil {
		a.renderError(w, http.StatusBadRequest, "That battle cannot be resolved", err.Error())
		return
	}
	seed, explicit, err := parseSeed(r.FormValue("seed"))
	if err != nil {
		a.renderError(w, http.StatusBadRequest, "That battle cannot be resolved", err.Error())
		return
	}
	if !explicit {
		if seed, err = randomSeed(a.random); err != nil {
			a.renderError(w, http.StatusInternalServerError, "The dice roller failed to start",
				"A random seed could not be read. Try again, or enter a seed by hand to replay a known battle.")
			return
		}
	}
	result, err := combat.Resolve(battle, mathrand.New(mathrand.NewSource(seed)))
	if err != nil {
		a.renderError(w, http.StatusBadRequest, "That battle cannot be resolved", err.Error())
		return
	}
	if err := a.templates.ExecuteTemplate(w, "result.html", resultData{
		Result: result, Profiles: combat.BaseProfiles, Seed: seed,
		Verdicts: verdicts(result, factionsByRole(battle)),
		Factions: factionNotes(battle),
		Sides:    factionsByRole(battle),
		Log:      buildLog(result.Phases, battle),
	}); err != nil {
		http.Error(w, "render result", http.StatusInternalServerError)
	}
}

// arenaSpace and arenaPlanet key both the verdict cards and the battle log, so a stage
// in the log is tinted the same colour as the card reporting who won it.
const (
	arenaSpace  = "space"
	arenaPlanet = "planet"
)

// phaseArenas maps a phase-name prefix to where that phase happens. The engine emits one
// flat run of nearly twenty similarly worded phases, which reads as an undifferentiated
// wall; grouping by arena is what lets a reader see the space fight end and the invasion
// begin. Prefixes are matched in order, so more specific entries come first.
//
// This depends on the engine's phase names. TestEveryPhaseTheEngineEmitsIsClassified
// resolves a full activation and fails if any phase falls through, so a rename in the
// engine breaks the build rather than silently dropping a stage from the log.
var phaseArenas = []struct {
	prefix string
	arena  string
}{
	{"Start of Space Combat", arenaSpace},
	{"Space Cannon Offense", arenaSpace},
	{"Anti-Fighter Barrage", arenaSpace},
	{"Space combat", arenaSpace},
	{"After space combat", arenaSpace},
	{"Invasion", arenaPlanet},
	{"Ground combat", arenaPlanet},
}

func phaseArena(name string) string {
	for _, entry := range phaseArenas {
		if strings.HasPrefix(name, entry.prefix) {
			return entry.arena
		}
	}
	return ""
}

var stageLabels = map[string]string{
	arenaSpace:  "Space",
	arenaPlanet: "Invasion",
}

// phaseRound reads the round out of a name like "Space combat · round 2 · Assign hits".
// It returns 0 for the phases that sit outside the numbered rounds.
func phaseRound(name string) int {
	const marker = "· round "
	at := strings.Index(name, marker)
	if at < 0 {
		return 0
	}
	rest := name[at+len(marker):]
	end := strings.IndexByte(rest, ' ')
	if end < 0 {
		end = len(rest)
	}
	round, err := strconv.Atoi(rest[:end])
	if err != nil {
		return 0
	}
	return round
}

// buildLog groups consecutive phases that share an arena into one stage. Consecutive
// runs are used rather than one bucket per arena because the activation is a sequence:
// reordering it to put every space phase together would misreport the order of play.
func buildLog(phases []combat.Phase, battle combat.Battle) []stageData {
	var stages []stageData
	// The first window opens on the fleets as they were entered; every later one opens
	// on whatever the previous window left behind.
	attackerBefore, defenderBefore := battle.Attacker.Units, battle.Defender.Units
	for i, phase := range phases {
		arena := phaseArena(phase.Name)
		line := phaseLineData{
			Step:           i + 1,
			Name:           phase.Name,
			Description:    phase.Description,
			Round:          phaseRound(phase.Name),
			AttackerHits:   phase.Attacker.Hits,
			DefenderHits:   phase.Defender.Hits,
			AttackerRolls:  len(phase.Attacker.Dice) > 0,
			DefenderRolls:  len(phase.Defender.Dice) > 0,
			Phase:          phase,
			AttackerBefore: attackerBefore,
			DefenderBefore: defenderBefore,
		}
		attackerBefore, defenderBefore = phase.Attacker.Remaining, phase.Defender.Remaining
		if len(stages) == 0 || stages[len(stages)-1].Arena != arena {
			stages = append(stages, stageData{Arena: arena, Label: stageLabels[arena]})
		}
		last := &stages[len(stages)-1]
		last.Phases = append(last.Phases, line)
	}
	return stages
}

// diceGroups splits a roll into one group per ship, so a result reads "Cruiser 2 rolled
// a 9" rather than as an anonymous row of numbers. The engine emits dice in unit order
// and, within a unit, in ship order, so a single pass over the slice is enough: a group
// ends as soon as the unit or the ship index changes.
func diceGroups(dice []combat.Die, names map[combat.UnitType]string) []diceGroupData {
	var groups []diceGroupData
	for _, die := range dice {
		name := names[die.Unit]
		if name == "" {
			name = combat.BaseProfiles[die.Unit].Name
		}
		if last := len(groups) - 1; last >= 0 &&
			groups[last].Unit == die.Unit && groups[last].Ship == die.Ship && !die.Bonus {
			groups[last].Dice = append(groups[last].Dice, die)
			if die.Hit {
				groups[last].Hits++
			}
			continue
		}
		group := diceGroupData{Unit: die.Unit, Name: name, Ship: die.Ship, Dice: []combat.Die{die}}
		// A bonus die belongs to the roll, not to any one ship, so it is named for the
		// effect that granted it instead of being blamed on a unit that did not roll it.
		if die.Bonus {
			group.Label = "Plasma Scoring"
			group.Bonus = true
		} else {
			group.Label = fmt.Sprintf("%s %d", name, die.Ship)
		}
		if die.Hit {
			group.Hits = 1
		}
		groups = append(groups, group)
	}
	return groups
}

// verdicts lists the outcome cards. Winning the space combat and then taking the planet
// is one story, not two, so when the same side wins both they are merged: repeating the
// name in a second identical card says nothing the first did not.
func verdicts(result combat.Result, factions map[string]string) []verdictData {
	space := newVerdict("Space", result.SpaceWinner, "space", "Holds the space area", factions)
	if result.PlanetWinner == "" {
		return []verdictData{space}
	}
	planet := newVerdict("Planet", result.PlanetWinner, "planet", "Holds the planet", factions)
	if space.Decisive && planet.Decisive && space.Name == planet.Name {
		return []verdictData{newVerdict("Space and planet", space.Name, "system", "Holds the whole system", factions)}
	}
	return []verdictData{space, planet}
}

// newVerdict decides whether an outcome is worth celebrating. A draw or an unclaimed
// planet is still an outcome, but nobody won it, so it gets no swords and no claim:
// there is nothing for it to hold.
func newVerdict(label, name, arena, claim string, factions map[string]string) verdictData {
	verdict := verdictData{
		Label:    label,
		Name:     name,
		Arena:    arena,
		Faction:  factions[name],
		Decisive: name != "" && name != "Draw" && name != "No one",
	}
	if verdict.Decisive {
		verdict.Claim = claim
	}
	return verdict
}

// factionsByRole maps each side's role to the faction playing it. The engine reports a
// winner by role, but "Attacker" alone does not say who that was at the table.
func factionsByRole(battle combat.Battle) map[string]string {
	names := map[string]string{}
	for _, force := range []combat.Force{battle.Attacker, battle.Defender} {
		if faction, ok := combat.Factions[force.Faction]; ok {
			names[force.Name] = faction.Name
		}
	}
	return names
}

// factionNotes summarises each side's faction for the result. A side with no faction, no
// automatic rule and no flagship contributes nothing and is left out entirely.
func factionNotes(battle combat.Battle) []factionNoteData {
	var notes []factionNoteData
	for _, side := range []struct {
		label string
		force combat.Force
	}{
		{"Attacker", battle.Attacker},
		{"Defender", battle.Defender},
	} {
		faction, ok := combat.Factions[side.force.Faction]
		if !ok {
			continue
		}
		note := factionNoteData{
			Side:    side.label,
			Faction: faction.Name,
			Applied: faction.AppliedSummary(),
		}
		// A flagship ability is only worth reporting when a flagship took part.
		if side.force.Units[combat.Flagship] > 0 {
			note.Flagship = faction.Flagship.Name
			note.FlagshipAbility = faction.Flagship.Ability
			note.FlagshipModelled = faction.Flagship.Modelled
		}
		if note.Applied == "" && note.Flagship == "" {
			continue
		}
		notes = append(notes, note)
	}
	return notes
}

// renderError replies with the same styled card the results use. htmx refuses to swap a
// 4xx by default, so the page also configures responseHandling to display these.
func (a *App) renderError(w http.ResponseWriter, status int, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := a.templates.ExecuteTemplate(w, "error.html", errorData{Title: title, Message: message}); err != nil {
		_, _ = io.WriteString(w, "<p>"+template.HTMLEscapeString(message)+"</p>")
	}
}

// parseSeed reads the optional seed that makes a battle reproducible. An empty field
// falls back to a fresh random seed, which is the normal case.
func parseSeed(raw string) (seed int64, explicit bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false, nil
	}
	seed, err = strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("the seed must be a whole number, or empty to roll fresh dice")
	}
	return seed, true, nil
}

func parseBattle(r *http.Request) (combat.Battle, error) {
	attacker, err := parseForce(r, "attacker", "Attacker")
	if err != nil {
		return combat.Battle{}, err
	}
	defender, err := parseForce(r, "defender", "Defender")
	if err != nil {
		return combat.Battle{}, err
	}
	return combat.Battle{
		Attacker:        attacker,
		Defender:        defender,
		Invade:          r.Form.Has("invade"),
		PlanetaryShield: r.Form.Has("planetary_shield"),
	}, nil
}

func parseForce(r *http.Request, prefix, defaultName string) (combat.Force, error) {
	name := r.FormValue(prefix + "_name")
	if name == "" {
		name = defaultName
	}
	retreatRound, err := parseCount(r, prefix+"_retreat_round", name, "retreat round")
	if err != nil {
		return combat.Force{}, err
	}
	retreatThreshold, err := parseCount(r, prefix+"_retreat_ships", name, "retreat ship threshold")
	if err != nil {
		return combat.Force{}, err
	}
	force := combat.Force{
		Name:         name,
		Faction:      r.FormValue(prefix + "_faction"),
		Units:        map[combat.UnitType]int{},
		Upgrades:     map[combat.UnitType]bool{},
		Modifiers:    r.Form[prefix+"_modifiers"],
		Technologies: r.Form[prefix+"_technologies"],
		Retreat: combat.Retreat{
			Round:              retreatRound,
			WhenShipsAtOrBelow: retreatThreshold,
		},
		CasualtyOrder: parseCasualtyOrder(r.FormValue(prefix + "_casualty_order")),
	}
	for _, unit := range combat.UnitOrder {
		raw := r.FormValue(prefix + "_" + string(unit))
		if raw == "" {
			continue
		}
		count, err := strconv.Atoi(raw)
		if err != nil || count < 0 || count > 99 {
			return combat.Force{}, fmt.Errorf("%s %s must be a number between 0 and 99", name, combat.BaseProfiles[unit].Name)
		}
		force.Units[unit] = count
		force.Upgrades[unit] = r.Form.Has(prefix + "_upgrade_" + string(unit))
	}
	return force, nil
}

func parseCount(r *http.Request, field, name, label string) (int, error) {
	raw := r.FormValue(field)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 || value > 99 {
		return 0, fmt.Errorf("%s %s must be a number between 0 and 99", name, label)
	}
	return value, nil
}

// parseCasualtyOrder reads the advanced casualty override, which the interface submits
// as a comma separated list of unit identifiers. Unknown entries are ignored so a stale
// form cannot break a battle; Validate still rejects anything malformed that survives.
func parseCasualtyOrder(raw string) []combat.UnitType {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	seen := map[combat.UnitType]bool{}
	var order []combat.UnitType
	for entry := range strings.SplitSeq(raw, ",") {
		unit := combat.UnitType(strings.TrimSpace(entry))
		if unit == "" || seen[unit] {
			continue
		}
		if _, ok := combat.BaseProfiles[unit]; !ok {
			continue
		}
		seen[unit] = true
		order = append(order, unit)
	}
	return order
}

func randomSeed(source io.Reader) (int64, error) {
	var seedBytes [8]byte
	if _, err := io.ReadFull(source, seedBytes[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(seedBytes[:])), nil
}

// indexIcons maps "<kind>/<id>" to the URL of a user supplied image, if one exists.
// Supported files are named after the faction or unit identifier, for example
// factions/arborec.png or units/dreadnought.svg.
func indexIcons(icons fs.FS) map[string]string {
	index := map[string]string{}
	if icons == nil {
		return index
	}
	allowed := map[string]bool{".svg": true, ".png": true, ".webp": true, ".jpg": true, ".jpeg": true, ".gif": true}
	for _, kind := range []string{"factions", "units"} {
		entries, err := fs.ReadDir(icons, kind)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			extension := strings.ToLower(path.Ext(name))
			if !allowed[extension] {
				continue
			}
			id := strings.TrimSuffix(name, path.Ext(name))
			index[kind+"/"+id] = "/icons/" + kind + "/" + name
		}
	}
	return index
}
