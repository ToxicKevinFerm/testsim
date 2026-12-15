import type { Fight, Spec } from '../api/types'

export const fmt = (n: number) => Math.round(n).toLocaleString('en-US')
export const fmt1 = (n: number) => n.toLocaleString('en-US', { minimumFractionDigits: 1, maximumFractionDigits: 1 })
export const signed1 = (n: number) => (n > 0 ? '+' : n < 0 ? '−' : '') + fmt1(Math.abs(n))

export function mmss(seconds: number): string {
  const s = Math.round(seconds)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

export function ago(unix: number, nowMs = Date.now()): string {
  if (!unix) return 'never'
  const s = Math.max(0, Math.round(nowMs / 1000 - unix))
  if (s < 60) return 'just now'
  const m = Math.round(s / 60)
  if (m < 60) return `${m} min ago`
  const h = Math.round(m / 60)
  if (h < 48) return `${h} h ago`
  return `${Math.round(h / 24)} days ago`
}

export function clock(unix: number): string {
  return new Date(unix * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

const CLASS_COLORS: Record<string, string> = {
  DEATHKNIGHT: '#C41E3A',
  DRUID: '#FF7C0A',
  HUNTER: '#AAD372',
  MAGE: '#3FC7EB',
  PALADIN: '#F48CBA',
  PRIEST: '#F2F2F2',
  ROGUE: '#FFF468',
  SHAMAN: '#2F86F0',
  WARLOCK: '#8788EE',
  WARRIOR: '#C69B6D',
}
export const classColor = (token: string) => CLASS_COLORS[token] ?? 'var(--fg)'
export const className = (token: string) => (token === 'DEATHKNIGHT' ? 'Death Knight' : token.charAt(0) + token.slice(1).toLowerCase())

const QUALITY = ['poor', 'common', 'uncommon', 'rare', 'epic', 'legendary']
export const quality = (q: number | undefined) => QUALITY[q ?? 1] ?? 'common'

export const sum = (a: number[] | null | undefined) => (a ?? []).reduce((s, n) => s + n, 0)
export const pointsText = (p: number[] | null | undefined) => (p ?? []).join(' / ')

export const playstyleName = (s: Spec) => s.playstyles?.find((p) => p.id === s.playstyle)?.name ?? ''

export function targetsText(f: Fight): string {
  return f.targets === 1 ? '1 target' : `${f.targets} targets`
}

// The Practice fights come first, then the dungeons.
export function practiceFirst<T extends { name: string }>(groups: T[]): T[] {
  return [...groups.filter((g) => g.name === 'Practice'), ...groups.filter((g) => g.name !== 'Practice')]
}
