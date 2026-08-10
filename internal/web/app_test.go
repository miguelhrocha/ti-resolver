package web

import (
	"bytes"
	"fmt"
	"io/fs"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/miguelhrocha/ti-resolver/internal/combat"
)

// repoAssets uses the real templates so template errors fail the test suite.
func repoAssets(t *testing.T) (fs.FS, fs.FS) {
	t.Helper()
	return os.DirFS("../.."), os.DirFS("../../static")
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	templatesFS, staticFS := repoAssets(t)
	app, err := New(templatesFS, staticFS, nil)
	if err != nil {
		t.Fatal(err)
	}
	app.random = bytes.NewReader(make([]byte, 8))
	return app
}

func TestIndexRendersFactionsAndTechnologies(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()

	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"The Arborec",
		"The Yssaril Tribes",
		"Plasma Scoring",
		"attacker_technologies",
		`href="#f-sardakk-norr"`,
		`href="#u-dreadnought"`,
		"Duha Menaimon",
		"attacker-faction-search",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
}

func TestResolveRendersEveryStage(t *testing.T) {
	form := url.Values{
		"attacker_name":         {"Sardakk"},
		"attacker_faction":      {"sardakk-norr"},
		"attacker_destroyer":    {"1"},
		"attacker_war_sun":      {"1"},
		"attacker_infantry":     {"3"},
		"attacker_technologies": {"plasma-scoring", "x-89-bacterial-weapon"},
		"defender_name":         {"Jol-Nar"},
		"defender_faction":      {"universities-of-jol-nar"},
		"defender_fighter":      {"2"},
		"defender_infantry":     {"2"},
		"defender_pds":          {"1"},
		"defender_technologies": {"antimass-deflectors"},
		"invade":                {"on"},
	}
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()

	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"Space Cannon Offense",
		"Anti-Fighter Barrage",
		"Invasion · Bombardment",
		"Invasion · Establish Control",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("result is missing %q", want)
		}
	}
}

func TestResolveRejectsEmptyForces(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(""))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()

	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestResolveRejectsUnknownFaction(t *testing.T) {
	form := url.Values{
		"attacker_faction": {"totally-made-up"},
		"attacker_fighter": {"1"},
		"defender_fighter": {"1"},
	}
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()

	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestFactionOptionsCarrySearchAndFlagshipData(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	for _, want := range []string{
		`data-search="the clan of saar clan-of-saar son of ragh base"`,
		`data-flagship-stats="Combat 5&#43; ×2 · AFB 6&#43; ×4 · Sustain Damage"`,
		`id="attacker-units"`,
		`hx-get="/battle/units?prefix=defender"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
}

func TestSuppliedIconsReplaceBuiltInGlyphs(t *testing.T) {
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "factions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(directory, "units"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "factions", "arborec.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "units", "dreadnought.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}

	templatesFS, staticFS := repoAssets(t)
	app, err := New(templatesFS, staticFS, os.DirFS(directory))
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	body := recorder.Body.String()

	for _, want := range []string{
		`src="/icons/factions/arborec.png"`,
		`src="/icons/units/dreadnought.svg"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
	// Factions without a supplied image keep the built-in glyph.
	if !strings.Contains(body, `href="#f-winnu"`) {
		t.Error("expected the built-in glyph to remain for factions without artwork")
	}

	recorder = httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/icons/factions/arborec.png", nil))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "png" {
		t.Fatalf("icon request = %d %q", recorder.Code, recorder.Body.String())
	}
}

func TestResultNamesFactionSpecificUnits(t *testing.T) {
	form := url.Values{
		"attacker_name":     {"Mentak"},
		"attacker_faction":  {"mentak-coalition"},
		"attacker_flagship": {"1"},
		"attacker_cruiser":  {"2"},
		"defender_name":     {"Titans"},
		"defender_faction":  {"titans-of-ul"},
		"defender_flagship": {"1"},
		"defender_cruiser":  {"1"},
		// Saturn Engine II is a technology, so the upgrade is what names the cruiser.
		"defender_upgrade_cruiser": {"on"},
		"defender_fighter":         {"2"},
	}
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()

	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{"Fourth Moon", "Ouranos", "Saturn Engine"} {
		if !strings.Contains(body, want) {
			t.Errorf("result log is missing %q", want)
		}
	}
	if strings.Contains(body, ">Flagship<") {
		t.Error("result log still shows the generic flagship name")
	}
}

func TestIndexRendersRetreatAndCasualtyControls(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	for _, want := range []string{
		`name="attacker_retreat_round"`,
		`name="defender_retreat_ships"`,
		`name="attacker_casualty_order"`,
		`id="defender-casualty-list"`,
		`data-unit="war_sun"`,
		`value="fighter,infantry,mech,destroyer,cruiser,carrier,dreadnought,flagship,war_sun,pds"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
}

// The layout depends on shared control classes and on every count input declaring
// which tally it belongs to, so both are pinned here.
func TestIndexUsesSharedControlsAndGroupedCounts(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	for _, want := range []string{
		`class="control" name="attacker_name"`,
		`class="control combo-trigger"`,
		`<select class="control" name="attacker_retreat_round">`,
		`<input class="control" type="number" name="attacker_retreat_ships"`,
		`data-group="ship"`,
		`data-group="ground"`,
		`id="attacker-tally-ships"`,
		`id="defender-tally-ground"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}

	// Read off the field itself rather than matching adjacent attributes, so adding an
	// attribute cannot fail a test that is really about which group each unit belongs to.
	grouped := func(unit, group string) bool {
		return strings.Contains(countInput(t, body, "attacker_"+unit), `data-group="`+group+`"`)
	}
	for _, unit := range []string{"fighter", "destroyer", "cruiser", "carrier", "dreadnought", "flagship", "war_sun"} {
		if !grouped(unit, "ship") {
			t.Errorf("%s is not grouped as a ship", unit)
		}
	}
	for _, unit := range []string{"infantry", "mech", "pds"} {
		if !grouped(unit, "ground") {
			t.Errorf("%s is not grouped as a ground force", unit)
		}
	}
}

func TestResolveHonoursTheCasualtyOverride(t *testing.T) {
	base := url.Values{
		"attacker_name":    {"Attacker"},
		"attacker_cruiser": {"4"},
		"defender_name":    {"Defender"},
		"defender_fighter": {"3"},
		"defender_cruiser": {"3"},
		// Fighters occupy capacity, so without a carrier they would be removed after
		// space combat and this would stop testing the casualty override.
		"defender_carrier": {"1"},
	}
	protectFighters := url.Values{}
	for key, value := range base {
		protectFighters[key] = value
	}
	protectFighters.Set("defender_casualty_order", "cruiser,fighter")

	resolve := func(form url.Values) string {
		request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recorder := httptest.NewRecorder()
		newTestApp(t).Handler().ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		return recorder.Body.String()
	}

	if !strings.Contains(destroyedUnits(resolve(base)), "Fighter") {
		t.Error("by default the defender should lose fighters first")
	}
	overridden := resolve(protectFighters)
	lost := destroyedUnits(overridden)
	if strings.Contains(lost, "Fighter") {
		t.Errorf("the override asked for cruisers to be lost before fighters, got %s", lost)
	}
	if !strings.Contains(lost, "Cruiser") {
		t.Errorf("expected cruisers to be destroyed under the override, got %s", lost)
	}
	if !strings.Contains(overridden, "custom casualty order") {
		t.Error("expected the assumptions to mention the custom casualty order")
	}
}

func TestResolveHonoursARetreat(t *testing.T) {
	form := url.Values{
		"attacker_name":          {"Attacker"},
		"attacker_carrier":       {"20"},
		"attacker_infantry":      {"2"},
		"attacker_retreat_round": {"1"},
		"defender_name":          {"Defender"},
		"defender_carrier":       {"20"},
		"invade":                 {"on"},
	}
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()

	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"Attacker retreats with",
		"Attacker retreated",
		"attacker retreated, so no ground forces can be committed",
		"Destroyed units",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("result page is missing %q", want)
		}
	}
}

func TestResolveRejectsAnInvalidRetreatThreshold(t *testing.T) {
	form := url.Values{
		"attacker_name":          {"Attacker"},
		"attacker_cruiser":       {"1"},
		"attacker_retreat_ships": {"-4"},
		"defender_name":          {"Defender"},
		"defender_cruiser":       {"1"},
	}
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()

	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}

func TestSecurityHeadersAndHealth(t *testing.T) {
	handler := newTestApp(t).Handler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "ok" {
		t.Fatalf("health = %d %q", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	header := recorder.Header()
	for name, want := range map[string]string{
		"X-Content-Type-Options":     "nosniff",
		"Referrer-Policy":            "no-referrer",
		"Cross-Origin-Opener-Policy": "same-origin",
	} {
		if got := header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	policy := header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'self'", "img-src 'self' data:", "frame-ancestors 'none'"} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy %q is missing %q", policy, want)
		}
	}
	if strings.Contains(policy, "unsafe-inline") || strings.Contains(policy, "unsafe-eval") {
		t.Errorf("policy must stay strict, got %q", policy)
	}

	// HSTS is meaningless and misleading on plain HTTP.
	if got := header.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("unexpected HSTS over plain HTTP: %q", got)
	}
}

func TestHSTSFollowsTheForwardedProtocol(t *testing.T) {
	handler := newTestApp(t).Handler()
	for _, testCase := range []struct {
		forwarded string
		want      bool
	}{
		{"https", true},
		{"https, http", true},
		{" HTTPS ", true},
		{"http", false},
		{"", false},
	} {
		request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		if testCase.forwarded != "" {
			request.Header.Set("X-Forwarded-Proto", testCase.forwarded)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		got := recorder.Header().Get("Strict-Transport-Security") != ""
		if got != testCase.want {
			t.Errorf("X-Forwarded-Proto %q: HSTS present = %v, want %v", testCase.forwarded, got, testCase.want)
		}
	}
}

// The strict style-src policy only holds while htmx is told not to inject its own
// <style> element, and errors only reach the user because 4xx is allowed to swap.
func TestIndexConfiguresHtmxAndServesScriptsLocally(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	for _, want := range []string{
		`name="htmx-config"`,
		`"includeIndicatorStyles":false`,
		`{"code":"[45]..","swap":true`,
		`src="/static/vendor/htmx.min.js"`,
		`src="/static/app.js"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing %q", want)
		}
	}
	// A third party script source would widen the policy and leak visitor addresses.
	if strings.Contains(body, "unpkg.com") {
		t.Error("index page still loads a script from a CDN")
	}
	if strings.Contains(body, "<style") || strings.Contains(body, " style=") {
		t.Error("inline styles would violate the Content-Security-Policy")
	}
}

// Behaviour used to live in _ attributes read by hyperscript. It now lives in
// static/app.js, and a stray _ attribute would be silently inert rather than failing
// loudly, so the templates are checked for leftovers.
func TestNoHyperscriptAttributesRemain(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if body := recorder.Body.String(); strings.Contains(body, `_="`) {
		t.Error("a hyperscript _ attribute survived in the markup: it will never run")
	}
}

// The vanilla handlers key off these hooks, and a template edit that dropped one would
// leave the control silently dead in the browser while every other test still passed.
func TestTheMarkupCarriesTheHooksTheScriptBindsTo(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	for _, want := range []string{
		`data-action="clear-counts"`,
		`data-action="reset-casualties"`,
		`data-prefix="attacker"`,
		`data-grip`,
		`data-move="up"`,
		`data-move="down"`,
		`data-default=`,
		`data-capacity=`,
		`data-capacity-upgraded=`,
		`data-carried="1"`,
		`id="attacker-tally-capacity"`,
		`id="defender-tally-capacity"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index page is missing the %s hook, so its control is dead", want)
		}
	}
}

// The capacity readout is only honest if the browser reads the same numbers the engine
// will. Both levels travel with the row because ticking an upgrade does not re-render it.
func TestTheRenderedCapacityMatchesTheProfiles(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	force := combat.Force{}
	for _, unit := range combat.UnitOrder {
		row := countInput(t, body, "attacker_"+string(unit))

		base := combat.Profile(force, unit)
		upgraded := combat.Profile(combat.Force{Upgrades: map[combat.UnitType]bool{unit: true}}, unit)

		if want := fmt.Sprintf(`data-capacity="%d"`, base.Capacity); !strings.Contains(row, want) {
			t.Errorf("%s row does not carry %s", unit, want)
		}
		if want := fmt.Sprintf(`data-capacity-upgraded="%d"`, upgraded.Capacity); !strings.Contains(row, want) {
			t.Errorf("%s row does not carry %s", unit, want)
		}
		if got, want := strings.Contains(row, `data-carried="1"`), occupiesCapacity(base); got != want {
			t.Errorf("%s row marks carried as %v, but the engine says %v", unit, got, want)
		}
	}
}

// countInput returns the single count field for a unit. The capacity attributes sit
// before the name, so the field has to be found by splitting rather than by index.
func countInput(t *testing.T, body, name string) string {
	t.Helper()
	for _, chunk := range strings.Split(body, `<input class="control count"`)[1:] {
		field := chunk[:strings.Index(chunk, ">")]
		if strings.Contains(field, `name="`+name+`"`) {
			return field
		}
	}
	t.Fatalf("no count input named %q was rendered", name)
	return ""
}

// occupiesCapacity is the browser-side mirror of the engine's own rule. If the two ever
// disagree the readout would clear a fleet the resolver then strips units from.
func TestWhatOccupiesCapacityMatchesTheEngine(t *testing.T) {
	for _, testCase := range []struct {
		unit combat.UnitType
		want bool
	}{
		{combat.Fighter, true},
		{combat.Infantry, true},
		{combat.Mech, true},
		{combat.PDS, false},
		{combat.Carrier, false},
		{combat.Destroyer, false},
		{combat.Cruiser, false},
		{combat.Dreadnought, false},
		{combat.WarSun, false},
		{combat.Flagship, false},
	} {
		profile := combat.Profile(combat.Force{}, testCase.unit)
		if got := occupiesCapacity(profile); got != testCase.want {
			t.Errorf("occupiesCapacity(%s) = %v, want %v", testCase.unit, got, testCase.want)
		}
	}
}

// The reset button restores this order, and the drag handler writes back into the same
// hidden field, so the two must agree on the unit list at render time.
func TestTheCasualtyDefaultMatchesTheRenderedOrder(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	list := body[strings.Index(body, `id="attacker-casualty-list"`):]
	list = list[:strings.Index(list, "</ol>")]

	defaults := body[strings.Index(body, `id="attacker-casualty-order"`):]
	defaults = defaults[:strings.Index(defaults, ">")]
	value := defaults[strings.Index(defaults, `value="`)+len(`value="`):]
	value = value[:strings.Index(value, `"`)]

	for _, unit := range strings.Split(value, ",") {
		if !strings.Contains(list, `data-unit="`+unit+`"`) {
			t.Errorf("default casualty order names %q but no row carries it", unit)
		}
	}
	if got, want := strings.Count(list, "data-unit="), len(strings.Split(value, ",")); got != want {
		t.Errorf("casualty list has %d rows but the default order names %d units", got, want)
	}
}

func TestVendoredScriptsAreServed(t *testing.T) {
	handler := newTestApp(t).Handler()
	for _, path := range []string{"/static/vendor/htmx.min.js", "/static/app.js", "/static/icon.svg"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, recorder.Code)
		}
		if cache := recorder.Header().Get("Cache-Control"); cache == "" {
			t.Errorf("GET %s sent no Cache-Control, so it re-downloads on every visit", path)
		}
	}
}

// htmx refuses to swap a 4xx unless configured otherwise, so a plain-text error would
// leave the user staring at a button that appears to do nothing.
func TestRejectedBattleRendersAVisibleError(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader("invade=on"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `class="battle-error"`) || !strings.Contains(body, `role="alert"`) {
		t.Errorf("error response is not the styled alert card: %s", body)
	}
	if !strings.Contains(body, "at least one unit") {
		t.Errorf("error response does not explain the problem: %s", body)
	}
}

func TestSeedIsReportedAndReplayable(t *testing.T) {
	handler := newTestApp(t).Handler()
	form := "attacker_cruiser=3&defender_destroyer=3&seed=1234567890"

	first := resolveBody(t, handler, form)
	if !strings.Contains(first, "1234567890") {
		t.Fatalf("result does not report the seed it used: %s", first)
	}
	if second := resolveBody(t, handler, form); first != second {
		t.Error("the same seed produced a different battle, so results are not reproducible")
	}
	// Without a seed the roller must still work, and must not repeat itself forever.
	if body := resolveBody(t, handler, "attacker_cruiser=3&defender_destroyer=3"); !strings.Contains(body, "seed-value") {
		t.Errorf("a seedless battle did not report its generated seed: %s", body)
	}
}

func TestInvalidSeedIsRejectedClearly(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve",
		strings.NewReader("attacker_cruiser=1&defender_cruiser=1&seed=abc"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "whole number") {
		t.Errorf("the seed error does not say what is wrong: %s", recorder.Body.String())
	}
}

func resolveBody(t *testing.T, handler http.Handler, form string) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	return recorder.Body.String()
}

// The fleet rows are the only place a visitor sees what a unit is called before rolling,
// so they have to name the faction's own units and keep the counts already entered.
func TestUnitRowsFollowTheSelectedFaction(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		want   []string
		absent []string
	}{
		{
			name:  "no faction shows standard units",
			query: "prefix=attacker",
			want:  []string{"Dreadnought", "Choose a faction to load its flagship", `href="#u-dreadnought"`},
		},
		{
			name:  "unique units are named and take the faction glyph",
			query: "prefix=attacker&attacker_faction=sardakk-norr",
			want: []string{
				"Exotrireme", "Bombardment 4+ ×2", "C&#39;Morran N&#39;orr",
				`href="#f-sardakk-norr"`,
			},
		},
		{
			// The Saturn Engine is a faction unit at both levels: it matches a standard
			// cruiser in combat and is told apart by carrying where a cruiser cannot.
			name:  "a faction unit that differs only in capacity is still named and shown",
			query: "prefix=defender&defender_faction=titans-of-ul",
			want: []string{
				"<strong>Saturn Engine", "Upgrade to Saturn Engine II", "Hel-Titan",
				"Capacity 1", "Capacity 2",
			},
		},
		{
			name:  "counts and upgrades already entered survive the redraw",
			query: "prefix=attacker&attacker_faction=argent-flight&attacker_destroyer=3&attacker_upgrade_destroyer=on",
			want:  []string{"Strike Wing Alpha", `value="3"`, "checked"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/battle/units?"+test.query, nil)
			newTestApp(t).Handler().ServeHTTP(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			body := recorder.Body.String()
			for _, want := range test.want {
				if !strings.Contains(body, want) {
					t.Errorf("unit rows are missing %q", want)
				}
			}
			for _, absent := range test.absent {
				if strings.Contains(body, absent) {
					t.Errorf("unit rows should not contain %q", absent)
				}
			}
		})
	}
}

func TestUnitRowsRejectAnUnknownSide(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/battle/units?prefix=bystander", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

// Operator supplied artwork has to reach the unique units too, otherwise a faction's own
// ship is the one place the built-in glyph would always win.
func TestSuppliedArtworkCoversFactionSpecificUnits(t *testing.T) {
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "units"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "units", "sardakk-norr-dreadnought.png"), []byte("art"), 0o644); err != nil {
		t.Fatal(err)
	}
	templatesFS, staticFS := repoAssets(t)
	app, err := New(templatesFS, staticFS, os.DirFS(directory))
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/battle/units?prefix=attacker&attacker_faction=sardakk-norr", nil)
	app.Handler().ServeHTTP(recorder, request)

	body := recorder.Body.String()
	if !strings.Contains(body, `src="/icons/units/sardakk-norr-dreadnought.png"`) {
		t.Error("the Exotrireme did not use the supplied artwork")
	}
	// A unit the faction does not replace must keep the generic glyph.
	if !strings.Contains(body, `href="#u-carrier"`) {
		t.Error("a standard unit lost its own glyph")
	}
}

// Faction effects belong with the outcome they changed, not in the form: the fleet rows
// already name the unique units, and what matters afterwards is which parts of a faction
// the resolver handled and which the players still have to adjudicate.
func TestResultReportsFactionEffects(t *testing.T) {
	form := url.Values{
		"attacker_faction":   {"sardakk-norr"},
		"attacker_flagship":  {"1"},
		"attacker_cruiser":   {"2"},
		"defender_faction":   {"arborec"},
		"defender_flagship":  {"1"},
		"defender_destroyer": {"1"},
	}
	body := resolveBody(t, newTestApp(t).Handler(), form.Encode())

	for _, want := range []string{
		"Faction effects",
		"Unrelenting",
		// Sardakk's flagship is simulated, the Arborec's is not.
		"C&#39;Morran N&#39;orr",
		"Duha Menaimon",
		">Applied<",
		">Manual<",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("result is missing %q", want)
		}
	}
	// Unique units are described where the counts are entered, so repeating them here
	// would only duplicate what the fleet rows already show.
	if strings.Contains(body, "Exotrireme replaces Dreadnought") {
		t.Error("the result repeats the unique unit list from the fleet rows")
	}
}

// A flagship that never took part must not have its ability reported.
func TestResultOmitsAnAbsentFlagship(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_faction": {"sardakk-norr"},
		"attacker_cruiser": {"2"},
		"defender_faction": {"arborec"},
		"defender_fighter": {"2"},
	}.Encode())
	if strings.Contains(body, "Duha Menaimon") {
		t.Error("an absent flagship was still described")
	}
	if !strings.Contains(body, "Unrelenting") {
		t.Error("a faction-wide ability should still be reported")
	}
}

// A side with no faction and no flagship contributes nothing worth a line.
func TestResultOmitsFactionEffectsWhenThereAreNone(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_cruiser": {"2"},
		"defender_fighter": {"2"},
	}.Encode())
	if strings.Contains(body, "Faction effects") {
		t.Error("an empty faction effects section was rendered")
	}
}

// iOS never renders spinner arrows on a number input, so the counts have to carry their
// own buttons and ask for the numeric keypad explicitly.
func TestUnitCountsAreUsableOnTouchDevices(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/battle/units?prefix=attacker", nil))
	body := recorder.Body.String()

	for _, want := range []string{
		`class="stepper"`,
		`data-step="-1"`,
		`data-step="1"`,
		`inputmode="numeric"`,
		// The buttons are labelled for screen readers and skipped by the tab order,
		// which stays on the fields themselves.
		`aria-label="One more Dreadnought"`,
		`aria-label="One fewer Dreadnought"`,
		`tabindex="-1"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("unit counts are missing %q", want)
		}
	}

	// Every count needs a pair of buttons, or some units are unusable on a phone.
	counts := strings.Count(body, `class="control count"`)
	steps := strings.Count(body, `class="step"`)
	if counts == 0 || steps != counts*2 {
		t.Errorf("%d counts have %d step buttons, want %d", counts, steps, counts*2)
	}
}

// Winning the space combat and then taking the planet is one story. Two identical cards
// said it twice, so they are merged; two different outcomes still need two cards.
func TestVerdictsMergeOnlyWhenOneSideWinsEverything(t *testing.T) {
	tests := []struct {
		name   string
		result combat.Result
		want   []verdictData
	}{
		{
			name:   "one side takes the system",
			result: combat.Result{SpaceWinner: "Attacker", PlanetWinner: "Attacker"},
			want:   []verdictData{{Label: "Space and planet", Name: "Attacker", Arena: "system", Claim: "Holds the whole system", Decisive: true}},
		},
		{
			name:   "the planet holds against the winner of space",
			result: combat.Result{SpaceWinner: "Attacker", PlanetWinner: "Defender"},
			want: []verdictData{
				{Label: "Space", Name: "Attacker", Arena: "space", Claim: "Holds the space area", Decisive: true},
				{Label: "Planet", Name: "Defender", Arena: "planet", Claim: "Holds the planet", Decisive: true},
			},
		},
		{
			name:   "nobody is left to claim the planet",
			result: combat.Result{SpaceWinner: "Attacker", PlanetWinner: "No one"},
			want: []verdictData{
				{Label: "Space", Name: "Attacker", Arena: "space", Claim: "Holds the space area", Decisive: true},
				{Label: "Planet", Name: "No one", Arena: "planet"},
			},
		},
		{
			name:   "no invasion means no planet card",
			result: combat.Result{SpaceWinner: "Attacker"},
			want:   []verdictData{{Label: "Space", Name: "Attacker", Arena: "space", Claim: "Holds the space area", Decisive: true}},
		},
		{
			name:   "a draw is never celebrated or merged",
			result: combat.Result{SpaceWinner: "Draw"},
			want:   []verdictData{{Label: "Space", Name: "Draw", Arena: "space"}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := verdicts(test.result, nil)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("verdicts = %+v, want %+v", got, test.want)
			}
		})
	}
}

// The merged card has to reach the page, and it must not leave a second copy behind.
func TestASweepingWinIsReportedOnce(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_war_sun":  {"4"},
		"attacker_infantry": {"3"},
		"defender_fighter":  {"1"},
		"invade":            {"on"},
	}.Encode())

	if !strings.Contains(body, "Space and planet") {
		t.Error("a side that won everything did not get a merged verdict")
	}
	if count := strings.Count(body, `class="verdict decisive"`); count != 1 {
		t.Errorf("%d victory cards, want 1", count)
	}
	// The battle log also keys its stages by arena, so only the verdict cards are counted.
	if strings.Contains(body, `class="verdict decisive" data-arena="space"`) ||
		strings.Contains(body, `class="verdict decisive" data-arena="planet"`) {
		t.Error("the merged verdict left the separate cards behind")
	}
}

// The log groups phases by arena using their names. Nothing stops the engine renaming a
// phase, and an unclassified phase would open a nameless, uncoloured stage in the middle
// of the log, so a full activation is resolved and every phase checked.
func TestEveryPhaseTheEngineEmitsIsClassified(t *testing.T) {
	battle := combat.Battle{
		Attacker: combat.Force{
			Name:    "Attacker",
			Faction: "l1z1x-mindnet",
			Units: map[combat.UnitType]int{
				combat.Dreadnought: 2, combat.Carrier: 1, combat.Fighter: 2,
				combat.Infantry: 3, combat.Flagship: 1,
			},
		},
		Defender: combat.Force{
			Name:  "Defender",
			Units: map[combat.UnitType]int{combat.Cruiser: 2, combat.PDS: 1, combat.Infantry: 2},
		},
		Invade: true,
	}
	result, err := combat.Resolve(battle, rand.New(rand.NewSource(7)))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	if len(result.Phases) == 0 {
		t.Fatal("the battle produced no phases, so this test proves nothing")
	}
	for _, phase := range result.Phases {
		if phaseArena(phase.Name) == "" {
			t.Errorf("phase %q is not classified into an arena: it would render as a blank stage", phase.Name)
		}
	}
}

// A stage is a run of consecutive phases in one place. Grouping by arena alone would
// reorder the activation, which is why the runs matter.
func TestTheLogKeepsPhasesInOrderWithinTheirStage(t *testing.T) {
	phases := []combat.Phase{
		{Name: "Space Cannon Offense"},
		{Name: "Space combat · round 1 · Make combat rolls"},
		{Name: "Invasion · Bombardment"},
		{Name: "Ground combat · round 1 · Assign hits"},
	}
	log := buildLog(phases, combat.Battle{})

	if len(log) != 2 {
		t.Fatalf("got %d stages, want 2", len(log))
	}
	if log[0].Arena != arenaSpace || log[1].Arena != arenaPlanet {
		t.Fatalf("stages are %q then %q, want space then planet", log[0].Arena, log[1].Arena)
	}
	if log[0].Label != "Space" || log[1].Label != "Invasion" {
		t.Errorf("stage labels are %q and %q", log[0].Label, log[1].Label)
	}

	var steps []int
	var names []string
	for _, stage := range log {
		for _, phase := range stage.Phases {
			steps = append(steps, phase.Step)
			names = append(names, phase.Name)
		}
	}
	if got, want := strings.Join(names, "|"), "Space Cannon Offense|Space combat · round 1 · Make combat rolls|Invasion · Bombardment|Ground combat · round 1 · Assign hits"; got != want {
		t.Errorf("phase order changed:\n got %s\nwant %s", got, want)
	}
	// Steps number the whole activation, not each stage, so they describe the real order.
	for i, step := range steps {
		if step != i+1 {
			t.Errorf("step %d of the log is numbered %d", i+1, step)
		}
	}
}

// Returning to the same arena later must open a new stage rather than reopening the
// first one, otherwise the log would claim the invasion happened before it did.
func TestReturningToAnArenaStartsANewStage(t *testing.T) {
	log := buildLog([]combat.Phase{
		{Name: "Space combat · round 1 · Assign hits"},
		{Name: "Invasion · Bombardment"},
		{Name: "After space combat · Capacity"},
	}, combat.Battle{})
	if len(log) != 3 {
		t.Fatalf("got %d stages, want 3", len(log))
	}
	if log[2].Arena != arenaSpace {
		t.Errorf("final stage is %q, want space", log[2].Arena)
	}
}

func TestTheRoundIsReadFromThePhaseName(t *testing.T) {
	for name, want := range map[string]int{
		"Space combat · round 1 · Make combat rolls": 1,
		"Ground combat · round 12 · Assign hits":     12,
		"Space Cannon Offense":                       0,
		"Invasion · Establish Control":               0,
		"Ground combat · round x · Assign hits":      0,
		"Space combat · round 3 · Announce retreats": 3,
	} {
		if got := phaseRound(name); got != want {
			t.Errorf("phaseRound(%q) = %d, want %d", name, got, want)
		}
	}
}

// A collapsed phase shows only its summary, so the hit counts have to live there or a
// collapsed log says nothing at all.
func TestAPhaseThatRolledCarriesItsScoreOnTheSummary(t *testing.T) {
	log := buildLog([]combat.Phase{{
		Name:     "Space combat · round 1 · Make combat rolls",
		Attacker: combat.PhaseSide{Dice: []combat.Die{{Value: 9, Hit: true}}, Hits: 1},
		Defender: combat.PhaseSide{Dice: []combat.Die{{Value: 2}}, Hits: 0},
	}, {
		Name: "Invasion · Commit Ground Forces",
	}}, combat.Battle{})

	rolled := log[0].Phases[0]
	if !rolled.AttackerRolls || !rolled.DefenderRolls {
		t.Error("a phase with dice on both sides should report both as having rolled")
	}
	if rolled.AttackerHits != 1 || rolled.DefenderHits != 0 {
		t.Errorf("score is %d-%d, want 1-0", rolled.AttackerHits, rolled.DefenderHits)
	}

	quiet := log[1].Phases[0]
	if quiet.AttackerRolls || quiet.DefenderRolls {
		t.Error("a phase with no dice must not display a scoreline")
	}
}

// A split result puts two gold cards side by side. What tells them apart is the arena:
// its own glyph, its own colour and a claim naming what that side actually holds.
func TestASplitResultMarksEachArena(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_cruiser":  {"6"},
		"attacker_carrier":  {"1"},
		"attacker_infantry": {"1"},
		"defender_carrier":  {"1"},
		"defender_fighter":  {"1"},
		"defender_infantry": {"6"},
		"defender_faction":  {"sardakk-norr"},
		"invade":            {"on"},
	}.Encode())

	// data-arena also keys the battle-log stages, so the count is scoped to the cards.
	space := strings.Count(body, `class="verdict decisive" data-arena="space"`)
	planet := strings.Count(body, `class="verdict decisive" data-arena="planet"`)
	if space != 1 || planet != 1 {
		t.Fatalf("verdict cards marked space=%d planet=%d, want one of each", space, planet)
	}
	for _, want := range []string{`href="#mk-space"`, `href="#mk-planet"`, "Holds the space area", "Holds the planet"} {
		if !strings.Contains(body, want) {
			t.Errorf("a split result is missing %q", want)
		}
	}
}

// The keypad hint has to reach the other numeric fields too.
func TestNumericFieldsRequestTheNumericKeypad(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	body := recorder.Body.String()

	numeric := regexp.MustCompile(`<input[^>]*type="number"[^>]*>`)
	fields := numeric.FindAllString(body, -1)
	if len(fields) == 0 {
		t.Fatal("no number fields were rendered")
	}
	for _, field := range fields {
		if !strings.Contains(field, `inputmode="numeric"`) {
			t.Errorf("number field lacks a keypad hint: %s", field)
		}
	}
}

// The verdict is the payoff of the whole page, so a win is celebrated.
func TestAWinnerIsCelebratedWithSwords(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_war_sun": {"4"},
		"defender_fighter": {"1"},
	}.Encode())

	if !strings.Contains(body, `class="verdict decisive"`) {
		t.Error("a decisive outcome was not styled as a victory")
	}
	if strings.Count(body, `class="emoji swords"`) < 2 {
		t.Error("the winner is missing its crossed swords")
	}
	if !strings.Contains(body, `class="victory-cry"`) {
		t.Error("the winner is missing its victory line")
	}
}

// A draw and an unclaimed planet are outcomes nobody won, so neither is celebrated.
func TestAnUnwonOutcomeIsNotCelebrated(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_infantry": {"1"},
		"defender_infantry": {"1"},
	}.Encode())

	if !strings.Contains(body, "Draw") {
		t.Fatalf("expected a draw, got: %s", body)
	}
	if strings.Contains(body, "decisive") || strings.Contains(body, "swords") {
		t.Error("a draw was celebrated as a victory")
	}
}

// Losing the fleet strands the troops it was carrying, and the log has to say so.
func TestStrandedGroundForcesAreExplainedInTheLog(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_carrier":  {"1"},
		"attacker_infantry": {"4"},
		"defender_war_sun":  {"3"},
		"invade":            {"on"},
	}.Encode())

	for _, want := range []string{
		"After space combat · Capacity",
		"no ships left with capacity",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("battle log is missing %q", want)
		}
	}
	capacity := flatten(sectionOf(t, body, "After space combat · Capacity"))
	if !strings.Contains(capacity, "<strong>4×</strong> Infantry") {
		t.Errorf("the capacity window should report all four stranded infantry, got %s", capacity)
	}
}

// A row of loose numbers does not say who rolled what. Every die must sit in a group
// named for the ship that rolled it.
func TestEveryDieNamesTheShipThatRolledIt(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_cruiser":     {"3"},
		"defender_dreadnought": {"2"},
		"seed":                 {"12345"},
	}.Encode())

	for _, want := range []string{"Cruiser 1", "Cruiser 2", "Cruiser 3", "Dreadnought 1", "Dreadnought 2"} {
		if !strings.Contains(body, want) {
			t.Errorf("the battle log never names %q", want)
		}
	}
	groups := strings.Count(body, `class="dice-who"`)
	dice := strings.Count(body, `class="die `)
	if groups == 0 || dice == 0 {
		t.Fatalf("%d dice in %d groups, want both", dice, groups)
	}
	if groups > dice {
		t.Errorf("%d groups for %d dice: a group has no dice", groups, dice)
	}
}

// Grouping must not drop or duplicate a die, and a unit rolling several dice keeps them
// in one group rather than pretending to be several ships.
func TestDiceGroupsCoverEveryDieExactlyOnce(t *testing.T) {
	dice := []combat.Die{
		{Unit: combat.WarSun, Ship: 1, Value: 4, Target: 3, Hit: true},
		{Unit: combat.WarSun, Ship: 1, Value: 2, Target: 3},
		{Unit: combat.WarSun, Ship: 2, Value: 9, Target: 3, Hit: true},
		{Unit: combat.Cruiser, Ship: 1, Value: 7, Target: 7, Hit: true},
		{Unit: combat.PDS, Value: 8, Target: 5, Hit: true, Bonus: true},
	}

	groups := diceGroups(dice, map[combat.UnitType]string{combat.WarSun: "Prototype War Sun"})

	var seen int
	for _, group := range groups {
		seen += len(group.Dice)
	}
	if seen != len(dice) {
		t.Fatalf("groups hold %d dice, want %d", seen, len(dice))
	}
	want := []struct {
		label string
		dice  int
		hits  int
	}{
		{"Prototype War Sun 1", 2, 1},
		{"Prototype War Sun 2", 1, 1},
		{"Cruiser 1", 1, 1},
		{"Plasma Scoring", 1, 1},
	}
	if len(groups) != len(want) {
		t.Fatalf("%d groups, want %d: %+v", len(groups), len(want), groups)
	}
	for i, expected := range want {
		if groups[i].Label != expected.label || len(groups[i].Dice) != expected.dice || groups[i].Hits != expected.hits {
			t.Errorf("group %d = %q with %d dice and %d hits, want %q with %d and %d",
				i, groups[i].Label, len(groups[i].Dice), groups[i].Hits, expected.label, expected.dice, expected.hits)
		}
	}
}

// The group takes the faction's name for the unit, so a Sardakk cruiser is not logged
// under the standard name it never used.
func TestDiceGroupsUseTheFactionUnitName(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_faction":     {"sardakk-norr"},
		"attacker_dreadnought": {"2"},
		"defender_cruiser":     {"2"},
		"seed":                 {"555"},
	}.Encode())

	if !strings.Contains(body, "Exotrireme 1") {
		t.Error("a faction dreadnought was logged under the standard name")
	}
}

// "Attacker" alone does not say who was playing. The faction has to appear beside the
// role wherever a side is named.
func TestTheFactionIsNamedBesideItsRole(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_faction": {"federation-of-sol"},
		"attacker_war_sun": {"3"},
		"defender_faction": {"emirates-of-hacan"},
		"defender_fighter": {"1"},
	}.Encode())

	if count := strings.Count(body, `class="phase-side-faction"`); count < 4 {
		t.Errorf("%d faction labels, want one per side in the verdict, survivors, losses and log", count)
	}
	for _, want := range []string{"Federation of Sol", "Emirates of Hacan"} {
		if !strings.Contains(body, want) {
			t.Errorf("the result never names %q", want)
		}
	}
	if !strings.Contains(body, `class="winner-faction"`) {
		t.Error("the verdict does not name the winning faction")
	}
}

// A side with no faction has nothing to add, so the role stands alone rather than
// rendering an empty label.
func TestASideWithoutAFactionIsNotLabelled(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_war_sun": {"3"},
		"defender_fighter": {"1"},
	}.Encode())

	if strings.Contains(body, `class="phase-side-faction"`) || strings.Contains(body, `class="winner-faction"`) {
		t.Error("a factionless battle rendered an empty faction label")
	}
}

// "1 hits" reads as a bug in a log people scan for exactly that number.
func TestASingleHitIsReportedInTheSingular(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_cruiser": {"1"},
		"defender_carrier": {"4"},
		"seed":             {"4242"},
	}.Encode())

	if !strings.Contains(body, ">1 hit<") {
		t.Fatal("this battle no longer produces a single-hit round, so it proves nothing")
	}
	if strings.Contains(body, ">1 hits<") {
		t.Error("a single hit was reported as \"1 hits\"")
	}
}

// The engine can attribute a technology perfectly and it is still invisible if the
// template drops it, so the rendered page is checked rather than the Result alone.
func TestTheLogRendersTheTechnologyBehindEachWindow(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), strings.Join([]string{
		"attacker_name=Attacker",
		"attacker_fighter=3",
		"attacker_cruiser=2",
		"attacker_technologies=antimass-deflectors",
		"defender_name=Defender",
		"defender_pds=2",
		"defender_cruiser=1",
		"defender_technologies=graviton-laser-system",
		"defender_technologies=plasma-scoring",
		"seed=4",
	}, "&"))

	for _, want := range []string{
		"Graviton Laser System",
		"Plasma Scoring",
		"Antimass Deflectors",
		`class="phase-effect"`,
		`class="effect-owner"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the battle log never mentions %q, so the player cannot tell the card was applied", want)
		}
	}

	// The attribution has to survive into the markup, not just the wording.
	if !strings.Contains(body, "forced Attacker to assign the hits to non-fighter ships") {
		t.Error("the log does not say what Graviton Laser System actually did")
	}
}

// A side that owns nothing should see no effect rows at all, so the list cannot become
// decorative noise that appears on every window regardless of what happened.
func TestALogWithoutTechnologyHasNoEffectRows(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), strings.Join([]string{
		"attacker_name=Attacker",
		"attacker_cruiser=3",
		"defender_name=Defender",
		"defender_cruiser=3",
		"seed=4",
	}, "&"))

	if strings.Contains(body, `class="phase-effect"`) {
		t.Error("a battle with no technology still rendered technology attributions")
	}
}

// The bonus die sits in the same list as the ships' own dice, so without a marker of its
// own it reads as though some unit rolled it. Only the technology die may carry it.
func TestOnlyTheTechnologyDieIsMarkedAsBonus(t *testing.T) {
	groups := diceGroups([]combat.Die{
		{Unit: combat.PDS, Ship: 1, Value: 9, Target: 6, Hit: true},
		{Unit: combat.PDS, Ship: 2, Value: 3, Target: 6},
		{Unit: combat.PDS, Value: 8, Target: 6, Hit: true, Bonus: true},
	}, nil)

	if len(groups) != 3 {
		t.Fatalf("%d groups, want 3: %+v", len(groups), groups)
	}
	for i, group := range groups[:2] {
		if group.Bonus {
			t.Errorf("group %d (%s) is a ship's own volley but is marked as a technology die", i, group.Label)
		}
	}
	if !groups[2].Bonus {
		t.Error("the Plasma Scoring die is not marked, so the log cannot set it apart from a ship's roll")
	}
}

// The marker is only worth anything if it survives into the page the player reads.
func TestTheTechnologyDieIsSetApartInTheRenderedLog(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), strings.Join([]string{
		"attacker_name=Attacker",
		"attacker_cruiser=2",
		"defender_name=Defender",
		"defender_pds=2",
		"defender_cruiser=1",
		"defender_technologies=plasma-scoring",
		"seed=4",
	}, "&"))

	for _, want := range []string{"from-tech", "tech-die-tag"} {
		if !strings.Contains(body, want) {
			t.Errorf("the rendered log never marks the bonus die with %q", want)
		}
	}

	// A battle without the card must not decorate ordinary dice.
	plain := resolveBody(t, newTestApp(t).Handler(), strings.Join([]string{
		"attacker_name=Attacker",
		"attacker_cruiser=2",
		"defender_name=Defender",
		"defender_pds=2",
		"seed=4",
	}, "&"))
	if strings.Contains(plain, "from-tech") {
		t.Error("a battle with no technology still marked a die as coming from a card")
	}
}

// Each timing window has to say what it killed. The engine records losses against the
// side that suffered them, and the panel is headed with that side's name, so the label
// has to distinguish what a side lost from what it destroyed.
func TestEveryWindowReportsWhatItDestroyed(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), strings.Join([]string{
		"attacker_dreadnought=2", "attacker_cruiser=2", "attacker_fighter=4",
		"attacker_carrier=1", "attacker_infantry=3",
		"attacker_technologies=assault-cannon",
		"defender_destroyer=2", "defender_fighter=3", "defender_pds=2",
		"defender_infantry=3", "defender_cruiser=1",
		"invade=on", "seed=7",
	}, "&"))

	if !strings.Contains(body, `class="phase-losses"`) {
		t.Fatal("no window reports the units it destroyed")
	}
	if !strings.Contains(body, `class="phase-losses-label">Destroyed<`) {
		t.Error("the losses are not labelled, so it is unclear whether a side lost or killed them")
	}

	// Assault Cannon kills a ship in a window that has no dice at all, so a log that
	// only reported losses alongside a roll would miss it.
	start := sectionOf(t, body, "Start of Space Combat")
	if !strings.Contains(start, "phase-losses") || !strings.Contains(start, "Destroyer") {
		t.Errorf("Start of Space Combat does not report the Assault Cannon kill:\n%s", start)
	}
}

// A window where nothing died must not render an empty red band, and one where the only
// thing to report is a loss must not render an empty note paragraph beneath it.
func TestAWindowWithoutLossesRendersNoLossRow(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), strings.Join([]string{
		"attacker_cruiser=1", "defender_cruiser=1", "seed=4",
	}, "&"))

	// "Announce retreats" resolves no dice and destroys nothing.
	retreats := sectionOf(t, body, "Announce retreats")
	if strings.Contains(retreats, "phase-losses") {
		t.Errorf("a window where nothing died still rendered a losses row:\n%s", retreats)
	}
	if strings.Contains(body, `<p class="damage">`+"\n  </p>") {
		t.Error("an empty damage note was rendered")
	}
}

// hasNotes decides whether the secondary line appears at all. Destroyed units are listed
// on their own now, so they must not by themselves keep the note paragraph alive.
func TestDestroyedUnitsAloneDoNotProduceANote(t *testing.T) {
	notes := hasNotes

	if notes(combat.Damage{Destroyed: map[combat.UnitType]int{combat.Cruiser: 2}}) {
		t.Error("destroyed units alone produced a note, which would render an empty line")
	}
	for name, damage := range map[string]combat.Damage{
		"sustained":  {Sustained: map[combat.UnitType]int{combat.Dreadnought: 1}},
		"repaired":   {Repaired: map[combat.UnitType]int{combat.Dreadnought: 1}},
		"cancelled":  {Cancelled: 1},
		"unassigned": {Unassigned: 1},
	} {
		if !notes(damage) {
			t.Errorf("%s produced no note, so it would be dropped from the log", name)
		}
	}
	if notes(combat.Damage{}) {
		t.Error("an empty Damage produced a note")
	}
}

// sectionOf returns the markup of the first phase whose heading contains label, up to
// the start of the next phase, so an assertion can be scoped to one timing window
// instead of matching anywhere in the log.
// flatten collapses the template's indentation so an assertion can read the way the
// markup reads on screen rather than matching incidental whitespace.
func flatten(fragment string) string {
	return strings.Join(strings.Fields(fragment), " ")
}

// destroyedUnits gathers every unit named in a "Destroyed" row across the whole log, so
// a test can ask what died without caring which window did the killing.
func destroyedUnits(body string) string {
	var found []string
	for rest := body; ; {
		start := strings.Index(rest, `<span class="phase-lost">`)
		if start < 0 {
			return strings.Join(found, " | ")
		}
		rest = rest[start:]
		end := strings.Index(rest, "</span>")
		if end < 0 {
			return strings.Join(found, " | ")
		}
		found = append(found, flatten(stripTags(rest[:end])))
		rest = rest[end:]
	}
}

// stripTags drops markup so a unit row reduces to the words a reader sees.
func stripTags(fragment string) string {
	var out strings.Builder
	depth := 0
	for _, r := range fragment {
		switch {
		case r == '<':
			depth++
		case r == '>':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			out.WriteRune(r)
		}
	}
	return out.String()
}

func sectionOf(t *testing.T, body, label string) string {
	t.Helper()
	const marker = `<details class="phase"`
	for rest := body; ; {
		start := strings.Index(rest, marker)
		if start < 0 {
			t.Fatalf("no phase in the log matched %q", label)
		}
		rest = rest[start+len(marker):]
		section := rest
		if next := strings.Index(rest, marker); next >= 0 {
			section = rest[:next]
		}
		if strings.Contains(section, label) {
			return section
		}
	}
}

// A unit type that is wiped out entirely disappears from Remaining, so a list built from
// the survivors alone would quietly drop it in the very window that killed it. The last
// Destroyer must still be shown falling from 1 to 0.
func TestAUnitTypeWipedOutStillAppearsInTheWindowThatKilledIt(t *testing.T) {
	list := unitDeltas(
		map[combat.UnitType]int{combat.Fighter: 3, combat.Destroyer: 1},
		map[combat.UnitType]int{combat.Fighter: 2},
		map[combat.UnitType]int{combat.Fighter: 1, combat.Destroyer: 1},
		nil,
	)

	got := map[combat.UnitType]unitDeltaData{}
	for _, delta := range list.Deltas {
		got[delta.Unit] = delta
	}
	if len(got) != 2 {
		t.Fatalf("got %d rows, want a row for the fighters and one for the destroyer: %+v", len(got), list.Deltas)
	}
	if destroyer := got[combat.Destroyer]; destroyer.Before != 1 || destroyer.After != 0 || destroyer.Lost != 1 {
		t.Errorf("the destroyed destroyer reads %d -> %d (lost %d), want 1 -> 0 (lost 1)",
			destroyer.Before, destroyer.After, destroyer.Lost)
	}
	if fighters := got[combat.Fighter]; fighters.Before != 3 || fighters.After != 2 || fighters.Lost != 1 {
		t.Errorf("the fighters read %d -> %d (lost %d), want 3 -> 2 (lost 1)",
			fighters.Before, fighters.After, fighters.Lost)
	}
	if list.Empty {
		t.Error("two surviving fighters are not an empty force")
	}
}

// Untouched unit types still have to be listed, but marking them as changed would put a
// pointless "2 -> 2" on every quiet row.
func TestAUnitTypeThatSurvivedIntactIsNotMarkedAsChanged(t *testing.T) {
	list := unitDeltas(
		map[combat.UnitType]int{combat.Dreadnought: 2},
		map[combat.UnitType]int{combat.Dreadnought: 2},
		nil,
		nil,
	)
	if len(list.Deltas) != 1 {
		t.Fatalf("got %d rows, want one: %+v", len(list.Deltas), list.Deltas)
	}
	if list.Deltas[0].Changed() {
		t.Error("a dreadnought pair that nothing touched should not be flagged as changed")
	}
}

// A force wiped out completely should say so rather than render an empty list that reads
// as missing data.
func TestAForceWipedOutStillExplainsWhatItLost(t *testing.T) {
	list := unitDeltas(map[combat.UnitType]int{combat.Fighter: 2}, nil,
		map[combat.UnitType]int{combat.Fighter: 2}, nil)
	if len(list.Deltas) != 1 || list.Deltas[0].After != 0 || list.Deltas[0].Lost != 2 {
		t.Fatalf("the dead fighters should still be listed falling to zero, got %+v", list.Deltas)
	}
	// "None" printed above a list of the ships that just died contradicts itself.
	if list.Empty {
		t.Error("a force with rows explaining its losses should not also be labelled empty")
	}
}

// Once a force is gone it has nothing left to explain, and a bare list would read as
// missing data rather than an annihilated fleet.
func TestAForceThatWasAlreadyGoneIsReportedAsEmpty(t *testing.T) {
	if list := unitDeltas(nil, nil, nil, nil); !list.Empty || len(list.Deltas) != 0 {
		t.Errorf("an absent force should be empty with no rows, got %+v", list)
	}
}

// Faction ships are renamed, and the per-window list has to use the same name as the rest
// of the page rather than falling back to the generic profile.
func TestUnitDeltasUseTheFactionNameForARenamedShip(t *testing.T) {
	list := unitDeltas(
		map[combat.UnitType]int{combat.Flagship: 1},
		map[combat.UnitType]int{combat.Flagship: 1},
		nil,
		map[combat.UnitType]string{combat.Flagship: "Duha Menaimon"},
	)
	if len(list.Deltas) != 1 || list.Deltas[0].Name != "Duha Menaimon" {
		t.Errorf("got %+v, want the flagship named Duha Menaimon", list.Deltas)
	}
}

// The whole point of the feature: a reader should be able to see a unit type shrink
// inside a single window without cross-referencing the panel above.
func TestTheRenderedLogShowsAUnitTypeShrinkingWithinAWindow(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_dreadnought": {"3"},
		"attacker_cruiser":     {"2"},
		"defender_fighter":     {"4"},
		"defender_destroyer":   {"2"},
		"seed":                 {"7"},
	}.Encode())

	if !strings.Contains(body, `class="unit-delta"`) {
		t.Fatal("no window reported a unit type changing, yet ships were destroyed")
	}
	if !strings.Contains(body, `class="unit-lost"`) {
		t.Error("a window that destroyed units should show how many of that type it took")
	}
	if !strings.Contains(flatten(body), `<span class="unit-arrow" aria-hidden="true">&rarr;</span>`) {
		t.Error("the before and after counts should be joined by an arrow")
	}
}

// A quiet window must not sprout deltas, otherwise every timing window would look like a
// bloodbath.
func TestAWindowThatChangedNothingRendersNoDeltas(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_dreadnought": {"2"},
		"defender_dreadnought": {"2"},
		"seed":                 {"3"},
	}.Encode())

	opening := flatten(sectionOf(t, body, "Anti-Fighter Barrage"))
	if strings.Contains(opening, `class="unit-delta"`) {
		t.Errorf("no fighters were present, so the barrage window should show no change: %s", opening)
	}
}

// Ships that withdraw leave the board without dying. Subtracting the two counts would
// brand a clean retreat as a massacre, so the loss figure comes from what the window
// actually destroyed rather than from the difference.
func TestRetreatingShipsAreNotCountedAsCasualties(t *testing.T) {
	list := unitDeltas(
		map[combat.UnitType]int{combat.Dreadnought: 4, combat.Cruiser: 2},
		nil,
		nil,
		nil,
	)
	for _, delta := range list.Deltas {
		if delta.Lost != 0 {
			t.Errorf("%s withdrew, but the log claims %d were destroyed", delta.Unit, delta.Lost)
		}
		if delta.Before == 0 || delta.After != 0 {
			t.Errorf("%s should read as leaving the board, got %d -> %d", delta.Unit, delta.Before, delta.After)
		}
	}
	if len(list.Deltas) != 2 {
		t.Fatalf("both ship types should still be listed, got %+v", list.Deltas)
	}
}

// The end-to-end version of the same rule: a retreat window must show the fleet leaving
// without painting a red loss count on any of its ships.
func TestARetreatWindowShowsNoCasualtiesInTheRenderedLog(t *testing.T) {
	body := resolveBody(t, newTestApp(t).Handler(), url.Values{
		"attacker_dreadnought":   {"4"},
		"attacker_cruiser":       {"2"},
		"attacker_retreat_round": {"2"},
		"defender_destroyer":     {"2"},
		"defender_fighter":       {"2"},
		"seed":                   {"9"},
	}.Encode())

	retreat := flatten(sectionOf(t, body, "round 2 · Retreat"))
	if !strings.Contains(retreat, `class="unit-delta"`) {
		t.Fatalf("the retreat window should show the fleet leaving: %s", retreat)
	}
	if strings.Contains(retreat, `class="unit-lost"`) {
		t.Errorf("ships that retreated were rendered as destroyed: %s", retreat)
	}
	if strings.Contains(retreat, "bloodied") {
		t.Errorf("a bloodless retreat should not be tinted as a loss: %s", retreat)
	}
}
