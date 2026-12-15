import { useEffect, useState } from 'react'
import { api, errorText } from '../api/client'
import type { CharacterSummary, Status } from '../api/types'
import { classColor, className, fmt } from '../lib/format'
import { go } from '../lib/route'
import { Icon } from '../ui/Icon'
import { toastError } from '../ui/Toast'
import { WowDir } from '../ui/WowDir'

const RULESETS = ['PvP', 'Normal', 'RP', 'RP-PvP', 'Hardcore']

export function Characters({ stamp, status, onStatus }: { stamp: number; status: Status | null; onStatus: (s: Status) => void }) {
  const [list, setList] = useState<CharacterSummary[] | null>(null)
  useEffect(() => {
    let alive = true
    api.Characters().then(
      (l) => alive && setList(l ?? []),
      (e) => toastError(errorText(e)),
    )
    return () => {
      alive = false
    }
  }, [stamp])

  // One group per realm in its region.
  const realms = new Map<string, CharacterSummary[]>()
  for (const c of list ?? []) realms.set(`${c.region}/${c.realm}`, [...(realms.get(`${c.region}/${c.realm}`) ?? []), c])
  const setRuleset = (c: CharacterSummary, ruleset: string) =>
    api.SetRuleset(c.region, c.realm, ruleset).then((l) => setList(l ?? []), (e) => toastError(errorText(e)))

  return (
    <section className="screen">
      <div className="select-head">
        <div>
          <h1>Characters</h1>
          <div className="muted small" style={{ marginTop: 4 }}>From the WoWSims Link addon. /reload in game and they update here.</div>
        </div>
      </div>
      {list && list.length === 0 && status && <Welcome status={status} onStatus={onStatus} />}
      {[...realms].map(([group, chars]) => {
        const factions = [...new Set(chars.map((c) => c.faction))]
        const first = chars[0]
        return (
          <div className="realm" key={group}>
            <div className="realm-h">
              <span>{first.realm || 'Unknown realm'}</span>
              {first.region && <span className="tag region">{first.region}</span>}
              <select
                className={`tag ruleset rs-${(first.ruleset || 'none').toLowerCase()}`}
                value={first.ruleset}
                title="The game shows a realm's ruleset only on the realm list, so set it once here"
                onChange={(e) => setRuleset(first, e.target.value)}
              >
                <option value="">Set ruleset</option>
                {RULESETS.map((r) => <option key={r} value={r}>{r}</option>)}
              </select>
              {factions.length === 1 && factions[0] && <span>{factions[0]}</span>}
            </div>
            <div className="plates">{chars.map((c) => <Plate key={c.key} c={c} />)}</div>
          </div>
        )
      })}
    </section>
  )
}

function Plate({ c }: { c: CharacterSummary }) {
  const active = c.specs?.find((s) => s.active) ?? c.specs?.[0]
  const specs = (c.specs ?? []).map((s) => s.name).filter(Boolean).join(' / ')
  const missing = /missing/i.test(c.note)
  return (
    <button className="plate" type="button" onClick={() => go.char(c.key)}>
      <Icon icon={active?.icon} className="lg" />
      <div className="info">
        <div className="nm" style={{ color: classColor(c.class) }}>{c.name}</div>
        <div className="muted small">Level {c.level} {c.race} {className(c.class)}{specs ? ` · ${specs}` : ''}</div>
      </div>
      <div className="right">
        <div className="dps">{c.dps > 0 ? fmt(c.dps) : '–'}</div>
        {c.note ? <div className={missing ? 'muted small' : 'up'}>{missing ? c.note : `▲ ${c.note}`}</div> : <div className="muted small">DPS</div>}
      </div>
    </button>
  )
}

// No export yet: what to do in game, with the addon install and the game folder.
function Welcome({ status, onStatus }: { status: Status; onStatus: (s: Status) => void }) {
  const [installing, setInstalling] = useState(false)
  const install = async () => {
    setInstalling(true)
    try {
      onStatus(await api.InstallAddon())
    } catch (e) {
      toastError(errorText(e))
    } finally {
      setInstalling(false)
    }
  }
  const addonOk = status.addonInstalled && !status.addonOutdated
  return (
    <div className="welcome">
      <div className="pane">
        <h2>No characters yet</h2>
        <div className="wsteps">
          <div className="wstep">
            <span className={`n${addonOk ? ' done' : ''}`}>{addonOk ? '✓' : '1'}</span>
            <div>
              <b>{addonOk ? 'WoWSims Link addon installed' : status.addonOutdated ? 'Update the WoWSims Link addon' : 'Install the WoWSims Link addon'}</b>
              <div className="muted small">It saves your gear, bags and talents for the app to read.</div>
              {!addonOk && (
                <button className="btn gold" type="button" onClick={install} disabled={installing || !status.found}>
                  {installing ? 'Installing…' : status.addonOutdated ? 'Update addon' : 'Install addon'}
                </button>
              )}
            </div>
          </div>
          <div className="wstep">
            <span className="n">2</span>
            <div>
              <b>Log in to the character</b>
              <div className="muted small">Start WoW Forever and pick the character you want to sim.</div>
            </div>
          </div>
          <div className="wstep">
            <span className="n">3</span>
            <div>
              <b>Type /reload</b>
              <div className="muted small">The game saves the addon's data on /reload or logout. The character shows up here a moment later.</div>
            </div>
          </div>
        </div>
      </div>
      <div className="pane">
        <div>
          <h2 style={{ marginBottom: 6 }}>Game folder</h2>
          <WowDir status={status} onStatus={onStatus} />
        </div>
      </div>
    </div>
  )
}
