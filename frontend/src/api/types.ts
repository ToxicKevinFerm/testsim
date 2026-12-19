// Mirrors internal/api/types.go by hand: change both together.

export interface Status {
  wowDir: string
  found: boolean
  addonInstalled: boolean
  addonOutdated: boolean
  exportFiles: string[] | null
  lastExport: number
  lastExportCharacter: string
  inboxPending: boolean
  busy: string
  progress: number // 0..1 of the sim running now, when it reports it.
  background: boolean // The sim running now runs on its own after an export; a Run click stops it.
  savedAt: number // Unix milliseconds of the last result saved, so an open pane refetches it.
  version: string
  simVersion: string
}

export interface ItemRef {
  id: number
  name: string
  icon: string
  quality: number // 0 poor, 1 common, 2 uncommon, 3 rare, 4 epic, 5 legendary.
}

export interface EnchantRef {
  id: number
  name: string
}

export interface UpgradeHint {
  item: ItemRef
  dps: number
  source: string
}

export interface GearSlot {
  slot: string
  slotId: number
  item: ItemRef | null
  enchant: EnchantRef | null
  suffix: string
  upgrade: UpgradeHint | null
  unknown: boolean
}

export interface Talent {
  name: string
  icon: string
  row: number
  col: number
  rank: number
  max: number
}

export interface Tree {
  name: string
  points: number
  talents: Talent[] | null
}

export interface Playstyle {
  id: string
  name: string
  description: string
  difficulty: number
  dps: number
  usable: boolean
  note: string
}

export interface Stat {
  name: string
  value: string
  current: number
  cap: number
  hint: string
}

export interface Spec {
  group: number
  active: boolean
  name: string
  icon: string
  simSpec: string
  supported: boolean
  talents: string
  points: number[] | null
  trees: Tree[] | null
  playstyle: string
  playstyles: Playstyle[] | null
  stats: Stat[] | null
  dps: number
  unsupported: string
}

export interface SpecSummary {
  group: number
  active: boolean
  name: string
  icon: string
  playstyle: string
  points: number[] | null
}

export interface CharacterSummary {
  key: string
  name: string
  realm: string
  region: string
  ruleset: string
  class: string
  race: string
  level: number
  faction: string
  guild: string
  specs: SpecSummary[] | null
  lastSync: number
  dps: number
  note: string
}

export interface BagItem {
  item: ItemRef
  where: string // bags, bank, or worn in Top Gear's slots.
  slot: string
  enchant: EnchantRef | null // The enchant on it now.
}

export interface Character extends CharacterSummary {
  specList: Spec[] | null
  gear: GearSlot[] | null
  bags: BagItem[] | null
  bankUpdated: number
  pet: string
  warnings: string[] | null
}

export interface Fight {
  id: string
  name: string
  icon: string
  group: string
  level: number
  mobType: string
  targets: number
  duration: number
  estimated: boolean
  adds: string
  raidSize: number
  enemies: Enemy[] | null
  damage: string
}

export interface Enemy {
  name: string
  mobType: string
  level: number
}

export interface FightGroup {
  name: string
  icon: string
  fights: Fight[] | null
}

export interface Ability {
  name: string
  icon: string
  dps: number
  share: number
  casts: number
}

export interface QuickSimResult {
  dps: number
  stdev: number
  iterations: number
  seconds: number
  fight: Fight
  playstyle: string
  abilities: Ability[] | null
  petShare: number
  oomSeconds: number
  stats: Stat[] | null
}

// A node of the Upgrade Finder's sources: a category, a zone, or a source (a leaf) such as a boss, a profession or a
// faction. Keys are the site's Drops keys, such as drop:16597:249787 or crafted:165.
export interface SourceNode {
  key: string
  label: string
  detail: string // A source's zone or category.
  items: number // The items under it the character could wear, each once.
  level: number // A dungeon's level; 0 otherwise.
  leaves: string[] | null // The source keys under it; a source lists itself.
  children: SourceNode[] | null
}

export interface QuickPick {
  id: string
  label: string
  keys: string[] | null
}

export interface DropItem {
  item: ItemRef
  slot: string
  ilvl: number
  armor: string // Cloth, Leather, Mail, Plate; Unknown for anything but armor.
  sources: string[] | null
  worn: boolean
  suffix: boolean // Rolls a random suffix; every one is simmed and the best kept.
}

export interface DropsSetup {
  tree: SourceNode[] | null
  picks: QuickPick[] | null
  defaults: string[] | null
  items: DropItem[] | null
  metrics: Metric[] | null // The default first.
}

export type Metric = 'dps' | 'tps' | 'dtps' | 'tmi'

export interface UpgradeOptions {
  sources: string[]
  excluded: number[]
  metric: Metric
  combined: boolean
}

export interface ItemGain {
  item: ItemRef
  suffix: string
  suffixId: number
  slot: string
  gain: number // The metric with it on minus now; for DTPS and TMI a gain is negative.
  margin: number // 95%.
  pct: number
  upgrade: boolean
  worn: boolean
  sources: string[] | null
}

export interface CombinedGain {
  gain: number
  margin: number
  pct: number
  proven: boolean
  items: ItemRef[] | null
  leftOut: ItemRef[] | null
}

export interface SourceCard {
  key: string
  label: string
  detail: string
  icon: string
  items: ItemGain[] | null // Best first, then the worn ones.
  upgrades: number
  total: number
  lootTable: number
  best: ItemGain | null
  combined: CombinedGain | null
}

export interface UpgradeResult {
  metric: Metric
  current: number
  currentMargin: number
  bestDrop: ItemGain | null
  farmFirst: SourceCard | null
  cards: SourceCard[] | null // Recommended order.
  items: ItemGain[] | null // By gain.
  checked: number
  candidates: number
  seconds: number
}

export interface Swap {
  slot: string
  from: ItemRef | null
  to: ItemRef
  suffixId?: number // The random suffix to put it on with.
  enchant?: EnchantRef | null // The enchant the set puts on it, when it differs; to is from for a swap of the enchant alone.
  carried?: boolean // The item has that enchant on already, in the bags or bank.
}

// What Top Gear can try in one slot group (Finger and Trinket hold both slots).
export interface TopGearSlot {
  slot: string
  worn: BagItem[] | null // Always in.
  items: BagItem[] | null // From the bags and bank.
  enchants: EnchantOption[] | null // That fit an item here, by name; empty for a slot that takes none.
  defaults: number[] | null // Ticked until the player picks: the worn ones and the spec's preset gear's.
}

export interface EnchantOption {
  id: number
  name: string
  icon: string
  on: string[] | null // The slot's items, worn or carried, that have it on now.
}

export interface TopGearSetup {
  slots: TopGearSlot[] | null
  metrics: Metric[] | null
}

export interface TopGearOptions {
  excluded: number[]
  enchants: Record<string, number[]> // By slot group; none ticked keeps the enchant each item carries.
  metric: Metric
}

export interface GearSet {
  value: number
  delta: number
  margin: number
  tie: boolean
  swaps: Swap[] | null // Empty for what the character wears.
}

export interface TopGearResult {
  metric: Metric
  current: number
  currentMargin: number
  sets: GearSet[] | null // Best first.
  combinations: number
  seconds: number
}

export interface TalentBuild {
  id: string
  name: string
  kind: 'yours' | 'dual' | 'preset' | 'pasted'
  talents: string
  points: number[] | null
  tree: string
  playstyle: string
  value: number
  delta: number
  margin: number
  better: boolean
  same: boolean
  pasted: string
  error: string
}

export interface TalentCompare {
  metric: Metric
  builds: TalentBuild[] | null // The character's own first, then best first.
  seconds: number
}

export interface Update {
  available: boolean
  current: string
  latest: string
  url: string
  notes: string
  installable: boolean
  progress: number
  ready: boolean
  error: string
}

// What a saved result was simmed on, and why it no longer matches the character, if it does not.
export interface RunInfo {
  at: number // Unix seconds.
  fight: string
  auto: boolean // Simmed in the background after an export.
  stale: '' | 'gear' | 'bags' | 'talents' | 'fight'
}

// A spec group's shared fight, each tool's last result and the options the player last ran it with.
export interface Saved {
  fight: string
  upgradeOptions: UpgradeOptions | null
  topGearOptions: TopGearOptions | null
  pasted: string[] | null
  quick: QuickSimResult | null
  quickRun: RunInfo | null
  upgrades: UpgradeResult | null
  upgradesRun: RunInfo | null
  topGear: TopGearResult | null
  topGearRun: RunInfo | null
  talents: TalentCompare | null
  talentsRun: RunInfo | null
}
