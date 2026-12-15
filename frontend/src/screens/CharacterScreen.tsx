import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errorText } from '../api/client'
import type { Character, FightGroup, Instance, Status } from '../api/types'
import { classColor, className, playstyleName, pointsText } from '../lib/format'
import { go, TABS, type TabId } from '../lib/route'
import { Icon } from '../ui/Icon'
import { toastError } from '../ui/Toast'
import { emptyTools, type PaneCtx, type SimTool, type Tools } from './ctx'
import { CharacterTab } from './CharacterTab'
import { UpgradesTab } from './UpgradesTab'
import { BagsTab } from './BagsTab'
import { SimTab } from './SimTab'
import iconCharacter from '../assets/icons/inv_misc_bag_08.jpg'
import iconUpgrades from '../assets/icons/ability_hunter_snipershot.jpg'
import iconBags from '../assets/icons/inv_misc_bag_06.jpg'
import iconSim from '../assets/icons/ability_whirlwind.jpg'

const TAB_ICONS: Record<TabId, string> = { character: iconCharacter, upgrades: iconUpgrades, bags: iconBags, sim: iconSim }

export function CharacterScreen({ charKey, tab, stamp, onStatus }: { charKey: string; tab: TabId; stamp: number; onStatus: (s: Status) => void }) {
  const [char, setChar] = useState<Character | null>(null)
  const [error, setError] = useState('')
  const [fights, setFights] = useState<FightGroup[] | null>(null)
  const [instances, setInstances] = useState<Instance[] | null>(null)
  const [group, setGroup] = useState<number | null>(null)
  const [tools, setTools] = useState<Record<number, Tools>>({})
  const charRef = useRef(char)
  charRef.current = char

  const loadChar = useCallback(() => {
    api.Character(charKey).then(setChar, (e) => {
      if (charRef.current) toastError(errorText(e))
      else setError(errorText(e))
    })
  }, [charKey])

  useEffect(loadChar, [loadChar, stamp])
  useEffect(() => {
    api.Fights(charKey).then(
      (f) => setFights(f ?? []),
      (e) => {
        setFights([])
        toastError(errorText(e))
      },
    )
    api.Instances(charKey).then(
      (i) => setInstances(i ?? []),
      (e) => {
        setInstances([])
        toastError(errorText(e))
      },
    )
  }, [charKey, stamp])

  const specs = char?.specList ?? []
  const spec = specs.find((s) => s.group === group) ?? specs.find((s) => s.active) ?? specs[0]
  const g = spec?.group ?? 0
  const t = tools[g] ?? (fights ? emptyTools(fights) : null)

  const patchGroup = useCallback(
    (grp: number, k: keyof Tools, v: object) =>
      setTools((all) => {
        const cur = all[grp] ?? emptyTools(fights ?? [])
        return { ...all, [grp]: { ...cur, [k]: { ...cur[k], ...v } } }
      }),
    [fights],
  )

  if (error && !char) {
    return (
      <section className="screen">
        <button className="back" type="button" onClick={go.list}>‹ All characters</button>
        <div className="pane notice"><h2>Could not load {charKey.split('/')[1] ?? charKey}</h2><div>{error}</div></div>
      </section>
    )
  }
  if (!char || !fights || !t) {
    return (
      <section className="screen">
        <button className="back" type="button" onClick={go.list}>‹ All characters</button>
        <div className="progress run" style={{ marginTop: 20 }}><i /></div>
      </section>
    )
  }

  const ctx: PaneCtx | null = spec
    ? {
        char,
        spec,
        fights,
        instances,
        tools: t,
        patch: (k, v) => patchGroup(g, k, v),
        run: async (k: SimTool, fightId, fn) => {
          patchGroup(g, k, { running: true, fightId })
          try {
            const r = await fn()
            patchGroup(g, k, { running: false, result: r })
            loadChar()
            return r
          } catch (e) {
            patchGroup(g, k, { running: false })
            toastError(errorText(e))
            return null
          }
        },
        setChar,
        onStatus,
      }
    : null

  return (
    <section className="screen">
      <button className="back" type="button" onClick={go.list}>‹ All characters</button>
      <div className="charhead">
        <Icon icon={spec?.icon} className="xl" />
        <div>
          <div className="nm" style={{ color: classColor(char.class) }}>{char.name}</div>
          <div className="muted">Level {char.level} {char.race} {className(char.class)} · {[char.realm, char.region, char.ruleset].filter(Boolean).join(' · ')}</div>
        </div>
        {specs.length > 0 && (
          <div className="specs">
            {specs.map((s) => {
              const style = playstyleName(s)
              return (
                <button key={s.group} type="button" className={`spec${s.group === g ? ' on' : ''}`} onClick={() => setGroup(s.group)}>
                  <Icon icon={s.icon} className="sm" />
                  <span>
                    <b>{s.name}{style ? ` · ${style}` : ''}</b>
                    <small>
                      {pointsText(s.points)}
                      {s.active ? <> · <span className="live">active in game</span></> : ' · second spec'}
                    </small>
                  </span>
                </button>
              )
            })}
          </div>
        )}
      </div>
      <nav className="tabs">
        {TABS.map((x) => (
          <button key={x.id} className={`tab${x.id === tab ? ' on' : ''}`} type="button" onClick={() => go.char(char.key, x.id)}>
            <img src={TAB_ICONS[x.id]} alt="" />
            {x.label}
          </button>
        ))}
      </nav>
      {!ctx ? (
        <div className="pane notice"><h2>No talents yet</h2><div>Log in with this character and /reload so the addon saves its talents.</div></div>
      ) : tab === 'character' ? (
        <CharacterTab ctx={ctx} />
      ) : !ctx.spec.supported ? (
        <Unsupported text={ctx.spec.unsupported} name={ctx.spec.name} />
      ) : tab === 'upgrades' ? (
        <UpgradesTab ctx={ctx} />
      ) : tab === 'bags' ? (
        <BagsTab ctx={ctx} />
      ) : (
        <SimTab ctx={ctx} />
      )}
    </section>
  )
}

export function Unsupported({ text, name }: { text: string; name: string }) {
  return (
    <div className="pane notice">
      <h2>{name} can't be simmed yet</h2>
      <div>{text || 'The sim does not support this spec yet.'}</div>
    </div>
  )
}
