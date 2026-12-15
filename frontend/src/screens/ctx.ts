import type { BagsResult, Character, Fight, FightGroup, Instance, QuickSimResult, Spec, Status, UpgradeResult } from '../api/types'

export type Job<T> = { running: boolean; result: T | null; fightId: string }

// What one spec group's tools hold, kept above the tabs so a result survives a tab switch.
export interface Tools {
  quick: Job<QuickSimResult>
  upgrades: Job<UpgradeResult> & { zones: number[] | null; sources: string[] }
  bags: Job<BagsResult> & { exclude: number[] }
  compare: { running: boolean }
}
export type SimTool = 'quick' | 'upgrades' | 'bags'

export interface PaneCtx {
  char: Character
  spec: Spec
  fights: FightGroup[]
  instances: Instance[] | null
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
    upgrades: { running: false, result: null, fightId: practice, zones: null, sources: ['crafted'] },
    bags: { running: false, result: null, fightId: allFights(groups)[0]?.id ?? '', exclude: [] },
    compare: { running: false },
  }
}
