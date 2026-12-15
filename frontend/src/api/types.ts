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
  where: string
  slot: string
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

export interface Instance {
  zoneId: number
  name: string
  icon: string
  bosses: number
  minLevel: number
  maxLevel: number
  raid: boolean
}

export interface Source {
  id: string
  name: string
  items: number
}

export interface ItemUpgrade {
  item: ItemRef
  slot: string
  dps: number
  stdev: number
}

export interface BossUpgrades {
  npcId: number
  name: string
  zone: string
  icon: string
  best: number
  items: ItemUpgrade[] | null
}

export interface UpgradeResult {
  baseDps: number
  bosses: BossUpgrades[] | null
  checked: number
  seconds: number
}

export interface Swap {
  slot: string
  from: ItemRef | null
  to: ItemRef
}

export interface BagSet {
  dps: number
  delta: number
  stdev: number
  tie: boolean
  swaps: Swap[] | null
}

export interface BagsResult {
  baseDps: number
  sets: BagSet[] | null
  checked: number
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
