// Routes: #/ is the character list, #/c/<key>/<tab> a character.
export const TABS = [
  { id: 'character', label: 'Character', icon: 'inv_misc_bag_08' },
  { id: 'upgrades', label: 'Upgrade Finder', icon: 'ability_hunter_snipershot' },
  { id: 'bags', label: 'Best in Bags', icon: 'inv_misc_bag_06' },
  { id: 'sim', label: 'Quick Sim', icon: 'ability_whirlwind' },
] as const
export type TabId = (typeof TABS)[number]['id']

export type Route = { screen: 'list' } | { screen: 'char'; key: string; tab: TabId }

export function parseHash(): Route {
  const m = location.hash.match(/^#\/c\/([^/]+)(?:\/(\w+))?/)
  if (!m) return { screen: 'list' }
  const tab = TABS.find((t) => t.id === m[2])?.id ?? 'character'
  return { screen: 'char', key: decodeURIComponent(m[1]), tab }
}

export const go = {
  list: () => {
    location.hash = '#/'
  },
  char: (key: string, tab: TabId = 'character') => {
    location.hash = `#/c/${encodeURIComponent(key)}/${tab}`
  },
}
