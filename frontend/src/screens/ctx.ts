import type { Character, Fight, FightGroup, Metric, QuickSimResult, Spec, Status, TalentCompare, TopGearResult, UpgradeResult } from '../api/types'

export type Job<T> = { running: boolean; result: T | null; fightId: string }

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
    quick: { running: false, result: null, fightId: practice },
    upgrades: { running: false, result: null, fightId: practice, sources: null, excluded: [], metric: null, combined: false, view: 'sources' },
    topgear: { running: false, result: null, fightId: allFights(groups)[0]?.id ?? '', exclude: [], enchants: null, metric: null },
    talents: { running: false, result: null, fightId: practice, pasted: [] },
    compare: { running: false },
  }
}
