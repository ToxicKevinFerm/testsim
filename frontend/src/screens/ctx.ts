import type { Character, Fight, FightGroup, Metric, QuickSimResult, RunInfo, Saved, Spec, Status, TalentCompare, TopGearResult, UpgradeResult } from '../api/types'

// fightId and run: what the result was simmed on.
export type Job<T> = { running: boolean; result: T | null; fightId: string; run: RunInfo | null }

// What one spec group's tools hold, kept above the tabs so a result survives a tab switch.
export interface Tools {
  quick: Job<QuickSimResult>
  // sources null: the character's defaults. metric null: the spec's default.
  upgrades: Job<UpgradeResult> & { sources: string[] | null; excluded: number[]; metric: Metric | null; combined: boolean; view: 'sources' | 'items' }
  // enchants null: each slot's defaults. metric null: the spec's default.
  topgear: Job<TopGearResult> & { exclude: number[]; enchants: Record<string, number[]> | null; metric: Metric | null }
  talents: Job<TalentCompare> & { pasted: string[] }
  compare: { running: boolean }
}
export type SimTool = 'quick' | 'upgrades' | 'topgear' | 'talents'

export interface PaneCtx {
  char: Character
  spec: Spec
  fights: FightGroup[]
  tools: Tools
  // The fight every tool sims, kept per spec group.
  fight: string
  setFight: (id: string) => void
  patch: <K extends keyof Tools>(k: K, v: Partial<Tools[K]>) => void
  run: <K extends SimTool>(k: K, fightId: string, fn: () => Promise<NonNullable<Tools[K]['result']>>) => Promise<NonNullable<Tools[K]['result']> | null>
  setChar: (c: Character) => void
  onStatus: (s: Status) => void
}

export const allFights = (groups: FightGroup[]): Fight[] => groups.flatMap((g) => g.fights ?? [])
export const fightById = (groups: FightGroup[], id: string): Fight | undefined => allFights(groups).find((f) => f.id === id)

// The first Practice fight, else the first fight.
export function practiceFight(groups: FightGroup[]): string {
  const p = groups.find((g) => g.name === 'Practice')?.fights?.[0]
  return p?.id ?? allFights(groups)[0]?.id ?? ''
}

export function emptyTools(groups: FightGroup[]): Tools {
  const practice = practiceFight(groups)
  return {
    quick: { running: false, result: null, fightId: practice, run: null },
    upgrades: { running: false, result: null, fightId: practice, run: null, sources: null, excluded: [], metric: null, combined: false, view: 'sources' },
    topgear: { running: false, result: null, fightId: practice, run: null, exclude: [], enchants: null, metric: null },
    talents: { running: false, result: null, fightId: practice, run: null, pasted: [] },
    compare: { running: false },
  }
}

// The saved results laid over the tools, those of a tool that runs now left as they are. With options, the options the
// player last ran each tool with come too: on the first read for a spec group, so edits made since stay.
export function withSaved(t: Tools, s: Saved, options: boolean): Tools {
  const job = <J extends Job<unknown>>(j: J, result: J['result'] | null, run: RunInfo | null): J =>
    j.running || !result ? j : { ...j, result, run, fightId: run?.fight ?? j.fightId }
  const out: Tools = {
    ...t,
    quick: job(t.quick, s.quick, s.quickRun),
    upgrades: job(t.upgrades, s.upgrades, s.upgradesRun),
    topgear: job(t.topgear, s.topGear, s.topGearRun),
    talents: job(t.talents, s.talents, s.talentsRun),
  }
  if (options) {
    const u = s.upgradeOptions
    if (u) out.upgrades = { ...out.upgrades, sources: u.sources ?? null, excluded: u.excluded ?? [], metric: u.metric || null, combined: u.combined }
    const g = s.topGearOptions
    if (g) out.topgear = { ...out.topgear, exclude: g.excluded ?? [], enchants: g.enchants ?? null, metric: g.metric || null }
    if (s.pasted) out.talents = { ...out.talents, pasted: s.pasted }
  }
  return out
}
