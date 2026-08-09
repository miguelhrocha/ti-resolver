# TI Battle Resolver

A server-rendered Twilight Imperium 4th Edition combat and invasion resolver built with Go, HTMX, and hyperscript.

## Run

```sh
go run .
```

Open <http://localhost:8080>. Set `PORT` to use another port.

| Variable | Purpose |
| --- | --- |
| `PORT` | Listening port. Defaults to `8080`. |
| `TI_ICON_DIR` | Optional directory of your own faction and unit artwork. See [Artwork](#artwork). |
| `TLS_CERT`, `TLS_KEY` | Optional PEM paths. Set both to serve HTTPS directly. Leave unset behind a proxy. |
| `HTTP_REDIRECT_ADDR` | Optional, only with direct TLS. For example `:80`, to redirect plain HTTP to HTTPS. |

## Deploying

The binary embeds every template, stylesheet, and icon, so a deployment is one static
file with no runtime assets and no database.

### HTTPS

The app is scheme agnostic: it sets no cookies, issues no redirects, and builds no
absolute URLs. **On any platform that terminates TLS for you, there is nothing to
change.** It serves plain HTTP on `$PORT` and reads `X-Forwarded-Proto` to decide
whether to send HSTS.

#### Railway

Railway already provisions and renews certificates for both `*.up.railway.app` and any
custom domain, so **HTTPS needs no configuration at all**. Connect the repository and
Railway builds it with Railpack, which detects Go on its own. There is no build file to
add: Railway injects `PORT`, which the server already honours, and the app binds all
interfaces.

`railway.json` only configures the deploy, not the build, so it applies whichever
builder you use:

- the health check points at `/healthz`, a cheap endpoint that does not render the
  whole page on every poll;
- `SIGTERM` drains in-flight requests before exit, so a redeploy does not cut off a
  battle that is mid-resolution.

Do **not** set `TLS_CERT` or `TLS_KEY` on Railway. TLS is terminated at Railway's edge
and the container must speak plain HTTP; the server reads `X-Forwarded-Proto` to decide
whether to send HSTS.

> A `Dockerfile` in the repository **root** always takes priority on Railway and cannot
> be overridden from `railway.json`. That is why the optional one lives in
> `deploy/Dockerfile`, where it cannot hijack the Railpack build. Move it to the root
> only if you deliberately want container builds.

#### Containers

The optional `deploy/Dockerfile` pins the Go toolchain and produces an ~18 MB
`distroless/static` image running as a non-root user. Build it from the repository
root:

```sh
docker build -f deploy/Dockerfile -t ti-resolver .
docker run -p 8080:8080 ti-resolver
```

#### Serving TLS directly

Only needed when this binary is itself exposed to the internet, for example on a VPS
with no reverse proxy:

```sh
TLS_CERT=/etc/ti/fullchain.pem TLS_KEY=/etc/ti/privkey.pem \
  PORT=443 HTTP_REDIRECT_ADDR=:80 ./ti-resolver
```

There is no built-in ACME client, which keeps the module dependency free. For automatic
certificates, put Caddy in front and keep the app on plain HTTP.

### Security headers

Every response carries a strict `Content-Security-Policy` (`default-src 'none'`, no
`unsafe-inline`, no `unsafe-eval`), plus `X-Content-Type-Options`, `Referrer-Policy`,
and `Cross-Origin-Opener-Policy`. `Strict-Transport-Security` is sent only when the
request actually arrived over TLS, directly or through a proxy, because browsers ignore
it on plain HTTP anyway.

The policy is verified in a real browser, not just asserted: htmx and hyperscript both
run under it. Two things are load-bearing and should not be changed casually:

- The htmx and hyperscript tags carry Subresource Integrity hashes and pin exact file
  paths, so the CDN cannot silently serve different code.
- `<meta name="htmx-config" content='{"includeIndicatorStyles":false}'>` stops htmx
  injecting its own `<style>` element, which `style-src 'self'` would otherwise block.
  This project styles `.htmx-request` itself, so nothing is lost.

If you would rather not depend on a CDN at all, both libraries are permissively
licensed (htmx is 0BSD, hyperscript is BSD-2-Clause), so you may vendor them into
`static/` and tighten the policy to `script-src 'self'`. Unlike the artwork, that is
legally straightforward.

## Interface

Both sides sit side by side and are colour-coded throughout: the attacker is gold, the defender is cyan, and the same colours carry into the survivor, loss, and per-phase panels of the result log.

- A live **ship and ground tally** in each fleet header counts what you have entered, and rows with units in them light up, so a fleet is readable at a glance.
- **Clear counts** zeroes one side without touching the other.
- The **faction picker** is a searchable combobox that matches on faction name, flagship name, and expansion, and loads the chosen faction's flagship profile automatically.
- The **Resolve activation** button sticks to the bottom of the viewport, so a long form never hides it.
- The result log numbers every timing window and can be collapsed or expanded in one click.

Everything is server-rendered. HTMX posts the form and swaps in the result; hyperscript drives the combobox, the tallies, and the casualty reorder list. There is no build step and no JavaScript bundle.

## Rules coverage

### Units

- Level I units by default, with independent Fighter II, Destroyer II, Cruiser II, Carrier II, Dreadnought II, Infantry II, and PDS II upgrades
- Prophecy of Kings Mechs
- Sustain Damage and automatic casualty assignment

### Combat stages

- Space Cannon Offense
- Start of Space Combat, including Assault Cannon and Mentak Ambush
- Anti-Fighter Barrage with level-specific Destroyer profiles and fighter-only casualties
- Every space combat round: announce retreats, make combat rolls, assign hits, and retreat
- Invasion: Bombardment, Commit Ground Forces, Space Cannon Defense, Magen Defense Grid, ground combat, and Establish Control
- Planetary Shield and War Sun interaction

### Technology

| Technology | Effect |
| --- | --- |
| Antimass Deflectors | -1 to opposing Space Cannon rolls |
| Assault Cannon | Destroys 1 opposing non-fighter ship with 3+ non-fighter ships |
| Duranium Armor | Repairs 1 damaged unit after each combat round |
| Graviton Laser System | Assigns Space Cannon hits to non-fighter ships first |
| Magen Defense Grid | 1 hit at the start of ground combat while holding a PDS |
| Plasma Scoring | +1 die to Space Cannon and Bombardment rolls |
| X-89 Bacterial Weapon | Destroys all ground forces when Bombardment hits |

### Factions and flagships

All 24 Prophecy of Kings factions plus The Council Keleres are selectable from a searchable dropdown, sorted alphabetically while ignoring a leading "The". Search matches the faction name, its identifier, its expansion, and its flagship name.

Choosing a faction **automatically selects that faction's flagship**. The flagship row shows the real name and stat line, and the engine rolls the correct combat, Anti-Fighter Barrage, Space Cannon, and Bombardment values. Flagship special abilities that change a battle are modeled for:

| Faction | Flagship | Modeled ability |
| --- | --- | --- |
| The Argent Flight | Quetzecoatl | Opponents cannot use Space Cannon against its ships |
| The L1Z1X Mindnet | [0.0.1] | Hits are assigned to non-fighter ships first |
| The Mentak Coalition | Fourth Moon | Opposing ships cannot use Sustain Damage |
| The Naaz-Rokha Alliance | Visz el Vir | Mechs roll 1 additional die |
| The Sardakk N'orr | C'Morran N'orr | +1 to the fleet's other ships |
| The Universities of Jol-Nar | J.N.S. Hylarim | Natural 9s and 10s each produce 2 extra hits |
| The Winnu | Salai Sai Corian | Rolls 1 die per opposing non-fighter ship |

Every other flagship uses its correct stat line; its non-combat ability is shown in the dropdown but is not simulated. Modeled flagship abilities switch off as soon as the flagship is destroyed.

Combat-relevant faction abilities are modeled for:

- **Sardakk N'orr** — Unrelenting
- **The Universities of Jol-Nar** — Fragile
- **The Mentak Coalition** — Ambush
- **The L1Z1X Mindnet** — Harrow
- **The Titans of Ul** — Hel-Titan PDS
- **The Naalu Collective** — Hybrid Crystal Fighter
- **The Federation of Sol** — Spec Ops

Other factions are selectable but currently contribute no combat modifier.

### Action cards and laws

Morale Boost, Fighter Prototype, Shields Holding, Prophecy of Ixth, and Publicize Weapon Schematics. Flagship abilities are no longer checkboxes: they follow the faction you pick.

### Retreat

Each side can plan a retreat independently, either on a fixed round or as soon as its surviving ships drop to a threshold. Retreats follow the real timing: they are announced at the start of a round and executed in that round's Retreat step, so the announcing side still rolls and still takes hits that round.

The defender announces first, and doing so blocks the attacker from announcing a retreat in the same round. Withdrawn ships leave the system intact, so they count as survivors and never appear in the destroyed-units summary. If the attacker retreats, the invasion is skipped.

A side that is wiped out during the round it announced simply dies: there is nothing left to withdraw, and no retreat is recorded.

### Destroyed units

Every result page ends with a per-side tally of everything removed from the board across the whole activation, including Space Cannon, Anti-Fighter Barrage, Bombardment, and ground combat. Units are listed under their faction-specific names, which is what you need for effects that capture, salvage, or score destroyed units, such as the Vuil'raith Cabal's Devour or the Nekro Virus.

### Casualty priority (advanced)

By default the resolver assigns hits from the lowest-value eligible unit upward. The advanced panel on each side lets you reorder that priority list, which also flips the Sustain Damage order so your most-protected units sustain first.

Restrictions imposed by your opponent still outrank your own preference. Graviton Laser System and the L1Z1X [0.0.1] force non-fighter casualties regardless of how you order the list.

## Automatic-resolution assumptions

The resolver uses every eligible unit ability, commits every configured attacking ground force, retreats only when you plan one, sustains damage before destroying units, and assigns casualties from the lowest-value eligible unit upward unless you override the priority.

Remaining faction abilities, leaders, relics, transport capacity, pre-combat action-card decisions, and round-by-round interactive casualty picks still require dedicated rule hooks. The engine exposes each timing window separately so those effects can be added without coupling them to the HTTP layer.

## Artwork

All faction and unit icons in `templates/sprite.html` are original abstract SVG glyphs drawn for this project. They are deliberately **not** reproductions of Fantasy Flight Games artwork.

### Why official art is not bundled

Fantasy Flight Games and Asmodee have never released the Twilight Imperium faction symbols or unit renders under a free or open licence. Their fan-content policy tolerates non-commercial personal use, but it does not grant permission to redistribute the artwork. Publishing this repository publicly *is* redistribution, so being open source and free to host does not make bundling the files permissible. Shipping them would also make the repository unsafe for anyone else to fork or mirror.

### Supplying your own artwork

Point `TI_ICON_DIR` at a directory you control that holds images you are entitled to use:

```
my-icons/
  factions/
    arborec.png
    clan-of-saar.svg
  units/
    dreadnought.png
```

```sh
TI_ICON_DIR=./my-icons go run .
```

Files are matched by faction identifier (the `data-value` in the dropdown, for example `clan-of-saar`) or unit identifier (`dreadnought`, `war_sun`, `pds`). `.svg`, `.png`, `.webp`, `.jpg`, and `.gif` are supported. Anything missing falls back to the built-in glyph, so a partial set is fine.

The directory is read at runtime and is never embedded in the binary or committed. `icons/` is listed in `.gitignore` to make accidental commits harder.
