import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errorText } from '../api/client'
import type { Character, FightGroup, Status } from '../api/types'
import { classColor, className, playstyleName, pointsText } from '../lib/format'
import { go, TABS, type TabId } from '../lib/route'
import { Icon } from '../ui/Icon'
import { toastError } from '../ui/Toast'
import { emptyTools, practiceFight, withSaved, type PaneCtx, type SimTool, type Tools } from './ctx'
import { FightBar } from './FightSelect'
import { CharacterTab } from './CharacterTab'
import { UpgradesTab } from './UpgradesTab'
import { TopGearTab } from './TopGearTab'
import { SimTab } from './SimTab'
import iconCharacter from '../assets/icons/inv_misc_bag_08.jpg'
import iconUpgrades from '../assets/icons/ability_hunter_snipershot.jpg'
import iconBags from '../assets/icons/inv_misc_bag_06.jpg'
import iconSim from '../assets/icons/ability_whirlwind.jpg'

const TAB_ICONS: Record<TabId, string> = { character: iconCharacter, upgrades: iconUpgrades, topgear: iconBags, sim: iconSim }

export function CharacterScreen({ charKey, tab, stamp, savedAt, onStatus }: { charKey: string; tab: TabId; stamp: number; savedAt: number; onStatus: (s: Status) => void }) {
  const [char, setChar] = useState<Character | null>(null)
  const [error, setError] = useState('')
  const [fights, setFights] = useState<FightGroup[] | null>(null)
  const [group, setGroup] = useState<number | null>(null)
  const [tools, setTools] = useState<Record<number, Tools>>({})
  const [fightBy, setFightBy] = useState<Record<number, string>>({})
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
  }, [charKey, stamp])

  const specs = char?.specList ?? []
  const spec = specs.find((s) => s.group === group) ?? specs.find((s) => s.active) ?? specs[0]
  const g = spec?.group ?? 0
  const t = tools[g] ?? (fights ? emptyTools(fights) : null)

  // The saved results, and on the first read the saved options, whenever an export lands or a result is saved.
  const hasChar = !!char
  const loadSaved = useCallback(() => {
    if (!hasChar || !fights) return
    api.Saved(charKey, g).then(
      (saved) => {
        setFightBy((all) => ({ ...all, [g]: saved.fight }))
        setTools((all) => ({ ...all, [g]: withSaved(all[g] ?? emptyTools(fights), saved, !all[g]) }))
      },
      () => {},
    )
  }, [charKey, g, fights, hasChar])
  useEffect(loadSaved, [loadSaved, stamp, savedAt])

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
        tools: t,
        fight: fightBy[g] ?? practiceFight(fights),
        setFight: (id) => {
          setFightBy((all) => ({ ...all, [g]: id }))
          api.SetFight(charKey, g, id).then(loadSaved, (e) => toastError(errorText(e)))
        },
        patch: (k, v) => patchGroup(g, k, v),
        run: async (k: SimTool, fightId, fn) => {
          patchGroup(g, k, { running: true, fightId })
          try {
            const r = await fn()
            patchGroup(g, k, { running: false, result: r })
            loadChar()
            loadSaved()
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
      {ctx && ctx.spec.supported && <FightBar ctx={ctx} />}
      {!ctx ? (
        <div className="pane notice"><h2>No talents yet</h2><div>Log in with this character and /reload so the addon saves its talents.</div></div>
      ) : tab === 'character' ? (
        <CharacterTab ctx={ctx} />
      ) : !ctx.spec.supported ? (
        <Unsupported text={ctx.spec.unsupported} name={ctx.spec.name} />
      ) : tab === 'upgrades' ? (
        <UpgradesTab ctx={ctx} />
      ) : tab === 'topgear' ? (
        <TopGearTab ctx={ctx} />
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
