# How the pieces talk

Three pieces: the WoWSims Link addon (`addon/WoWSimsLink`), the Go app (`main.go`, `internal/`) and the UI
(`frontend/`). The addon and the app share two files in the game folder; the UI calls the app's methods.

## 1. The export: the addon writes, the app reads

An addon can write only its SavedVariables, and the game writes them only on `/reload`, logout or exit. The addon
keeps one account-wide table:

`<WoW>\_forever_\WTF\Account\<ACCOUNT>\SavedVariables\WoWSimsLink.lua`

```lua
WoWSimsLinkDB = {
	["format"] = 1,
	["addonVersion"] = "0.1.0",
	["characters"] = {
		["Isold/Neteyes"] = {                -- realm .. "/" .. name
			["name"] = "Neteyes",
			["realm"] = "Isold",              -- GetRealmName(), else GetNormalizedRealmName(); "" when neither answers
			["region"] = "EU",                -- GetCurrentRegionName(): US, EU, KR, TW, CN
			["realmID"] = 6948,               -- GetRealmID()
			["class"] = "HUNTER",             -- select(2, UnitClass("player"))
			["race"] = "Orc",                 -- select(2, UnitRace("player")): Human, Orc, Dwarf, NightElf, Scourge, Tauren, Gnome, Troll, BloodElf, Draenei
			["faction"] = "Horde",            -- UnitFactionGroup("player")
			["level"] = 60,
			["guild"] = "Ashen Vigil",        -- "" for none
			["updated"] = 1765833245,         -- GetServerTime() when this entry was last written
			["activeGroup"] = 1,              -- C_SpecializationInfo.GetActiveSpecGroup()
			["groups"] = {                    -- per spec group (dual spec); a group with no talent config is left out
				[1] = { ["talents"] = { [134422] = 5, [134438] = 3 } },   -- TraitDefinitionID -> rank, ranks > 0 only
				[2] = { ["talents"] = { } },
			},
			["professions"] = { { ["skillLine"] = 202, ["level"] = 300 } },
			["equipped"] = { [1] = "item:16677:2543:0:0:0:0:0", [18] = "item:18323::::::" },  -- inventory slot 1..19 -> item string
			["bags"] = { { ["item"] = "item:19107::::::", ["count"] = 1 } },                 -- every item in bags 0..NUM_BAG_SLOTS
			["bank"] = { },                   -- every item in the character bank tabs (BagIndex 6..14), as last seen open
			["bankUpdated"] = 0,              -- GetServerTime() when the bank was last open, 0 for never
			["pet"] = { ["family"] = "Raptor", ["name"] = "Snap" },  -- left out without a pet out
			["inboxApplied"] = "",            -- the id of the inbox whose gear set this character last put on
		},
	},
}
```

An item string is the `item:...` part of a link only, with no color codes: `link:match("item:[%-%d:]*")`. Its
fields are `item:id:enchant:gem1:gem2:gem3:gem4:suffix:...`, with as many more as the client writes; the app reads id,
enchant and suffix. `professions` holds every profession `GetProfessions()` returns, secondary ones too; the app uses
the ones the sim knows. The account bank is not exported.

## 2. The inbox: the app writes, the addon reads

The app never writes `WoWSimsLink.lua`: on `/reload` the game saves its own copy over it. It writes a file the addon's
.toc lists, which the game reads again on the next `/reload`:

`<WoW>\_forever_\Interface\AddOns\WoWSimsLink\Inbox.lua`

```lua
WoWSimsLinkInbox = {
	["format"] = 1,
	["id"] = "20261215T211405",               -- changes with every write
	["app"] = { ["version"] = "0.4.1", ["latest"] = "0.4.2" },  -- only while a newer app is out
	["characters"] = {
		["Isold/Neteyes"] = {
			["dps"] = 1068.2,
			["spec"] = "Survival · Weave",
			["fight"] = "Thunderhoof",
			["upgrades"] = {                     -- item id -> the tooltip line
				[280020] = { ["dps"] = 31.2, ["source"] = "Thunderhoof" },
			},
			["sets"] = {                         -- gear sets, newest first: the addon offers to put the first on and save it as an equipment set
				{ ["name"] = "WoWSims · Thunderhoof", ["items"] = { [18] = 19107, [14] = 22321 } },  -- inventory slot -> item id
			},
		},
	},
}
```

The addon ships `Inbox.lua` holding `WoWSimsLinkInbox = nil`.

## 3. The app's methods

The UI calls these through `frontend/src/api/client.ts`: Wails bindings in the app (`window.go.main.App`), or
`POST /api/<Method>` with the arguments as a JSON array under `cmd/devserver`. Every method returns the types in
`internal/api/types.go`; an error comes back as a rejected promise (HTTP 500 with the message as text).

| Method | Arguments | Returns |
| --- | --- | --- |
| `Status` | | `Status`: `busy` and `progress` follow the running sim, `background` says the app started it after an export, `savedAt` moves when a result is saved |
| `SetWowDir` | `path string` | `Status` |
| `InstallAddon` | | `Status` |
| `Characters` | | `CharacterSummary[]` |
| `CheckUpdate` | | `Update`: the newest release, downloaded in the background when this copy can install it |
| `InstallUpdate` | | `Update`: puts the downloaded release in place, starts it and quits |
| `Character` | `key string` | `Character` |
| `SetRuleset` | `region string, realm string, ruleset string` | `CharacterSummary[]`: the ruleset (PvP, Normal, RP, RP-PvP, Hardcore) the game shows only before login, kept per realm |
| `Fights` | `key string` | `FightGroup[]`: Practice, then the raids and dungeons near the character's level |
| `SetPlaystyle` | `key string, group int, playstyle string` | `Character` |
| `QuickSim` | `key string, group int, fightId string` | `QuickSimResult` |
| `ComparePlaystyles` | `key string, group int, fightId string` | `Playstyle[]` with `dps` filled |
| `DropsSetup` | `key string, group int` | `DropsSetup`: the sources tree (the site's Drops keys), the quick picks, the defaults for the character, every item there and the metrics the spec ranks on |
| `UpgradeFinder` | `key string, group int, fightId string, opts UpgradeOptions` | `UpgradeResult`; `Status.progress` follows the run |
| `TopGearSetup` | `key string, group int` | `TopGearSetup`: by slot group, the worn items, the bag and bank items and the enchants that fit, with the ones ticked by default |
| `TopGearCount` | `key string, group int, fightId string, opts TopGearOptions` | `int`: the gear sets Top Gear would sim |
| `TopGear` | `key string, group int, fightId string, opts TopGearOptions` | `TopGearResult`; `Status.progress` follows the run |
| `Saved` | `key string, group int` | `Saved`: the group's fight, each tool's last result with what it ran on (`RunInfo.stale` says what changed since), and the options last run with |
| `SetFight` | `key string, group int, fightId string` | the fight every tool of the group sims |
| `CompareTalents` | `key string, group int, fightId string, pasted string[]` | `TalentCompare`: the gear under the other spec's, every preset build's and the pasted talents; `Status.progress` follows the run |
| `SimLink` | `key string, group int, fightId string, swaps Swap[]` | `string`: the site's link to exactly what the app sims, with the swaps made |
| `SendSetToGame` | `key string, name string, swaps Swap[]` | `Status` (writes the inbox) |

Every sim uses the spec's chosen playstyle. Icons are the game's file names; the UI shows
`https://wow.zamimg.com/images/wow/icons/large/<icon>.jpg`.
