# WoWSims Desktop

A desktop app that sims your own WoW Forever characters. The WoWSims Link addon exports each character you log in
on; the app picks the export up, sims it and shows:

- **Your characters** across realms, with the last DPS of each.
- **The character pane**: gear with upgrade badges, both talent specs (dual spec), the key stats with the hit cap, the
  talent trees, and the ways to play the spec (weave, turret, melee) simmed side by side. **Compare talents** sims your
  gear under your other spec's talents, every preset build of your class and any talent string or Wowhead link you
  paste, each with the rotation made for it.
- **Upgrade Finder**: the site's Drops mode on your own gear. Pick where you can get loot (raids, dungeons, world
  drops, quests, reputation, crafting, vendors, or one boss), and every item there you could wear is simmed by itself
  in what you wear now. It shows your best drop, the boss or source to farm first, each source's gains, and with
  Calculate combined gain what a boss's upgrades add worn together. Tanks rank on TPS, DTPS or TMI.
- **Top Gear**: pick the boss you fight; the app finds the best set from your gear, bags and bank for it, trying the
  enchants you tick on each slot (your own and the spec's preset gear's to start with), and puts it on in game on your
  next /reload. Tanks rank on TPS, DTPS or TMI.
- **Quick Sim**: a damage meter of what you wear, against a practice target or any boss.

Most of it needs no click. After each export (a /reload or a logout in game) the app sims what changed for the
character's active spec on its own: a Quick Sim, the Upgrade Finder and Top Gear, on the options you last ran each
with, so the answers and the item tooltips are ready when you open it or log back in. A result that still matches the
character is not simmed again, and a run you start goes first: it stops the background one, which picks up later.
Every tool sims the one fight picked under the tabs, keeps its last result across restarts, and says when your gear,
bags, talents or fight have changed since.

Results go back to the game too: item tooltips show what an item adds, and `/wsl equip` puts on the set the app sent.
The addon reads your bags whenever they change and your bank whenever you have it open; the game writes what it read
to disk on a /reload or a logout, and the app picks it up then.

The sim is [wowsims/forever](https://github.com/wowsims/forever), built in as a Go library and run on every core.

## A look at it

The screenshots are of a level 60 Orc Survival hunter in the preset raid gear, with Leatherworking, a few raid drops
and pre-raid pieces in the bags, simmed against the 3 minute boss.

### The character pane

The gear with the Upgrade Finder's best gain on each slot, the key stats with the hit cap, every way to play the spec
simmed with the character's own talents and gear, the talent trees, and Compare talents with every preset build of
the class and a pasted Wowhead link:

![The character pane](docs/screenshots/character.png)

### Upgrade Finder

The raids and Leatherworking ticked (the defaults at 60), with Calculate combined gain on. Each source is a card with
every drop's gain in the character's gear; Farm first weighs a boss's upgrades against its whole loot table, and
Together is what the boss's upgrades add worn at once:

![The Upgrade Finder's sources view](docs/screenshots/upgrade-finder.png)

The Items view lists the upgrades by slot, each with its 95% margin:

![The Upgrade Finder's items view](docs/screenshots/upgrade-finder-items.png)

All sources picks raids, dungeons (with their level), world drops, quests, crafting, reputation and vendors, down to
one boss. Choose items takes single items out, by name, source, zone, armor type or item level:

![Where to look](docs/screenshots/upgrade-finder-sources.png)

![Choose items](docs/screenshots/upgrade-finder-items-dialog.png)

### Top Gear

The best set from the gear, bags and bank for the fight, with each slot's ticked enchants tried on every item there:
the swaps and enchants it makes, and the runners-up. The enchants already on your items, worn or carried, start
ticked and are marked with the item that has them (✓, and an E on the item); in the result an item that keeps its own
enchant says so, and an enchant you still have to put on says apply it. Make a set in game puts the items on with `/wsl equip` after the
next /reload; the enchants you apply yourself:

![Top Gear](docs/screenshots/top-gear.png)

A result says when it was simmed and on what. Once the gear, the bags, the talents or the fight change, it says so,
with Run again:

![A stale result](docs/screenshots/stale.png)

### Quick Sim

A damage meter of what the character wears against the fight, with when it runs out of mana and the hit cap:

![Quick Sim](docs/screenshots/quick-sim.png)

## How it fits together

| Path | What |
| --- | --- |
| `addon/WoWSimsLink` | The in-game addon (Lua). The app installs it from its own copy. |
| `internal/luasv` | Reads and writes the Lua of SavedVariables files. |
| `internal/wow` | Finds the install, watches the export files, writes the addon's inbox, installs the addon. |
| `internal/character` | Reads a character's export and turns it into the sim's player: race, gear, talents, professions. |
| `internal/sims` | Quick Sim, playstyles, talent comparison, Top Gear and the Upgrade Finder, on the sim's bulk ranking. Fights and bosses. |
| `internal/simdata` | The talent trees and SIML presets copied from the sim's repo (`make sim-data`). |
| `internal/app` | The methods the UI calls. |
| `internal/api` | What they take and return. `frontend/src/api/types.ts` mirrors it by hand. |
| `frontend` | The UI: React 19, Vite. |
| `cmd/devserver` | The app's methods over HTTP, to run the UI in a browser. |
| `third_party/forever` | The sim, as a git submodule pinned to a commit. |

[docs/CONTRACTS.md](docs/CONTRACTS.md) has the two files the addon and the app swap and every method.

## Setup

Go 1.27, Node 26, `protoc` and `protoc-gen-go` (as the sim's repo needs).

```sh
git submodule update --init --depth 1
make setup            # the sim's Go protos, the presets copy, npm install
make test             # the Go tests
make addon-test       # the addon's offline harness
make dev              # the UI and the app's methods on http://127.0.0.1:34115
make build-windows    # build/bin/WoWSims.exe
```

`make dev` reads the real install. `go run -tags with_db ./cmd/devserver -state <file>` keeps its settings in another
file, and `?fake` in the URL runs the UI on sample data without the Go side.

To move to a newer sim: check out the commit in `third_party/forever`, then `make sim-protos sim-data` and commit the
submodule and `internal/simdata/files` together.

## What the app sims

Specs with SIML presets in the sim: Hunter, Balance Druid, Retribution and Protection Paladin, Shadow Priest,
Elemental and Enhancement Shaman. Other specs show their gear and talents with a note; they follow as the sim moves
their presets to SIML. A spec's playstyles are its preset builds; the app takes the build's rotation, buffs and
consumables and puts the character's own race, gear, talents and professions in.

Dungeon bosses come from the item database's drop sources. Their levels come from the Dungeon Journal addon when you
have it installed, and are estimated from their loot otherwise; their creature type is not known yet.

## Releases and updates

The workflows under `.github/workflows`:

| Workflow | When | What |
| --- | --- | --- |
| CI | every push and pull request | The Go tests, the addon harness, `go vet`, and that `internal/simdata` matches the submodule. |
| Release | a tag `v1.2.3`, or called | Builds Windows (zip of the .exe), macOS (universal .app, zipped) and Linux (tar.gz with a desktop entry), plus the addon zip and SHA256SUMS, and publishes a GitHub release. |
| Daily update | every day at 05:17 UTC | Moves the sim to wowsims/forever's master and the addon's Interface to the live Forever build (Blizzard's patch server), tests, commits to main, tags the next patch version and releases it. Nothing new, no release. |
| Raid data | by hand | Reads the raids on Warcraft Logs again and opens a pull request when `internal/sims/raids.json` changes. |

Game patches reach the app two ways: the item database, spells and hotfixes through the sim (wowsims/forever
regenerates them), and the addon's Interface through the daily update, which also raises the addon's version so the
app puts the new addon into the AddOns folder on its next start. A new raid or boss needs its creature types and
damage split added to `tools/raidlogs/build.py`'s TABLE, then the Raid data workflow.

The app updates itself. At start and every hour it asks GitHub for the newest release; when one is out it downloads
the file for its system in the background, checks it against the release's SHA256SUMS, and asks once whether to
restart into it (the title bar keeps a "Restart to update" button for later). It then moves the running app aside
(`WoWSims.exe.old`, or the old `.app` bundle), puts the new one in its place, starts it and quits; the new copy
deletes the old one. A copy in a folder it cannot write to (Program Files) sends the player to the release page
instead. While a newer app is out, the inbox says so and the addon prints it in game after a /reload.

A build knows its repository from `-X .../internal/app.UpdateRepo=owner/repo`, which the release sets; a local build
never asks. `internal/updater` has the tests; the whole update was also run on Windows against a fake GitHub
(0.4.0 found 0.4.1, downloaded and checked it, swapped itself while running and started 0.4.1).

Settings the repository needs:

- Actions may write: Settings → Actions → General → Workflow permissions → Read and write. The daily update pushes to
  `main`, so a branch rule on `main` has to let `github-actions[bot]` push.
- Optional secrets:
  - `APPLE_CERTIFICATE` (base64 .p12), `APPLE_CERTIFICATE_PASSWORD`, `APPLE_SIGNING_IDENTITY`, `APPLE_ID`,
    `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD`: sign and notarize the macOS app. Without them it is unsigned, and macOS
    asks before the first open (right click, Open).
  - `WCL_CLIENT_ID`, `WCL_CLIENT_SECRET`: for the Raid data workflow.

The Windows .exe is not signed; SmartScreen warns on first start until it is.
