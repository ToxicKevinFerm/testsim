// A fake backend for ?fake (and ?fake=empty for a first start with no export yet), so the UI runs and can be
// screenshotted without the Go side. The numbers are examples.
import type {
  Ability,
  EnchantOption,
  GearSet,
  Character,
  CharacterSummary,
  DropsSetup,
  Fight,
  FightGroup,
  GearSlot,
  ItemGain,
  ItemRef,
  Playstyle,
  QuickSimResult,
  Saved,
  SourceCard,
  SourceNode,
  Spec,
  Stat,
  Status,
  Swap,
  Tree,
  TalentBuild,
  TalentCompare,
  TopGearOptions,
  TopGearResult,
  TopGearSetup,
  TopGearSlot,
  UpgradeOptions,
  UpgradeResult,
} from './types'

const now = () => Math.floor(Date.now() / 1000)
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))
const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v)) as T
const item = (id: number, name: string, icon: string, quality = 3): ItemRef => ({ id, name, icon, quality })

const empty = new URLSearchParams(location.search).get('fake') === 'empty'

const status: Status = {
  wowDir: 'C:\\Program Files (x86)\\World of Warcraft\\_forever_',
  found: true,
  addonInstalled: !empty,
  addonOutdated: false,
  exportFiles: empty ? [] : ['C:\\Program Files (x86)\\World of Warcraft\\_forever_\\WTF\\Account\\ACCOUNT1\\SavedVariables\\WoWSimsLink.lua'],
  lastExport: empty ? 0 : now() - 130,
  lastExportCharacter: empty ? '' : 'Vaelstrix',
  inboxPending: !empty,
  busy: '',
  progress: 0,
  background: false,
  savedAt: 0,
  version: '0.1.0',
  simVersion: '32522a2dbc',
}

// ----- the hunter -----

type TalentRow = [name: string, row: number, col: number, max: number, icon: string]
const HUNTER_TREES: { name: string; t: TalentRow[] }[] = [
  { name: 'Beast Mastery', t: [['Deadly Aspects', 0, 1, 5, 'spell_nature_ravenform'], ['Endurance Training', 0, 2, 5, 'spell_nature_reincarnation'], ['Focused Fire', 1, 0, 2, 'inv_weapon_crossbow_10'], ['Improved Aspect of the Monkey', 1, 1, 3, 'ability_hunter_aspectofthemonkey'], ['Improved Revive Pet', 1, 2, 2, 'ability_hunter_beastsoothe'], ['Pathfinding', 2, 0, 2, 'ability_mount_jungletiger'], ['Bestial Swiftness', 2, 1, 1, 'ability_druid_dash'], ['Unleashed Fury', 2, 2, 5, 'ability_bullrush'], ['Improved Mend Pet', 3, 0, 2, 'ability_hunter_mendpet'], ['Ferocity', 3, 2, 5, 'inv_misc_monsterclaw_04'], ['Summon Hawk', 3, 3, 1, 'ability_hunter_animalhandler'], ['Spirit Bond', 4, 0, 2, 'ability_druid_demoralizingroar'], ['Intimidation', 4, 1, 1, 'ability_devour'], ['Bestial Discipline', 4, 3, 2, 'spell_nature_abolishmagic'], ['Frenzy', 5, 2, 5, 'inv_misc_monsterclaw_03'], ['Bestial Wrath', 6, 1, 1, 'ability_druid_ferociousbite']] },
  { name: 'Marksmanship', t: [['Hawk Eye', 0, 0, 3, 'ability_townwatch'], ['Improved Concussive Shot', 0, 1, 5, 'spell_frost_stun'], ['Lethal Attacks', 0, 2, 5, 'ability_searingarrow'], ['Improved Stings', 1, 0, 3, 'ability_hunter_quickshot'], ['Efficiency', 1, 1, 5, 'spell_frost_wizardmark'], ['Careful Aim', 1, 2, 5, 'ability_hunter_zenarchery'], ['Rapid Killing', 2, 0, 2, 'ability_hunter_rapidkilling'], ['Improved Arcane Shot', 2, 1, 5, 'ability_impalingbolt'], ['Lone Wolf', 2, 3, 1, 'ability_mount_whitedirewolf'], ['Trueshot Aura', 3, 1, 1, 'ability_trueshot'], ['Mortal Shots', 3, 2, 5, 'ability_piercedamage'], ['Rapid Recuperation', 4, 0, 2, 'ability_hunter_rapidregeneration'], ['Barrage', 4, 2, 3, 'ability_upgrademoonglaive'], ['Scatter Shot', 4, 3, 1, 'ability_golemstormbolt'], ['Ranged Weapon Specialization', 5, 2, 5, 'inv_weapon_rifle_06'], ['Sniper Shot', 6, 1, 1, 'hunter_pvp_snipershot']] },
  { name: 'Survival', t: [['Improved Tracking', 0, 1, 5, 'inv_misc_head_dragon_black'], ['Deflection', 0, 2, 5, 'ability_parry'], ['Entrapment', 1, 0, 5, 'spell_nature_stranglevines'], ['Savage Strikes', 1, 1, 2, 'ability_racial_bloodrage'], ['Survivalist', 1, 2, 5, 'spell_shadow_twilight'], ['Improved Wing Clip', 1, 3, 3, 'ability_rogue_trip'], ['Clever Traps', 2, 0, 2, 'spell_nature_timestop'], ['Surefooted', 2, 1, 3, 'ability_kick'], ['Deterrence', 2, 2, 1, 'ability_whirlwind'], ['Survival Tactics', 3, 0, 2, 'ability_ensnare'], ["Predator's Edge", 3, 1, 5, 'ability_dualwield'], ['Counterattack', 3, 2, 1, 'ability_warrior_challange'], ['Resourcefulness', 4, 0, 2, 'ability_hunter_resourcefulness'], ['Expose Prey', 4, 1, 2, 'ability_hunter_swiftstrike'], ["Survivalist's Discipline", 4, 2, 2, 'ability_hunter_mastertactitian'], ['Strider Kick', 4, 3, 1, 'ability_hunter_pet_tallstrider'], ['Lightning Reflexes', 5, 2, 5, 'spell_nature_invisibilty'], ['Lacerating Strikes', 6, 1, 1, 'ability_gouge']] },
]

function trees(defs: { name: string; t: TalentRow[] }[], talents: string): Tree[] {
  const parts = talents.split('-')
  return defs.map((d, i) => {
    const ranks = (parts[i] ?? '').split('').map(Number)
    const list = d.t.map(([name, row, col, max, icon], k) => ({ name, icon, row, col, max, rank: ranks[k] ?? 0 }))
    return { name: d.name, points: list.reduce((s, t) => s + t.rank, 0), talents: list }
  })
}

const style = (id: string, name: string, description: string, difficulty: number, dps: number, usable = true, note = ''): Playstyle => ({
  id, name, description, difficulty, dps, usable, note,
})

const hunterStats = (rap: string, crit: string): Stat[] => [
  { name: 'Hit', value: '7.0%', current: 7, cap: 8, hint: '1% short' },
  { name: 'Crit', value: crit, current: parseFloat(crit), cap: 0, hint: '' },
  { name: 'Ranged AP', value: rap, current: parseFloat(rap.replace(',', '')), cap: 0, hint: '' },
  { name: 'Melee AP', value: '1,302', current: 1302, cap: 0, hint: '' },
  { name: 'Agility', value: '412', current: 412, cap: 0, hint: '' },
  { name: 'Mana', value: '4,890', current: 4890, cap: 0, hint: '' },
]

function spec(group: number, active: boolean, name: string, icon: string, simSpec: string, talents: string, defs: { name: string; t: TalentRow[] }[], playstyles: Playstyle[], chosen: string, stats: Stat[], dps: number): Spec {
  const tr = trees(defs, talents)
  return {
    group, active, name, icon, simSpec, supported: true, talents, points: tr.map((t) => t.points), trees: tr,
    playstyle: chosen, playstyles, stats, dps, unsupported: '',
  }
}

const slot = (name: string, slotId: number, it: ItemRef | null, enchant = '', upgrade?: [ItemRef, number, string], suffix = ''): GearSlot => ({
  slot: name, slotId, item: it, enchant: enchant ? { id: slotId * 100 + 1, name: enchant } : null, suffix,
  upgrade: upgrade ? { item: upgrade[0], dps: upgrade[1], source: upgrade[2] } : null, unknown: false,
})

const I = {
  dinofrill: item(280011, 'Dinofrill Casque', 'inv_helmet_15'),
  titanoPendant: item(280031, 'Titanosaur Scale Pendant', 'inv_jewelry_necklace_22'),
  blackmawBelt: item(280051, 'Blackmaw Chain Belt', 'inv_belt_13'),
  octoclaw: item(280022, 'Octoclaw Chain Boots', 'inv_boots_chain_05'),
  venomRing: item(280021, 'Venomvessel Ring', 'inv_jewelry_ring_41'),
  boltEye: item(280041, "Bolt's Charged Eyeball", 'inv_misc_eye_01'),
  tuskblade: item(280061, 'Tuskblade Halberd', 'inv_weapon_halberd_05'),
  deepRifle: item(280020, 'Deep Jungle Rifle', 'inv_weapon_rifle_06'),
  shovelnose: item(280062, 'Lucky Shovelnose Tuft', 'ability_hunter_pet_boar'),
  impishHood: item(280071, 'Impish Chain Hood', 'inv_helmet_07'),
  behemothBones: item(280052, 'Behemoth Bones', 'inv_misc_bone_01', 2),
  albinoGrips: item(280012, 'Albinofur Grips', 'inv_gauntlets_11'),
  satyrsBow: item(18323, "Satyr's Bow", 'inv_weapon_bow_03'),
  royalSeal: item(18465, "Royal Seal of Eldre'Thalas", 'inv_jewelry_talisman_10'),
  savageChain: item(11726, 'Savage Gladiator Chain', 'inv_chest_chain_15', 4),
  bloodseeker: item(12651, 'Bloodseeker', 'inv_weapon_crossbow_07'),
  handCannon: item(13146, 'Dwarven Hand Cannon', 'inv_weapon_rifle_09'),
  riphook: item(18680, 'Riphook', 'inv_weapon_bow_08'),
  heart: item(22321, 'Heart of Wyrmthalak', 'inv_misc_gem_bloodstone_01'),
  markChosen: item(17774, 'Mark of the Chosen', 'inv_jewelry_talisman_08'),
  dalrend: item(12940, "Dal'Rend's Sacred Charge", 'inv_sword_43'),
  bsTunic: item(16674, "Beaststalker's Tunic", 'inv_chest_chain_03'),
}

const vaelstrix: Character = {
  key: 'Emberforge/Vaelstrix', name: 'Vaelstrix', realm: 'Emberforge', region: 'EU', ruleset: '', class: 'HUNTER', race: 'Orc', level: 60,
  faction: 'Horde', guild: 'Ashen Vigil', lastSync: now() - 130, dps: 1068, note: '3 upgrades',
  specs: [],
  specList: [
    spec(1, true, 'Survival', 'ability_hunter_swiftstrike', 'hunter', '-00530501114-500230230050221051', HUNTER_TREES, [
      style('sv_weave', 'Weave', 'Step in for Raptor Strike between Auto Shots', 3, 1068),
      style('sv_melee', 'Melee', 'Stand in melee, shoot on the way back', 2, 981),
      style('sv_turret', 'Turret', 'Stand at range and shoot', 1, 0),
    ], 'sv_weave', hunterStats('1,486', '24.1%'), 1068),
    spec(2, false, 'Marksmanship', 'ability_marksmanship', 'hunter', '502-0053552501520051-5', HUNTER_TREES, [
      style('mm_turret', 'Turret', 'Stand at range and shoot', 1, 1001),
      style('mm_weave', 'Weave', 'Step in for Raptor Strike between Auto Shots', 3, 958),
      style('sv_melee', 'Melee', 'Stand in melee, shoot on the way back', 2, 0, false, 'Needs Survival talents'),
    ], 'mm_turret', hunterStats('1,552', '22.6%'), 0),
  ],
  gear: [
    slot('Head', 0, item(16677, "Beaststalker's Cap", 'inv_helmet_24'), '+8 Agility', [I.dinofrill, 9.8, 'Thunderhoof']),
    slot('Neck', 1, item(15411, 'Mark of Fordring', 'inv_jewelry_talisman_07'), '', [I.titanoPendant, 10.7, 'Titanosaur']),
    slot('Shoulder', 2, item(16679, "Beaststalker's Mantle", 'inv_shoulder_10')),
    slot('Back', 3, item(13340, 'Cape of the Black Baron', 'inv_misc_cape_20'), '+3 Agility'),
    slot('Chest', 4, I.savageChain, '+4 All Stats'),
    slot('Wrist', 5, item(16681, "Beaststalker's Bindings", 'inv_bracer_17'), '+9 Strength'),
    slot('Hands', 6, item(15063, 'Devilsaur Gauntlets', 'inv_gauntlets_26'), '+7 Agility'),
    slot('Waist', 7, item(16680, "Beaststalker's Belt", 'inv_belt_28'), '', [I.blackmawBelt, 5.0, 'Blackmaw Behemoth']),
    slot('Legs', 8, item(15062, 'Devilsaur Leggings', 'inv_pants_wolf'), '+8 Agility'),
    slot('Feet', 9, item(16675, "Beaststalker's Boots", 'inv_boots_plate_07'), 'Minor Speed', [I.octoclaw, 6.1, 'Venomridge']),
    slot('Finger 1', 10, item(18500, "Don Julio's Band", 'inv_jewelry_ring_35'), '', [I.venomRing, 12.4, 'Venomridge']),
    slot('Finger 2', 11, item(17713, 'Blackstone Ring', 'inv_jewelry_ring_17')),
    slot('Trinket 1', 12, item(11815, 'Hand of Justice', 'inv_jewelry_talisman_01')),
    slot('Trinket 2', 13, I.royalSeal, '', [I.boltEye, 16.9, 'Bolt']),
    slot('Main Hand', 14, item(12784, 'Arcanite Reaper', 'inv_axe_09', 4), '+25 Agility', [I.tuskblade, 18.5, 'Bonesnout the Unbroken']),
    slot('Off Hand', 15, null),
    slot('Ranged', 16, I.satyrsBow, '+7 damage scope', [I.deepRifle, 31.2, 'Thunderhoof']),
  ],
  bags: [
    { item: I.bloodseeker, where: 'bags', slot: 'Ranged', enchant: null },
    { item: I.handCannon, where: 'bank', slot: 'Ranged', enchant: null },
    { item: I.riphook, where: 'bags', slot: 'Ranged', enchant: null },
    { item: I.heart, where: 'bags', slot: 'Trinket', enchant: null },
    { item: I.markChosen, where: 'bank', slot: 'Trinket', enchant: null },
    { item: I.dalrend, where: 'bank', slot: 'Main Hand', enchant: null },
    { item: I.bsTunic, where: 'bags', slot: 'Chest', enchant: null },
    { item: I.shovelnose, where: 'bags', slot: 'Trinket', enchant: null },
  ],
  bankUpdated: now() - 3 * 86400,
  pet: '',
  warnings: [],
}

// ----- the others, thinner -----

type Gen = { cls: string; race: string; level: number; realm: string; region: string; ruleset: string; faction: string; name: string; specs: [string, string, boolean, string][]; dps: number; note: string }
function generic(g: Gen): Character {
  const t: TalentRow[] = [['Talent', 0, 1, 5, 'spell_holy_auraoflight'], ['Talent', 1, 0, 3, 'spell_nature_lightning'], ['Talent', 1, 2, 5, 'ability_kick'], ['Talent', 2, 1, 1, 'ability_parry']]
  const defs = g.specs.map(([n]) => ({ name: n, t }))
  while (defs.length < 3) defs.push({ name: 'Other', t })
  return {
    key: `${g.realm}/${g.name}`, name: g.name, realm: g.realm, region: g.region, ruleset: g.ruleset, class: g.cls, race: g.race, level: g.level, faction: g.faction,
    guild: '', lastSync: now() - 86400 * 2, dps: g.dps, note: g.note, specs: [],
    specList: g.specs.map(([name, icon, supported, why], i) => ({
      ...spec(i + 1, i === 0, name, icon, g.cls.toLowerCase(), i === 0 ? '5531-0-0' : '0-5531-0', defs,
        supported ? [style('default', 'Default', 'The spec\'s default rotation', 1, i === 0 ? g.dps : 0)] : [], 'default',
        supported ? [{ name: 'Hit', value: '6.0%', current: 6, cap: 8, hint: '2% short' }, { name: 'Crit', value: '18.2%', current: 18.2, cap: 0, hint: '' }, { name: 'Attack Power', value: '1,240', current: 1240, cap: 0, hint: '' }, { name: 'Strength', value: '288', current: 288, cap: 0, hint: '' }] : [],
        i === 0 ? g.dps : 0),
      supported, unsupported: supported ? '' : why,
    })),
    gear: vaelstrix.gear!.map((s) => ({ ...s, upgrade: null, enchant: null })),
    bags: [], bankUpdated: 0, pet: '', warnings: g.note.includes('missing') ? ['2 missing enchants'] : [],
  }
}

const others: Character[] = [
  generic({ cls: 'DRUID', race: 'Tauren', level: 60, realm: 'Emberforge', region: 'EU', ruleset: '', faction: 'Horde', name: 'Grashk', specs: [['Feral', 'ability_druid_catform', true, '']], dps: 912, note: '2 missing enchants' }),
  generic({ cls: 'SHAMAN', race: 'Troll', level: 58, realm: 'Emberforge', region: 'EU', ruleset: '', faction: 'Horde', name: "Zul'kesh", specs: [['Enhancement', 'spell_nature_lightningshield', true, '']], dps: 701, note: '' }),
  generic({ cls: 'PALADIN', race: 'Human', level: 60, realm: 'Duskwatch', region: 'EU', ruleset: '', faction: 'Alliance', name: 'Thornwick', specs: [['Retribution', 'spell_holy_auraoflight', true, '']], dps: 846, note: '1 upgrade in bags' }),
  generic({ cls: 'PRIEST', race: 'Dwarf', level: 52, realm: 'Duskwatch', region: 'EU', ruleset: '', faction: 'Alliance', name: 'Mirelle', specs: [['Shadow', 'spell_shadow_shadowwordpain', true, ''], ['Holy', 'spell_holy_holybolt', false, 'Holy heals; the app sims damage only.']], dps: 488, note: '' }),
]

let characters: Character[] = empty ? [] : [vaelstrix, ...others]
for (const c of [vaelstrix, ...others]) syncSummary(c)

function syncSummary(c: Character) {
  c.specs = (c.specList ?? []).map((s) => ({
    group: s.group, active: s.active, name: s.name, icon: s.icon, points: s.points,
    playstyle: s.playstyles?.find((p) => p.id === s.playstyle)?.name ?? '',
  }))
  c.dps = c.specList?.find((s) => s.active)?.dps ?? 0
}

function summary(c: Character): CharacterSummary {
  const { specList: _a, gear: _b, bags: _c, bankUpdated: _d, pet: _e, warnings: _f, ...rest } = c
  return rest
}

function find(key: string): Character {
  const c = characters.find((x) => x.key === key)
  if (!c) throw new Error(`No character ${key}`)
  return c
}

function specOf(key: string, group: number): Spec {
  const s = find(key).specList?.find((x) => x.group === group)
  if (!s) throw new Error(`No spec group ${group}`)
  return s
}

// ----- fights -----

const fight = (id: string, name: string, icon: string, group: string, level: number, mobType: string, targets: number, duration: number, estimated = false): Fight => ({
  id, name, icon, group, level, mobType, targets, duration, estimated, adds: '', raidSize: 0, enemies: null, damage: '',
})
const FIGHTS: FightGroup[] = [
  { name: "The Shaper's Terrace", icon: 'ability_hunter_pet_tallstrider', fights: [
    fight('thunderhoof', 'Thunderhoof', 'ability_hunter_pet_tallstrider', "The Shaper's Terrace", 61, 'Beast', 1, 110),
    fight('venomridge', 'Venomridge', 'ability_hunter_pet_spider', "The Shaper's Terrace", 61, 'Beast', 4, 130),
    fight('bolt', 'Bolt', 'spell_nature_lightning', "The Shaper's Terrace", 62, 'Elemental', 1, 100),
    fight('king-op', 'King Op', 'ability_hunter_pet_gorilla', "The Shaper's Terrace", 61, 'Beast', 1, 90, true),
    fight('titanosaur', 'Titanosaur', 'ability_hunter_pet_crocolisk', "The Shaper's Terrace", 62, 'Beast', 1, 150),
  ] },
  { name: 'Blackmaw Hold', icon: 'ability_hunter_pet_boar', fights: [
    fight('bonesnout', 'Bonesnout the Unbroken', 'ability_hunter_pet_boar', 'Blackmaw Hold', 58, 'Beast', 1, 80),
    fight('impaan', 'Impaan the Imprisoner', 'spell_shadow_summonimp', 'Blackmaw Hold', 58, 'Demon', 3, 105),
    fight('behemoth', 'Blackmaw Behemoth', 'ability_hunter_pet_bear', 'Blackmaw Hold', 59, 'Giant', 1, 120),
  ] },
  { name: 'Blackrock Spire', icon: 'inv_misc_head_dragon_black', fights: [
    fight('drakkisath', 'General Drakkisath', 'inv_misc_head_dragon_black', 'Blackrock Spire', 62, 'Dragonkin', 3, 150),
    fight('rend', 'Warchief Rend Blackhand', 'inv_misc_head_dragon_01', 'Blackrock Spire', 62, 'Humanoid', 2, 180, true),
  ] },
  { name: 'Practice', icon: 'ability_hunter_mastertactitian', fights: [
    fight('practice-boss', '3 min boss', 'ability_hunter_mastertactitian', 'Practice', 63, 'Unknown', 1, 180),
    fight('practice-trash', 'Trash pulls', 'ability_upgrademoonglaive', 'Practice', 60, 'Unknown', 5, 40),
  ] },
]
const allFights = () => FIGHTS.flatMap((g) => g.fights ?? [])
const fightById = (id: string) => allFights().find((f) => f.id === id) ?? allFights()[0]

// ----- upgrade finder -----

// Sources as the app keys them: zone 9001 and 9002 are raids, 229 a dungeon; crafted:165 is Leatherworking.
type FakeSource = { key: string; label: string; detail: string; cat: 'drop_raid' | 'drop_dungeon' | 'crafted' | 'rep'; zone?: string; level?: number; loot: [ItemRef, string, number][] }
const FAKE_SOURCES: FakeSource[] = [
  { key: 'drop:9001:1', label: 'Thunderhoof', detail: "The Shaper's Terrace", cat: 'drop_raid', zone: 'drop:9001', loot: [[I.deepRifle, 'Ranged', 31.2], [I.dinofrill, 'Head', 9.8], [I.albinoGrips, 'Hands', -2.0]] },
  { key: 'drop:9001:3', label: 'Bolt', detail: "The Shaper's Terrace", cat: 'drop_raid', zone: 'drop:9001', loot: [[I.boltEye, 'Trinket 2', 16.9]] },
  { key: 'drop:9001:4', label: 'Venomridge', detail: "The Shaper's Terrace", cat: 'drop_raid', zone: 'drop:9001', loot: [[I.venomRing, 'Finger 1', 12.4], [I.octoclaw, 'Feet', 6.1]] },
  { key: 'drop:9001:5', label: 'Titanosaur', detail: "The Shaper's Terrace", cat: 'drop_raid', zone: 'drop:9001', loot: [[I.titanoPendant, 'Neck', 10.7]] },
  { key: 'drop:9002:2', label: 'Bonesnout the Unbroken', detail: 'Blackmaw Hold', cat: 'drop_raid', zone: 'drop:9002', loot: [[I.tuskblade, 'Main Hand', 18.5], [I.shovelnose, 'Trinket 1', 11.3]] },
  { key: 'drop:9002:6', label: 'Impaan the Imprisoner', detail: 'Blackmaw Hold', cat: 'drop_raid', zone: 'drop:9002', loot: [[I.impishHood, 'Head', 7.4]] },
  { key: 'drop:9002:7', label: 'Blackmaw Behemoth', detail: 'Blackmaw Hold', cat: 'drop_raid', zone: 'drop:9002', loot: [[I.blackmawBelt, 'Waist', 5.0], [I.behemothBones, 'Trinket 1', 0.4]] },
  { key: 'drop:229:8', label: 'General Drakkisath', detail: 'Blackrock Spire', cat: 'drop_dungeon', zone: 'drop:229', level: 60, loot: [[item(13965, "Blackhand's Breadth", 'inv_misc_gem_bloodstone_01'), 'Trinket 2', 4.1]] },
  { key: 'drop:229:9', label: 'Warchief Rend Blackhand', detail: 'Blackrock Spire', cat: 'drop_dungeon', zone: 'drop:229', level: 60, loot: [[I.dalrend, 'Main Hand', -6.2]] },
  { key: 'crafted:165', label: 'Leatherworking', detail: 'Crafted', cat: 'crafted', loot: [[I.savageChain, 'Chest', 3.2]] },
  { key: 'rep:529', label: 'Argent Dawn', detail: 'Reputation', cat: 'rep', loot: [[I.markChosen, 'Trinket 2', 1.1]] },
]
const CAT_NAMES = { drop_raid: 'Raids', drop_dungeon: 'Dungeons', crafted: 'Crafted', rep: 'Reputation' }
const ZONE_NAMES: Record<string, string> = { 'drop:9001': "The Shaper's Terrace", 'drop:9002': 'Blackmaw Hold', 'drop:229': 'Blackrock Spire' }

function fakeSetup(): DropsSetup {
  const node = (key: string, label: string, detail: string, children: SourceNode[], items: number, level = 0): SourceNode => ({
    key, label, detail, items, level, children, leaves: children.length ? children.flatMap((c) => c.leaves ?? []) : [key],
  })
  const leaf = (s: FakeSource) => node(s.key, s.label, s.detail, [], s.loot.length)
  const tree = (Object.keys(CAT_NAMES) as FakeSource['cat'][]).map((cat) => {
    const of = FAKE_SOURCES.filter((s) => s.cat === cat)
    const zones = [...new Set(of.map((s) => s.zone).filter(Boolean))] as string[]
    const children = zones.length
      ? zones.map((z) => { const ls = of.filter((s) => s.zone === z); return node(z, ZONE_NAMES[z], CAT_NAMES[cat], ls.map(leaf), ls.reduce((n, s) => n + s.loot.length, 0), ls[0].level) })
      : of.map(leaf)
    return node(cat, CAT_NAMES[cat], '', children, of.reduce((n, s) => n + s.loot.length, 0))
  })
  const raidKeys = FAKE_SOURCES.filter((s) => s.cat === 'drop_raid').map((s) => s.key)
  return {
    tree,
    picks: [
      { id: 'drop:9001', label: "The Shaper's Terrace", keys: tree[0].children![0].leaves },
      { id: 'drop:9002', label: 'Blackmaw Hold', keys: tree[0].children![1].leaves },
      { id: 'endgame_dungeons', label: 'Endgame dungeons', keys: tree[1].leaves },
      { id: 'my_professions', label: 'My professions', keys: ['crafted:165'] },
      { id: 'reputation', label: 'Reputation', keys: ['rep:529'] },
    ],
    defaults: [...raidKeys, 'crafted:165'],
    items: FAKE_SOURCES.flatMap((s) => s.loot.map(([it, slot]) => ({ item: it, slot: slot.replace(/ \d$/, ''), ilvl: 63, armor: /Head|Feet|Waist|Hands|Chest/.test(slot) ? 'Mail' : 'Unknown', sources: [s.key], worn: false, suffix: false }))),
    metrics: ['dps'],
  }
}

function fakeUpgrades(key: string, opts: UpgradeOptions): UpgradeResult {
  const picked = new Set(opts.sources)
  const out = new Set(opts.excluded)
  const current = find(key).dps
  const gain = (s: FakeSource, [it, slot, d]: [ItemRef, string, number]): ItemGain => ({
    item: it, suffix: '', suffixId: 0, slot, gain: d, margin: 2.4, pct: (d / current) * 100, upgrade: d > 2.4, worn: false, sources: [`${s.label} (${s.detail})`],
  })
  const cards: SourceCard[] = FAKE_SOURCES.filter((s) => picked.has(s.key)).map((s) => {
    const items = s.loot.filter(([it]) => !out.has(it.id)).map((l) => gain(s, l)).sort((a, b) => b.gain - a.gain)
    const ups = items.filter((g) => g.upgrade)
    const combined = opts.combined && ups.length > 1
      ? { gain: ups.reduce((n, g) => n + g.gain, 0) * 0.93, margin: 3.1, pct: 3.6, proven: true, items: ups.map((g) => g.item), leftOut: [] }
      : null
    return { key: s.key, label: s.label, detail: s.detail, icon: s.loot[0][0].icon, items, upgrades: ups.length, total: items.length, lootTable: s.loot.length + 9, best: ups[0] ?? null, combined }
  }).filter((c) => c.total > 0).sort((a, b) => Number(b.upgrades > 0) - Number(a.upgrades > 0) || (b.items![0].gain - a.items![0].gain))
  const items = cards.flatMap((c) => c.items ?? []).sort((a, b) => b.gain - a.gain)
  return {
    metric: 'dps', current, currentMargin: 0.9, bestDrop: items[0]?.upgrade ? items[0] : null, farmFirst: cards[0]?.upgrades ? cards[0] : null,
    cards, items, checked: items.length, candidates: items.length + 4, seconds: 12.4,
  }
}

const ABILITIES: [string, string, number, number][] = [
  ['Auto Shot', 'ability_whirlwind', 35, 61], ['Raptor Strike', 'ability_meleedamage', 15, 28], ['Multi-Shot', 'ability_upgrademoonglaive', 14, 17],
  ['Melee', 'inv_axe_09', 13, 40], ['Arcane Shot', 'ability_impalingbolt', 8, 22], ['Serpent Sting', 'ability_hunter_quickshot', 6, 9],
  ['Lacerating Strikes', 'ability_warrior_savageblow', 5, 25], ['Immolation Trap', 'spell_fire_flameshock', 4, 6],
]

// ----- top gear and talents -----

function fakeTopGearSetup(c: Character): TopGearSetup {
  const wearing = (slot: string) => c.gear?.find((g) => g.slot === slot)?.item ?? null
  const en = (id: number, name: string): EnchantOption => ({ id, name, icon: '', on: null })
  const slot = (name: string, worn: string[], items: [ItemRef, string][], enchants: EnchantOption[], defaults: number[]): TopGearSlot => ({
    slot: name,
    worn: worn.map(wearing).filter((i): i is ItemRef => !!i).map((item) => ({ item, where: 'worn', slot: name, enchant: null })),
    items: items.map(([item, where]) => ({ item, where, slot: name, enchant: null })),
    enchants,
    defaults,
  })
  return {
    slots: [
      slot('Head', ['Head'], [], [en(2543, 'Arcanum of Rapidity'), en(2544, 'Lesser Arcanum of Voracity')], [2543]),
      slot('Back', ['Back'], [], [en(849, 'Enchant Cloak - Lesser Agility'), en(2621, 'Enchant Cloak - Subtlety')], [849]),
      slot('Chest', ['Chest'], [[I.bsTunic, 'bank']], [en(1891, 'Enchant Chest - Greater Stats'), en(866, 'Enchant Chest - Major Health')], [1891]),
      slot('Hands', ['Hands'], [], [en(2564, 'Enchant Gloves - Superior Agility'), en(931, 'Enchant Gloves - Minor Haste')], [2564]),
      slot('Trinket', ['Trinket 1', 'Trinket 2'], [[I.heart, 'bags'], [I.markChosen, 'bank']], [], []),
      slot('Ranged', ['Ranged'], [[I.bloodseeker, 'bags'], [I.handCannon, 'bags']], [en(2523, 'Biznicks 247x128 Accurascope'), en(664, 'Sniper Scope')], [664]),
    ],
    metrics: ['dps'],
  }
}

function fakeTopGear(c: Character, opts: TopGearOptions): TopGearResult {
  const wearing = (slot: string) => c.gear?.find((g) => g.slot === slot)?.item ?? null
  const sw = (slot: string, to: ItemRef, enchant?: string): Swap => ({ slot, from: wearing(slot), to, enchant: enchant ? { id: 1, name: enchant } : null })
  const base = specOf(c.key, 1).dps || 1068
  const out = new Set(opts.excluded)
  const sets: GearSet[] = [
    { value: 0, delta: 14.2, margin: 1.3, tie: false, swaps: [sw('Ranged', I.bloodseeker, 'Biznicks 247x128 Accurascope'), sw('Trinket 2', I.heart)] },
    { value: 0, delta: 13.1, margin: 1.3, tie: true, swaps: [sw('Ranged', I.handCannon), sw('Trinket 2', I.heart)] },
    { value: 0, delta: 8.3, margin: 1.2, tie: false, swaps: [sw('Ranged', I.bloodseeker)] },
    { value: 0, delta: 0, margin: 0, tie: false, swaps: [] },
  ].filter((s) => (s.swaps ?? []).every((x) => !out.has(x.to.id)))
  for (const s of sets) s.value = base + s.delta
  return { metric: 'dps', current: base, currentMargin: 0.9, sets, combinations: 96, seconds: 6.1 }
}

function fakeTalents(pasted: string[]): TalentCompare {
  const b = (id: string, name: string, kind: TalentBuild['kind'], talents: string, points: number[], tree: string, playstyle: string, value: number, delta: number): TalentBuild => ({
    id, name, kind, talents, points, tree, playstyle, value, delta, margin: 2.1, better: delta > 2.1, same: false, pasted: '', error: '',
  })
  return {
    metric: 'dps',
    builds: [
      b('yours', 'Your talents', 'yours', '-00530501114-500230230050221051', [0, 20, 31], 'Survival', 'Weave', 1068, 0),
      b('build:mm', 'Turret', 'preset', '502-0053552501520051-5', [7, 39, 5], 'Marksmanship', 'Turret', 965, -103),
      b('build:bm', 'Turret with hawk', 'preset', '5320001505101251-00530502014', [31, 20, 0], 'Beast Mastery', 'Turret with hawk', 949, -119),
      ...pasted.map((p, i) => ({ ...b(`pasted:${i}`, 'Pasted', 'pasted', '', [], '', '', 0, 0), pasted: p, error: 'The fake backend sims no pasted talents' })),
    ],
    seconds: 4.2,
  }
}

// ----- the methods -----

let exportTimer = 0
const methods: Record<string, (...a: never[]) => unknown> = {
  Status: () => status,
  SetWowDir: (path: string) => {
    status.wowDir = path
    status.found = /_forever_\\?$/i.test(path)
    return status
  },
  InstallAddon: () => {
    status.addonInstalled = true
    status.addonOutdated = false
    if (characters.length === 0 && !exportTimer) {
      // In ?fake=empty, the first export lands a few seconds after the install, as if the player did /reload.
      exportTimer = window.setTimeout(() => {
        characters = [vaelstrix, ...others]
        status.lastExport = now()
        status.lastExportCharacter = 'Vaelstrix'
        status.exportFiles = ['C:\\Program Files (x86)\\World of Warcraft\\_forever_\\WTF\\Account\\ACCOUNT1\\SavedVariables\\WoWSimsLink.lua']
      }, 6000)
    }
    return status
  },
  Characters: () => characters.map(summary),
  Character: (key: string) => find(key),
  Fights: () => FIGHTS,
  SetRuleset: () => [],
  SimLink: () => 'https://www.wowsims.com/forever/hunter/dps/',
  CheckUpdate: () => ({ available: false, current: '0.0.0-dev', latest: '', url: '', notes: '', installable: false, progress: 0, ready: false, error: '' }),
  InstallUpdate: () => { throw new Error('No update is ready yet') },
  DropsSetup: () => fakeSetup(),
  SetPlaystyle: (key: string, group: number, id: string) => {
    const c = find(key)
    const s = specOf(key, group)
    s.playstyle = id
    s.dps = s.playstyles?.find((p) => p.id === id)?.dps ?? 0
    syncSummary(c)
    return c
  },
  QuickSim: async (key: string, group: number, fightId: string): Promise<QuickSimResult> => {
    const c = find(key)
    const s = specOf(key, group)
    const f = fightById(fightId)
    const ps = s.playstyles?.find((p) => p.id === s.playstyle)
    const base = ps?.dps || 1000
    const dps = Math.round((base * (f.targets > 2 ? 1.62 : f.mobType === 'Beast' ? 1.01 : 1) + (Math.random() - 0.5) * 6) * 10) / 10
    if (f.id === 'practice-boss') {
      s.dps = dps
      syncSummary(c)
    }
    const abilities: Ability[] = ABILITIES.map(([name, icon, pct, casts]) => ({ name, icon, dps: (dps * pct) / 100, share: pct / 100, casts }))
    return {
      dps, stdev: 3.9, iterations: 8000, seconds: 2.1, fight: f, playstyle: ps?.name ?? '', abilities, petShare: 0,
      oomSeconds: 292, stats: s.stats,
    }
  },
  ComparePlaystyles: (key: string, group: number): Playstyle[] => {
    const s = specOf(key, group)
    for (const p of s.playstyles ?? []) if (p.usable && !p.dps) p.dps = 942
    return s.playstyles ?? []
  },
  UpgradeFinder: (key: string, _group: number, _fightId: string, opts: UpgradeOptions): UpgradeResult => fakeUpgrades(key, opts),
  Saved: (): Saved => ({
    fight: 'practice-boss', upgradeOptions: null, topGearOptions: null, pasted: null,
    quick: null, quickRun: null, upgrades: null, upgradesRun: null, topGear: null, topGearRun: null, talents: null, talentsRun: null,
  }),
  SetFight: () => null,
  TopGearSetup: (key: string) => fakeTopGearSetup(find(key)),
  TopGearCount: (_key: string, _group: number, _fightId: string, opts: TopGearOptions) => 96 - opts.excluded.length * 24,
  TopGear: (key: string, _group: number, _fightId: string, opts: TopGearOptions) => fakeTopGear(find(key), opts),
  CompareTalents: (_key: string, _group: number, _fightId: string, pasted: string[]) => fakeTalents(pasted),
  SendSetToGame: () => {
    status.inboxPending = true
    return status
  },
}

const BUSY: Record<string, string> = { QuickSim: 'Quick Sim', ComparePlaystyles: 'Playstyles', UpgradeFinder: 'Upgrade Finder', TopGear: 'Top Gear', CompareTalents: 'Comparing talents' }
const SLOW = new Set(Object.keys(BUSY))

export async function fakeCall(method: string, args: unknown[]): Promise<unknown> {
  const fn = methods[method]
  if (!fn) throw new Error(`The fake backend has no ${method}`)
  if (SLOW.has(method)) {
    status.busy = `${BUSY[method]} for ${String(args[0]).split('/')[1] ?? ''}`
    for (let i = 1; i <= 10; i++) {
      await sleep(100)
      status.progress = method === 'UpgradeFinder' || method === 'TopGear' || method === 'CompareTalents' ? i / 10 : 0
    }
    status.busy = ''
    status.progress = 0
  } else {
    await sleep(60)
  }
  return clone(await (fn as (...a: unknown[]) => unknown)(...args))
}
