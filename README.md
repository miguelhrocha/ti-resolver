# TI Battle Resolver

A Twilight Imperium 4th Edition combat and invasion resolver. Enter both fleets, pick
factions, technology, action cards and laws, and it plays out the entire activation:
every space combat timing window in order, then the invasion, and reports what survived
and what died on each side.

Run it locally with:

```sh
go run .
```

Open <http://localhost:8080>.

## Interface

Both sides sit side by side and are colour-coded throughout: the attacker is gold, the defender is cyan, and the same colours carry into the survivor, loss, and per-phase panels of the result log.

- A live **ship and ground tally** in each fleet header counts what you have entered, and rows with units in them light up, so a fleet is readable at a glance.
- Every count has **− and + buttons** beside it. Phones and tablets never draw the
  browser's own spinner arrows, so the fleet can be built entirely by tapping, and the
  fields ask for the numeric keypad rather than the full keyboard.
- **Clear counts** zeroes one side without touching the other.
- The **faction picker** is a searchable combobox that matches on faction name, flagship name, and expansion, and loads the chosen faction's flagship profile automatically.
- The **Resolve activation** button sticks to the bottom of the viewport, so a long form never hides it.
- The result log is grouped into stages — Space and Invasion — each colour-keyed and glyphed to match the verdict cards, so you can see where in the activation you are. Every timing window is numbered in order of play, combat rounds are labelled, and each window that rolled shows its attacker-to-defender hit score on its header, so a fully collapsed log still reads as a scoreline. Collapse or expand the whole log in one click.
- Resolving scrolls the page to the log, so the outcome is never left off screen.
- **Every window shows what it cost.** Each side's panel in a timing window carries a strength readout — `11 → 10 −1` — and each unit type underneath it carries its own, so a row reads `3 → 2× Fighter −1` instead of only listing the survivors. A unit type wiped out entirely still appears, falling to zero, in the very window that killed it; without that it would silently vanish exactly when it mattered most. The units a window destroyed are also listed on their own labelled row, so "2 Cruiser" under the Attacker never has to be guessed at as *dealt* or *suffered*.
- Shrinking is not the same as dying. A fleet that **retreats**, or ground forces stranded by a capacity shortfall, leave the board without becoming casualties, so those windows show the counts falling with no red loss figure attached — the red is reserved for units actually destroyed.
- Every roll in the log is **attributed to the ship that made it**: dice appear in rows labelled `Cruiser 1`, `Cruiser 2`, `War Sun 1`, and a unit that rolls several dice keeps them together in one row. A row that scored is marked, so you can see which ship produced which hit rather than reading an anonymous row of numbers. Faction unit names are used, so a Sardakk N'orr dreadnought is logged as `Exotrireme 1`. An extra die granted by an effect rather than rolled by a unit — Plasma Scoring's, for instance — is labelled for the effect instead of being blamed on a ship.
- Wherever a side is named — the victory card, the survivors, the destroyed units and every round of the log — the **faction is named beside the role**, in that side's colour, so "Attacker" is never anonymous. Sides left without a faction just show the role.
- A side that actually **won** gets a gold, sword-flanked victory card naming what it holds — the space area, the planet, or the whole system. Each card is keyed to its battlefield with its own glyph and colour, so a split result (one side holds space, the other holds the planet) is readable at a glance. Winning both is reported as a single **Space and planet** card rather than the same name twice; the two split apart again only when the outcomes differ. A draw or an unclaimed planet is reported plainly, because nobody won it.
- The layout adapts from a phone to a desktop: the two fleets sit side by side when there
  is room and stack when there is not, and every control stays large enough to tap.

## Reproducing a battle

Every result prints the **dice seed** that produced it. Type that seed into the optional
seed field and resolve again to replay the identical battle, roll for roll: useful for
checking a disputed result, for reporting a rules bug with an exact reproduction, or for
comparing what a different action card would have changed while holding the dice fixed.

Leave the field empty, which is the normal case, and every resolution rolls fresh dice.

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
- A capacity check after space combat, which strands ground forces left without a ship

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

Each stage of the battle log gathers the technologies that acted in it into their own
band, naming the card, who owns it, and what it changed, so you can see that Graviton
Laser System pushed the hits off your fighters rather than having to infer it from the
survivors. A die granted by a card is marked in the roll as well, rather than being
listed as though a ship had rolled it. Technology is shown in violet throughout: gold
marks the attacker and cyan the defender, and a card belongs to a side without being
that side.

A card is only listed once it actually changed the outcome: Graviton Laser System stays
quiet in a window that produced no hits, or where the target held nothing but fighters
and the hits fall through to them anyway, which is what the card's "if able" clause
means.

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

- **The Sardakk N'orr** — Unrelenting, +1 to every combat roll
- **The Universities of Jol-Nar** — Fragile, −1 to every combat roll
- **The Mentak Coalition** — Ambush, up to 2 cruisers or destroyers fire before the first round
- **The L1Z1X Mindnet** — Harrow, bombardment repeats after every round of ground combat

### Faction-specific units

Choosing a faction redraws its fleet with the units that faction actually fields: the name,
the stat line and the icon all change, and the row is marked **unique**. Several unique units
only arrive as a technology, so they appear on the *Upgrade to II* line rather than replacing
the starting unit.

| Faction | Unique unit | Difference |
| --- | --- | --- |
| The Arborec | Letani Warrior | Infantry, identical in combat |
| The Argent Flight | Strike Wing Alpha I / II | Destroyer that fights at 8+, or 7+ upgraded |
| The Embers of Muaat | Prototype War Sun | War Sun, identical in combat |
| The Federation of Sol | Spec Ops I / II | Infantry that fights at 7+, or 6+ upgraded |
| The Federation of Sol | Advanced Carrier II *(upgrade)* | Carrier that gains Sustain Damage |
| The L1Z1X Mindnet | Super-Dreadnought II *(upgrade)* | Fights at 4+ and bombards at 4+ |
| The Naalu Collective | Hybrid Crystal Fighter I / II | Fighter that fights at 8+, or 7+ upgraded |
| The Sardakk N'orr | Exotrireme I / II | Dreadnought that bombards at 4+ with 2 dice |
| The Titans of Ul | Hel-Titan I / II | PDS that fights at 7+ (6+ upgraded), sustains damage, and fights as a ground force |
| The Titans of Ul | Saturn Engine II *(upgrade)* | Cruiser that gains Sustain Damage |

Unrelenting raises combat rolls only, so a Sardakk Exotrireme still bombards at 4+.

Every resolved battle ends with a **Faction effects** section listing what each side's
faction contributed on its own, and labelling each flagship ability **Applied** or
**Manual**, so it is always clear which parts of a faction you still have to adjudicate
yourself. Other factions are selectable and roll their correct flagship stat line, but
contribute no automatic combat modifier.

### Action cards and laws

Morale Boost, Fighter Prototype, Shields Holding, Prophecy of Ixth, and Publicize Weapon Schematics. Flagship abilities are no longer checkboxes: they follow the faction you pick.

### Retreat

Each side can plan a retreat independently, either on a fixed round or as soon as its surviving ships drop to a threshold. Retreats follow the real timing: they are announced at the start of a round and executed in that round's Retreat step, so the announcing side still rolls and still takes hits that round.

The defender announces first, and doing so blocks the attacker from announcing a retreat in the same round. Withdrawn ships leave the system intact, so they count as survivors and never appear in the destroyed-units summary. If the attacker retreats, the invasion is skipped.

A side that is wiped out during the round it announced simply dies: there is nothing left to withdraw, and no retreat is recorded.

### Ground forces and capacity

Fighters and ground forces have no capacity of their own: they ride in the space area aboard other ships. Capacity is a **single shared pool** — one fighter and one infantry each take one place — and it is counted from every surviving ship, not just carriers. A Cruiser II carries 1, a Dreadnought 1, a War Sun 6, and every flagship carries between 3 and 12. Four faction ships carry a different amount from the unit they replace:

| Faction | Unit | Replaces | Standard | Faction |
| --- | --- | --- | --- | --- |
| Federation of Sol | Advanced Carrier I / II | Carrier | 4 / 6 | **6 / 8** |
| Titans of Ul | Saturn Engine I / II | Cruiser | 0 / 1 | **1 / 2** |
| Argent Flight | Strike Wing Alpha I / II | Destroyer | 0 / 0 | **1 / 1** |
| L1Z1X Mindnet | Super-Dreadnought I / II | Dreadnought | 1 / 1 | **2 / 2** |

Each unit's capacity is shown on its row in the fleet builder, and each side's header keeps a running `carrying N / capacity M` readout that turns red when the fleet is over its limit. It updates as counts and upgrades change, so an illegal fleet is visible before the battle rather than as units removed halfway down the log. Defending ground forces drop out of the count as soon as a planet is in play, which matches how the resolver treats them.

Fighters and ground forces do **not** count against capacity during combat, and the check is made *after* the space winner is decided — so a side can win a space combat with units it then has to remove. The resolver follows that timing exactly: the check runs immediately after the space winner is known, and the battle log records it as its own **After space combat · Capacity** window naming the shortfall, so those losses are attributed rather than appearing from nowhere. Because the owning player chooses what to drop, the removal follows that side's casualty priority, and the drag-and-drop order applies to it.

This is what strands troops when the ship carrying them dies. Losing your only carrier while three destroyers survive leaves nothing to hold the infantry, even though the fleet won.

**Fighter II** takes fighters out of this check. Its text reads *"fighters in excess of your ships' capacity count against your fleet pool"*, so an upgraded fighter is never removed for want of a berth — the overflow becomes a fleet pool cost after the battle instead. Ground forces get no such clause, so with Fighter II the hold is contested by ground forces alone and only they can be left behind. The capacity window says as much when it happens, because fighters silently surviving a shortfall otherwise looks like the check simply missed them. The `carrying / capacity` readout in the fleet builder follows the same rule, so it never warns about fighters that are in no danger.

Three cases are deliberately left alone:

- **Defending garrisons.** Defending ground forces stand on the planet rather than in the space area whenever a planet is in play: an invasion, a Planetary Shield, or a defending PDS. Ground forces on planets never count against capacity, so losing the defending fleet leaves the garrison intact and the invasion still has to be fought. That side's *fighters* are still subject to the check.
- **Retreats.** Withdrawn ships carry their troops out of the system, so a retreating side keeps its ground forces and they never count as losses.
- **Sides that brought no ships.** Nothing was ever transporting them, so they are standing on a planet and nothing strands them.

The Titans of Ul's Hel-Titan counts as a ground force and as a structure. Structures are built on a planet, so it is never stranded.

### Invasions that cannot happen

An invasion is only resolved when the attacker actually has something to land. If the winning fleet carries no transportable ground forces the resolver skips it outright and records a single **Invasion · skipped** window explaining why, rather than a run of empty Bombardment, Commit, and Establish Control phases.

"Transportable" is read from the unit profiles rather than hardcoded to Infantry and Mech, so a faction that turns some other unit into a carried ground force is counted automatically. Structures are excluded: the Hel-Titan is both a structure and a ground force, but its own rules text says it cannot be transported, so it defends the planet it stands on and can never be committed to an invasion of someone else's. A **defending** Hel-Titan still has to be fought on the ground.

The reason given names the real cause, checked in order: the attacker retreated, the attacker did not win the space area, the attacker's only ground forces are structures, or the attacker has none left at all — including troops destroyed alongside the fleet that was carrying them, since the check runs after the capacity step.

### Destroyed units of everything removed from the board across the whole activation, including Space Cannon, Anti-Fighter Barrage, Bombardment, and ground combat. Units are listed under their faction-specific names, which is what you need for effects that capture, salvage, or score destroyed units, such as the Vuil'raith Cabal's Devour or the Nekro Virus.

### Casualty priority (advanced)

By default the resolver assigns hits from the lowest-value eligible unit upward. The advanced panel on each side lets you reorder that priority list, which also flips the Sustain Damage order so your most-protected units sustain first.

Reorder it by dragging any part of a row, or with the ↑ / ↓ buttons on each row. On a touch screen a row is picked up by holding it briefly, which is what keeps a downward drag distinct from scrolling the page; the ⠿ handle skips the hold and drags immediately. The arrow buttons always take precedence over the drag, so they stay reliable for nudging a row one place and are the way to reorder from the keyboard. "Reset to default" restores the original order.

Restrictions imposed by your opponent still outrank your own preference. Graviton Laser System and the L1Z1X [0.0.1] force non-fighter casualties regardless of how you order the list.

## Automatic-resolution assumptions

The resolver uses every eligible unit ability, commits every configured attacking ground force, retreats only when you plan one, sustains damage before destroying units, and assigns casualties from the lowest-value eligible unit upward unless you override the priority.

Every unit rolls its own dice, independently: three cruisers draw three separate rolls, and a unit with more than one combat die rolls each of them separately too. No result is ever shared between units, and the best roll is never applied to more than the unit that made it. The log shows this per ship so you can check it.

Remaining faction abilities, leaders, relics, per-ship capacity limits, pre-combat action-card decisions, and round-by-round interactive casualty picks still require dedicated rule hooks. The engine exposes each timing window separately so those effects can be added without coupling them to the HTTP layer.

## Artwork

All faction and unit icons in `templates/sprite.html` are original abstract SVG glyphs drawn for this project. They are deliberately **not** reproductions of Fantasy Flight Games artwork. The victory banner uses Unicode emoji, which are rendered by the reader's own system font and so are not bundled either.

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
    sardakk-norr-dreadnought.png
```

```sh
TI_ICON_DIR=./my-icons go run .
```

Files are matched by faction identifier (the `data-value` in the dropdown, for example `clan-of-saar`) or unit identifier (`dreadnought`, `war_sun`, `pds`). Naming a unit file `<faction>-<unit>` gives that faction's unique unit its own art, so `units/sardakk-norr-dreadnought.png` is used for the Exotrireme. `.svg`, `.png`, `.webp`, `.jpg`, and `.gif` are supported.

Anything missing falls back in order: faction-specific unit art, then the faction glyph for a
unique unit, then the generic unit glyph. A partial set is fine.

The directory is read at runtime and is never embedded in the binary or committed. `icons/` is listed in `.gitignore` to make accidental commits harder.

## Deploying

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | Port to listen on |
| `TI_ICON_DIR` | unset | Directory of artwork to serve, as above |
| `TI_BASE_URL` | derived from the request | Public origin used for the canonical link, `og:url`, and the sitemap |

`TI_BASE_URL` is only needed when the public address is not something the request
describes. Normally the origin is read from the request, honouring `X-Forwarded-Proto`
and `X-Forwarded-Host` so it is correct behind a TLS-terminating proxy. A `Host` that is
not a plausible hostname is refused rather than written into the page, so a poisoned
header cannot plant a canonical link pointing somewhere else.

### Page weight

Responses are gzipped, which takes a first visit from roughly 218 KB to 47 KB. Embedded
assets are compressed once at start-up rather than per request, and each is served with an
ETag derived from its contents, so a returning visitor revalidates into an empty `304`
instead of downloading the bundle again.

There is no build step and no minification. Most of what minifying would remove is
already handled by compression: htmx ships minified, and gzipping the hand-written CSS
and JavaScript removes about 73% of them on its own. Minifying the remainder as well
would save roughly a further 6 KB, which is not worth either a build step or a
hand-rolled minifier in a project with no dependencies.

### Search engines and link previews

The page carries a canonical link, a description, and Open Graph and Twitter card tags,
and the app serves `/robots.txt` and `/sitemap.xml`. The `/battle/` routes return
fragments meant to be swapped into the page, so they are disallowed to crawlers: indexed
on their own they would appear as bodiless results.

To get a large image when the link is shared, drop a 1200x630 PNG at
`static/social-card.png` and rebuild. A screenshot of a resolved battle works well. The
tags adjust to it automatically, and while the file is absent no `og:image` is advertised
at all, because platforms cache a failed image fetch.

## Contributing

Rules disagreements are the most valuable kind of issue. Include the seed printed with
the result, both fleets, and the rule you expected to apply, and the exact battle can be
replayed.

```sh
go test ./...
```

## Licence

MIT, see [LICENSE](LICENSE). Twilight Imperium and Prophecy of Kings are trademarks of
Fantasy Flight Games; this is an unofficial fan tool with no affiliation or endorsement.
Bundled third party components are listed in [NOTICE](NOTICE).
