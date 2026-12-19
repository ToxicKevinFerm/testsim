// The app's methods (docs/CONTRACTS.md section 3): the Wails bindings inside the app, POST /api/<Method> under the
// browser dev server, or the fake backend when the URL has ?fake.
import type {
  Character,
  CharacterSummary,
  FightGroup,
  DropsSetup,
  Update,
  TalentCompare,
  TopGearOptions,
  TopGearResult,
  TopGearSetup,
  UpgradeOptions,
  Playstyle,
  QuickSimResult,
  Saved,
  Status,
  Swap,
  UpgradeResult,
} from './types'

declare global {
  interface Window {
    go?: { main?: { App?: Record<string, (...args: unknown[]) => Promise<unknown>> } }
  }
}

export const isFake = new URLSearchParams(location.search).has('fake')

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  if (isFake) return (await import('./fake')).fakeCall(method, args) as Promise<T>
  const bound = window.go?.main?.App?.[method]
  if (bound) return (await bound(...args)) as T
  const res = await fetch(`/api/${method}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(args),
  })
  if (!res.ok) throw new Error((await res.text()) || `${method} failed (${res.status})`)
  return (await res.json()) as T
}

export const api = {
  Status: () => call<Status>('Status'),
  SetWowDir: (path: string) => call<Status>('SetWowDir', path),
  InstallAddon: () => call<Status>('InstallAddon'),
  Characters: () => call<CharacterSummary[] | null>('Characters'),
  Character: (key: string) => call<Character>('Character', key),
  Fights: (key: string) => call<FightGroup[] | null>('Fights', key),
  SetPlaystyle: (key: string, group: number, playstyle: string) =>
    call<Character>('SetPlaystyle', key, group, playstyle),
  QuickSim: (key: string, group: number, fightId: string) => call<QuickSimResult>('QuickSim', key, group, fightId),
  ComparePlaystyles: (key: string, group: number, fightId: string) =>
    call<Playstyle[] | null>('ComparePlaystyles', key, group, fightId),
  CheckUpdate: () => call<Update>('CheckUpdate'),
  InstallUpdate: () => call<Update>('InstallUpdate'),
  SimLink: (key: string, group: number, fightId: string, swaps: Swap[]) => call<string>('SimLink', key, group, fightId, swaps),
  SetRuleset: (region: string, realm: string, ruleset: string) => call<CharacterSummary[] | null>('SetRuleset', region, realm, ruleset),
  DropsSetup: (key: string, group: number) => call<DropsSetup>('DropsSetup', key, group),
  UpgradeFinder: (key: string, group: number, fightId: string, opts: UpgradeOptions) =>
    call<UpgradeResult>('UpgradeFinder', key, group, fightId, opts),
  TopGearSetup: (key: string, group: number) => call<TopGearSetup>('TopGearSetup', key, group),
  TopGearCount: (key: string, group: number, fightId: string, opts: TopGearOptions) =>
    call<number>('TopGearCount', key, group, fightId, opts),
  TopGear: (key: string, group: number, fightId: string, opts: TopGearOptions) =>
    call<TopGearResult>('TopGear', key, group, fightId, opts),
  Saved: (key: string, group: number) => call<Saved>('Saved', key, group),
  SetFight: (key: string, group: number, fightId: string) => call<null>('SetFight', key, group, fightId),
  CompareTalents: (key: string, group: number, fightId: string, pasted: string[]) =>
    call<TalentCompare>('CompareTalents', key, group, fightId, pasted),
  SendSetToGame: (key: string, name: string, swaps: Swap[]) => call<Status>('SendSetToGame', key, name, swaps),
}

export function errorText(e: unknown): string {
  if (e instanceof Error) return e.message
  return String(e)
}

// Opens a link in the system browser: Wails's runtime in the app, a new tab in a browser.
export function openURL(url: string) {
  const rt = (window as unknown as { runtime?: { BrowserOpenURL?: (u: string) => void } }).runtime
  if (rt?.BrowserOpenURL) rt.BrowserOpenURL(url)
  else window.open(url, '_blank', 'noopener')
}
