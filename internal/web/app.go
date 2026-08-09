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
	static    fs.FS
	icons     fs.FS
	iconIndex map[string]string
	random    io.Reader
}

type pageData struct {
	Sides []forceData
}

type forceData struct {
	Prefix         string
	Label          string
	Role           string
	Blurb          string
	ShipOrder      []combat.UnitType
	GroundOrder    []combat.UnitType
	Profiles       map[combat.UnitType]combat.UnitProfile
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
}

type phaseSideData struct {
	Label string
	Side  combat.PhaseSide
	Names map[combat.UnitType]string
}

type unitListData struct {
	Units map[combat.UnitType]int
	Names map[combat.UnitType]string
}

type diceData struct {
	Dice  []combat.Die
	Names map[combat.UnitType]string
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
		"unitInput": func(prefix string, unit combat.UnitType, group string, profile combat.UnitProfile) unitInputData {
			return unitInputData{
				Prefix: prefix, Unit: unit, Group: group, Profile: profile,
				UpgradeProfile: combat.UpgradedProfiles[unit],
			}
		},
		"phaseSide": func(label string, side combat.PhaseSide, names map[combat.UnitType]string) phaseSideData {
			return phaseSideData{Label: label, Side: side, Names: names}
		},
		"unitList": func(units map[combat.UnitType]int, names map[combat.UnitType]string) unitListData {
			return unitListData{Units: units, Names: names}
		},
		"diceList": func(dice []combat.Die, names map[combat.UnitType]string) diceData {
			return diceData{Dice: dice, Names: names}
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
	return &App{
		templates: templates,
		static:    staticFS,
		icons:     iconsFS,
		iconIndex: iconIndex,
		random:    rand.Reader,
	}, nil
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.index)
	mux.HandleFunc("POST /battle/resolve", a.resolve)
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /robots.txt", robots)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/icon.svg", http.StatusMovedPermanently)
	})
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheable(http.FileServerFS(a.static))))
	if a.icons != nil {
		mux.Handle("GET /icons/", http.StripPrefix("/icons/", cacheable(http.FileServerFS(a.icons))))
	}
	return secureHeaders(mux)
}

// health is a cheap readiness probe, so a platform health check does not have to render
// the whole page on every poll.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, "ok")
}

func robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "User-agent: *\nAllow: /\nDisallow: /healthz\n")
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
// inline event handlers: hyperscript reads _ attributes, so 'unsafe-inline' is not needed.
// htmx and hyperscript are served from this origin rather than a CDN, so no third party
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

func (a *App) index(w http.ResponseWriter, _ *http.Request) {
	base := forceData{
		ShipOrder:      combat.ShipOrder,
		GroundOrder:    combat.GroundOrder,
		Profiles:       combat.BaseProfiles,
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
		Sides: []forceData{attacker, defender},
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
	}); err != nil {
		http.Error(w, "render result", http.StatusInternalServerError)
	}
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
	for _, entry := range strings.Split(raw, ",") {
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
