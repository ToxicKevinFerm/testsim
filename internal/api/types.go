// Package api holds what the app's methods take and return. The frontend reads the same shapes from
// frontend/src/api/types.ts, which mirrors this file by hand: change both together.
package api

// Where the app stands with the game: the install it reads, the addon, the last export.
type Status struct {
	WowDir              string   `json:"wowDir"`              // The _forever_ folder, such as C:\Program Files (x86)\World of Warcraft\_forever_.
	Found               bool     `json:"found"`               // Whether WowDir holds a WTF folder.
	AddonInstalled      bool     `json:"addonInstalled"`      // Whether Interface\AddOns\WoWSimsLink holds the addon.
	AddonOutdated       bool     `json:"addonOutdated"`       // Installed, but older than the copy the app carries.
	ExportFiles         []string `json:"exportFiles"`         // The WoWSimsLink.lua files the app watches, one per account.
	LastExport          int64    `json:"lastExport"`          // Unix seconds of the newest export, 0 for none.
	LastExportCharacter string   `json:"lastExportCharacter"` // The character that export was from.
	InboxPending        bool     `json:"inboxPending"`        // The app wrote results the game has not loaded yet (no /reload since).
	Busy                string   `json:"busy"`                // What the app is simming now, such as "Quick Sim for Vaelstrix"; "" when idle.
	Progress            float64  `json:"progress"`            // 0..1 of the sim running now, for the sims that report it; 0 otherwise.
	Background          bool     `json:"background"`          // The sim running now runs on its own after an export; a Run click stops it.
	SavedAt             int64    `json:"savedAt"`             // Unix milliseconds of the last result saved, so an open pane refetches it.
	Version             string   `json:"version"`             // The app's version.
	SimVersion          string   `json:"simVersion"`          // The wowsims/forever commit the sim is built from.
}

// A newer release of the app, when there is one.
type Update struct {
	Available   bool    `json:"available"`
	Current     string  `json:"current"`
	Latest      string  `json:"latest"`
	URL         string  `json:"url"`         // The release page.
	Notes       string  `json:"notes"`       // The release notes, Markdown.
	Installable bool    `json:"installable"` // This copy can update itself; otherwise the UI sends the player to URL.
	Progress    float64 `json:"progress"`    // 0..1 of the download.
	Ready       bool    `json:"ready"`       // Downloaded and checked: InstallUpdate restarts into it.
	Error       string  `json:"error"`       // Why the download failed, "" when it did not.
}

// An item as the UI shows it. Icon is the game's icon file name, such as inv_weapon_bow_03; the UI builds the URL.
type ItemRef struct {
	ID      int32  `json:"id"`
	Name    string `json:"name"`
	Icon    string `json:"icon"`
	Quality int32  `json:"quality"` // 0 poor, 1 common, 2 uncommon, 3 rare, 4 epic, 5 legendary.
}

type EnchantRef struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// The best upgrade the last Upgrade Finder run found for a slot.
type UpgradeHint struct {
	Item   ItemRef `json:"item"`
	DPS    float64 `json:"dps"`
	Source string  `json:"source"` // The boss, such as Thunderhoof.
}

// One equipment slot.
type GearSlot struct {
	Slot    string       `json:"slot"`    // Head, Neck, Shoulder, Back, Chest, Wrist, Hands, Waist, Legs, Feet, Finger 1, Finger 2, Trinket 1, Trinket 2, Main Hand, Off Hand, Ranged.
	SlotID  int32        `json:"slotId"`  // The sim's ItemSlot number, 0 for Head.
	Item    *ItemRef     `json:"item"`    // nil when the slot is empty.
	Enchant *EnchantRef  `json:"enchant"` // nil when the item has none.
	Suffix  string       `json:"suffix"`  // The random suffix, such as "of the Monkey"; "" for none.
	Upgrade *UpgradeHint `json:"upgrade"` // nil when no upgrade is known.
	Unknown bool         `json:"unknown"` // The sim's database does not hold the item, so sims leave it out.
}

type Talent struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
	Row  int32  `json:"row"` // 0-based.
	Col  int32  `json:"col"` // 0-based.
	Rank int32  `json:"rank"`
	Max  int32  `json:"max"`
}

type Tree struct {
	Name    string   `json:"name"`
	Points  int32    `json:"points"`
	Talents []Talent `json:"talents"`
}

// A way to play a spec: one of the spec's preset builds, whose rotation the sims use.
type Playstyle struct {
	ID          string  `json:"id"`          // The build's file name without .siml, such as sv_weave; "default" for the spec's defaults.
	Name        string  `json:"name"`        // Weave, Turret, Melee...
	Description string  `json:"description"` // One line.
	Difficulty  int32   `json:"difficulty"`  // 1 easy .. 3 hard.
	DPS         float64 `json:"dps"`         // With the character's talents and gear; 0 when not simmed yet.
	Usable      bool    `json:"usable"`      // False when the talents do not fit it.
	Note        string  `json:"note"`        // Why it is not usable, or "".
}

// A stat the character pane shows. A capped stat (hit) carries its cap.
type Stat struct {
	Name    string  `json:"name"`    // Hit, Crit, Ranged AP, Attack Power, Spell Power, Agility, Strength, Intellect, Mana...
	Value   string  `json:"value"`   // Formatted, such as "7.0%" or "1,486".
	Current float64 `json:"current"` // The number behind Value.
	Cap     float64 `json:"cap"`     // 0 when the stat has no cap.
	Hint    string  `json:"hint"`    // Such as "1% short"; "" for none.
}

// One of the character's two talent specs (dual spec).
type Spec struct {
	Group       int32       `json:"group"`       // 1 or 2.
	Active      bool        `json:"active"`      // The one active in game at the last export.
	Name        string      `json:"name"`        // The tree with the most points: Survival, Retribution...
	Icon        string      `json:"icon"`        // That tree's icon.
	SimSpec     string      `json:"simSpec"`     // The sim's spec, such as hunter or retribution_paladin.
	Supported   bool        `json:"supported"`   // Whether the app can sim this spec yet.
	Talents     string      `json:"talents"`     // The sim's talent string, such as -00530501114-500230230050221051.
	Points      []int32     `json:"points"`      // Points per tree.
	Trees       []Tree      `json:"trees"`       // The class's three trees with this spec's ranks.
	Playstyle   string      `json:"playstyle"`   // The chosen Playstyle.ID.
	Playstyles  []Playstyle `json:"playstyles"`  // Empty when the spec is not supported.
	Stats       []Stat      `json:"stats"`       // The key stats for this spec, in the character's gear, raid buffed.
	DPS         float64     `json:"dps"`         // The last Quick Sim with the chosen playstyle, 0 for none.
	Unsupported string      `json:"unsupported"` // Why Supported is false, or "".
}

// A character in the list.
type CharacterSummary struct {
	Key      string        `json:"key"` // "Realm/Name".
	Name     string        `json:"name"`
	Realm    string        `json:"realm"`
	Region   string        `json:"region"`  // EU, NA, KR, TW or CN; "" when not known.
	Ruleset  string        `json:"ruleset"` // PvP, Normal, RP, RP-PvP or Hardcore, as set in the app; "" until set.
	Class    string        `json:"class"`   // HUNTER, PALADIN... (the game's class token).
	Race     string        `json:"race"`    // Display name: Orc, Night Elf, Undead...
	Level    int32         `json:"level"`
	Faction  string        `json:"faction"` // Alliance or Horde.
	Guild    string        `json:"guild"`
	Specs    []SpecSummary `json:"specs"`
	LastSync int64         `json:"lastSync"` // Unix seconds of its last export.
	DPS      float64       `json:"dps"`      // The active spec's last Quick Sim, 0 for none.
	Note     string        `json:"note"`     // One short line, such as "3 upgrades" or "2 missing enchants"; "" for none.
}

type SpecSummary struct {
	Group     int32   `json:"group"`
	Active    bool    `json:"active"`
	Name      string  `json:"name"`
	Icon      string  `json:"icon"`
	Playstyle string  `json:"playstyle"` // The chosen playstyle's name.
	Points    []int32 `json:"points"`
}

type BagItem struct {
	Item    ItemRef     `json:"item"`
	Where   string      `json:"where"`   // bags, bank, or worn in Top Gear's slots.
	Slot    string      `json:"slot"`    // The slot it goes in, as GearSlot.Slot names it (Finger and Trinket without the number).
	Enchant *EnchantRef `json:"enchant"` // The enchant on it now; nil for none.
}

// Everything the character pane shows.
type Character struct {
	CharacterSummary
	Spec        []Spec     `json:"specList"` // One per learned spec group, the active one first.
	Gear        []GearSlot `json:"gear"`
	Bags        []BagItem  `json:"bags"` // Equippable items in the bags and the bank.
	BankUpdated int64      `json:"bankUpdated"`
	Pet         string     `json:"pet"` // The active pet's family, such as Raptor; "" for none.
	Warnings    []string   `json:"warnings"`
}

// A fight to sim: a boss or a practice target.
type Fight struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Icon      string  `json:"icon"`
	Group     string  `json:"group"` // The dungeon, or Practice.
	Level     int32   `json:"level"`
	MobType   string  `json:"mobType"` // Beast, Dragonkin, Undead...; Unknown when not known.
	Targets   int32   `json:"targets"`
	Duration  float64 `json:"duration"`  // Seconds.
	Estimated bool    `json:"estimated"` // The level, type or length is a guess.
	Adds      string  `json:"adds"`      // The adds a raid boss brings, such as "21 Treant"; the sim does not fight them.
	RaidSize  int32   `json:"raidSize"`  // 40, 20 or 10 for a raid boss; 0 otherwise.
	Enemies   []Enemy `json:"enemies"`   // The targets the sim fights at once, the first the main one; empty for one target of Level and MobType.
	Damage    string  `json:"damage"`    // Where the raid's damage goes in real kills, such as "boss 74%, Treants 26% (Elemental)".
}

type Enemy struct {
	Name    string `json:"name"`
	MobType string `json:"mobType"`
	Level   int32  `json:"level"`
}

type FightGroup struct {
	Name   string  `json:"name"`
	Icon   string  `json:"icon"`
	Fights []Fight `json:"fights"`
}

type Ability struct {
	Name  string  `json:"name"`
	Icon  string  `json:"icon"`
	DPS   float64 `json:"dps"`
	Share float64 `json:"share"` // 0..1 of the player's damage, the pet's included.
	Casts float64 `json:"casts"` // Per fight.
}

type QuickSimResult struct {
	DPS        float64   `json:"dps"`
	Stdev      float64   `json:"stdev"` // Of the mean.
	Iterations int32     `json:"iterations"`
	Seconds    float64   `json:"seconds"` // How long the sim took.
	Fight      Fight     `json:"fight"`
	Playstyle  string    `json:"playstyle"`
	Abilities  []Ability `json:"abilities"`  // Most damage first; the pet is one row.
	PetShare   float64   `json:"petShare"`   // 0..1.
	OOMSeconds float64   `json:"oomSeconds"` // When the player first runs out of mana, 0 when never.
	Stats      []Stat    `json:"stats"`
}

// A dungeon or raid, whose bosses are fights.
type Instance struct {
	ZoneID   int32  `json:"zoneId"`
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Bosses   int32  `json:"bosses"`
	MinLevel int32  `json:"minLevel"` // The lowest required level of its loot.
	MaxLevel int32  `json:"maxLevel"`
	Raid     bool   `json:"raid"`
}

// A node of the Upgrade Finder's sources: a category, a zone, or a source (a leaf) such as a boss, a profession or a
// faction. Keys are the site's Drops keys, such as drop:16597:249787 or crafted:165.
type SourceNode struct {
	Key      string       `json:"key"`
	Label    string       `json:"label"`
	Detail   string       `json:"detail"` // A source's zone or category.
	Items    int32        `json:"items"`  // The items under it the character could wear, each once.
	Level    int32        `json:"level"`  // A dungeon's level: its loot's highest required level. 0 otherwise.
	Leaves   []string     `json:"leaves"` // The source keys under it; a source lists itself.
	Children []SourceNode `json:"children"`
}

// A one-click selection: a raid, the endgame dungeons, the character's professions...
type QuickPick struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Keys  []string `json:"keys"`
}

// An item the character could get, as the item list shows it.
type DropItem struct {
	Item    ItemRef  `json:"item"`
	Slot    string   `json:"slot"` // As BagItem.Slot names it.
	Ilvl    int32    `json:"ilvl"`
	Armor   string   `json:"armor"`   // Cloth, Leather, Mail, Plate; Unknown for anything but armor.
	Sources []string `json:"sources"` // Its source keys.
	Worn    bool     `json:"worn"`    // Worn now, so never simmed.
	Suffix  bool     `json:"suffix"`  // Rolls a random suffix; every one is simmed and the best kept.
}

// Where the character's gear can come from.
type DropsSetup struct {
	Tree     []SourceNode `json:"tree"`
	Picks    []QuickPick  `json:"picks"`
	Defaults []string     `json:"defaults"` // The source keys ticked until the player picks their own.
	Items    []DropItem   `json:"items"`    // By name.
	Metrics  []string     `json:"metrics"`  // What the spec can rank on: dps, and for a tank tps, dtps and tmi.
}

type UpgradeOptions struct {
	Sources  []string `json:"sources"`  // Source keys.
	Excluded []int32  `json:"excluded"` // Items the player took out.
	Metric   string   `json:"metric"`   // dps, tps, dtps or tmi; "" is dps.
	Combined bool     `json:"combined"` // Also sim each source's upgrades worn together.
}

// One item as the run simmed it, in its best slot (and suffix).
type ItemGain struct {
	Item     ItemRef  `json:"item"`
	Suffix   string   `json:"suffix"`   // The random suffix it was simmed with, such as "of the Monkey"; "" for none.
	SuffixID int32    `json:"suffixId"` // Its id, 0 for none.
	Slot     string   `json:"slot"`
	Gain     float64  `json:"gain"`    // The metric with it on minus now; for DTPS and TMI a gain is negative.
	Margin   float64  `json:"margin"`  // The 95% margin of Gain.
	Pct      float64  `json:"pct"`     // Gain in percent of now.
	Upgrade  bool     `json:"upgrade"` // Better than now by more than the margin.
	Worn     bool     `json:"worn"`    // Already worn: listed on its source's card, not simmed.
	Sources  []string `json:"sources"` // The run's sources of it, as "Boss (Zone)".
}

// A source's upgrades worn together.
type CombinedGain struct {
	Gain    float64   `json:"gain"`
	Margin  float64   `json:"margin"`
	Pct     float64   `json:"pct"`
	Proven  bool      `json:"proven"`
	Items   []ItemRef `json:"items"`
	LeftOut []ItemRef `json:"leftOut"` // Upgrades that clash with a better one, such as a second unique ring.
}

// A source's card: every item of it the run simmed, best first, then the worn ones.
type SourceCard struct {
	Key       string        `json:"key"`
	Label     string        `json:"label"`
	Detail    string        `json:"detail"`
	Icon      string        `json:"icon"`
	Items     []ItemGain    `json:"items"`
	Upgrades  int32         `json:"upgrades"`
	Total     int32         `json:"total"`     // Items on the card, worn ones included.
	LootTable int32         `json:"lootTable"` // Items the source has in all, for any class.
	Best      *ItemGain     `json:"best"`      // nil when nothing on the card is an upgrade.
	Combined  *CombinedGain `json:"combined"`  // nil unless asked for and two or more upgrades fit together.
}

type UpgradeResult struct {
	Metric     string       `json:"metric"`
	Current    float64      `json:"current"`       // The metric in the worn gear.
	Margin     float64      `json:"currentMargin"` // Its 95% margin.
	BestDrop   *ItemGain    `json:"bestDrop"`      // nil when nothing upgrades.
	FarmFirst  *SourceCard  `json:"farmFirst"`     // The card to go for first, nil when none has an upgrade.
	Cards      []SourceCard `json:"cards"`         // Recommended order: by best gain, cards whose best ties by gain per drop; cards with no upgrade last.
	Items      []ItemGain   `json:"items"`         // Every simmed item by gain.
	Checked    int32        `json:"checked"`       // Items simmed.
	Candidates int32        `json:"candidates"`    // Gear sets simmed: every slot and suffix of each item.
	Seconds    float64      `json:"seconds"`
}

type Swap struct {
	Slot string   `json:"slot"`
	From *ItemRef `json:"from"` // nil when the slot was empty.
	To   ItemRef  `json:"to"`
	// The random suffix to put it on with; 0 keeps the one it carries in the bags, else its first.
	SuffixID int32 `json:"suffixId,omitempty"`
	// The enchant the item goes on with; for a swap of the enchant alone (To is From) the new one.
	Enchant *EnchantRef `json:"enchant,omitempty"`
	// The item has Enchant on already, in the bags, bank or another slot: nothing to apply.
	Carried bool `json:"carried,omitempty"`
}

// What Top Gear can try in one slot group (Finger and Trinket hold both slots; Main Hand every weapon a main hand
// takes).
type TopGearSlot struct {
	Slot     string          `json:"slot"`
	Worn     []BagItem       `json:"worn"`     // Always in.
	Items    []BagItem       `json:"items"`    // From the bags and bank.
	Enchants []EnchantOption `json:"enchants"` // That fit an item here, by name; empty for a slot that takes none.
	Defaults []int32         `json:"defaults"` // Ticked until the player picks: the ones on the slot's items now and the spec's preset gear's.
}

type EnchantOption struct {
	ID   int32    `json:"id"` // The effect id.
	Name string   `json:"name"`
	Icon string   `json:"icon"`
	On   []string `json:"on"` // The slot's items, worn or carried, that have it on now.
}

type TopGearSetup struct {
	Slots   []TopGearSlot `json:"slots"`
	Metrics []string      `json:"metrics"`
}

type TopGearOptions struct {
	Excluded []int32            `json:"excluded"` // Bag and bank items left out.
	Enchants map[string][]int32 `json:"enchants"` // By slot group; none ticked keeps the enchant each item carries.
	Metric   string             `json:"metric"`
}

type GearSet struct {
	Value  float64 `json:"value"`  // The metric in the set.
	Delta  float64 `json:"delta"`  // Over what the character wears.
	Margin float64 `json:"margin"` // The 95% margin of Delta.
	Tie    bool    `json:"tie"`    // Within the margin of the best set.
	Swaps  []Swap  `json:"swaps"`  // Empty for what the character wears.
}

type TopGearResult struct {
	Metric       string    `json:"metric"`
	Current      float64   `json:"current"`
	Margin       float64   `json:"currentMargin"`
	Sets         []GearSet `json:"sets"` // Best first.
	Combinations int32     `json:"combinations"`
	Seconds      float64   `json:"seconds"`
}

// A talent build the comparison simmed in the character's gear.
type TalentBuild struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`      // Your talents, Your other spec, a preset's playstyle such as Weave, or Pasted.
	Kind      string  `json:"kind"`      // yours, dual, preset or pasted.
	Talents   string  `json:"talents"`   // As the site writes them, such as -05305011-5002302300502210.
	Points    []int32 `json:"points"`    // Per tree.
	Tree      string  `json:"tree"`      // The tree with the most points.
	Playstyle string  `json:"playstyle"` // The rotation it was simmed with: a preset's own, else the best its tree has.
	Value     float64 `json:"value"`
	Delta     float64 `json:"delta"`  // Over the character's own talents.
	Margin    float64 `json:"margin"` // The 95% margin of Delta.
	Better    bool    `json:"better"` // Ahead of the character's own by more than the margin.
	Same      bool    `json:"same"`   // The character's own talents, with another rotation.
	Pasted    string  `json:"pasted"` // What the player pasted, for a pasted build.
	Error     string  `json:"error"`  // Why it was not simmed.
}

type TalentCompare struct {
	Metric  string        `json:"metric"`
	Builds  []TalentBuild `json:"builds"` // The character's own first, then best first.
	Seconds float64       `json:"seconds"`
}

// What a saved result was simmed on, and why it no longer matches the character, if it does not.
type RunInfo struct {
	At    int64  `json:"at"`    // Unix seconds.
	Fight string `json:"fight"` // The fight id.
	Auto  bool   `json:"auto"`  // Simmed in the background after an export.
	Stale string `json:"stale"` // "" while it matches; else gear, bags, talents or fight: what changed since.
}

// A spec group's shared fight, each tool's last result and the options the player last ran it with.
type Saved struct {
	Fight          string          `json:"fight"`
	UpgradeOptions *UpgradeOptions `json:"upgradeOptions"`
	TopGearOptions *TopGearOptions `json:"topGearOptions"`
	Pasted         []string        `json:"pasted"`
	Quick          *QuickSimResult `json:"quick"`
	QuickRun       *RunInfo        `json:"quickRun"`
	Upgrades       *UpgradeResult  `json:"upgrades"`
	UpgradesRun    *RunInfo        `json:"upgradesRun"`
	TopGear        *TopGearResult  `json:"topGear"`
	TopGearRun     *RunInfo        `json:"topGearRun"`
	Talents        *TalentCompare  `json:"talents"`
	TalentsRun     *RunInfo        `json:"talentsRun"`
}
