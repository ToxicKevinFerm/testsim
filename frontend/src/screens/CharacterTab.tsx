import { useEffect, useState } from 'react'
import { api, errorText } from '../api/client'
import type { GearSlot, Playstyle, Stat, TalentBuild, Tree } from '../api/types'
import { fmt, fmt1, playstyleName, pointsText, quality, signed1 } from '../lib/format'
import { go } from '../lib/route'
import { OpenInSite } from '../ui/OpenInSite'
import { Icon, IconImg } from '../ui/Icon'
import { Progress } from '../ui/Progress'
import { toast, toastError } from '../ui/Toast'
import { tipProps } from '../ui/Tooltip'
import stageBg from '../assets/stage.jpg'
import iconUpgrades from '../assets/icons/ability_hunter_snipershot.jpg'
import iconBags from '../assets/icons/inv_misc_bag_06.jpg'
import iconSim from '../assets/icons/ability_whirlwind.jpg'
import { fightById, practiceFight, type PaneCtx } from './ctx'
import { RunNote } from './FightSelect'

const LEFT = ['Head', 'Neck', 'Shoulder', 'Back', 'Chest', 'Wrist']
const RIGHT = ['Hands', 'Waist', 'Legs', 'Feet', 'Finger 1', 'Finger 2', 'Trinket 1', 'Trinket 2']
const WEAPONS = ['Main Hand', 'Off Hand', 'Ranged']

export function CharacterTab({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, tools } = ctx
  const gear = char.gear ?? []
  const bySlot = new Map(gear.map((s) => [s.slot, s]))
  const pick = (names: string[]) => names.map((n) => bySlot.get(n)).filter((s): s is GearSlot => !!s)
  const mainHand = bySlot.get('Main Hand')
  const weapons = pick(WEAPONS).filter((s) => s.item || (s.slot === 'Off Hand' ? !mainHand?.item : true))

  const bestUpgrade = Math.max(0, ...gear.map((s) => s.upgrade?.dps ?? 0))
  const gearGain = tools.topgear.result?.metric === 'dps' ? (tools.topgear.result.sets?.[0]?.delta ?? 0) : 0
  const style = playstyleName(spec)

  return (
    <>
      <div className="doll">
        <div className="col">{pick(LEFT).map((s) => <Slot key={s.slot} s={s} />)}</div>
        <div className="stage" style={{ backgroundImage: `url(${stageBg})` }}>
          <div className="stage-in">
            {spec.supported ? (
              <>
                <div>
                  <div className="bigdps">{spec.dps > 0 ? fmt(spec.dps) : '–'}<small>DPS</small></div>
                  <div className="muted small" style={{ marginTop: 6 }}>
                    {spec.dps > 0 ? `${spec.name}${style ? ` · ${style}` : ''} · what you wear now` : 'Not simmed yet: run a Quick Sim'}
                  </div>
                  <div style={{ marginTop: 8 }}><OpenInSite charKey={char.key} group={spec.group} fightId="practice/boss3" /></div>
                </div>
                <div className="actions3">
                  <button className="act" type="button" onClick={() => go.char(char.key, 'upgrades')}>
                    <IconImg src={iconUpgrades} /><b>Upgrades</b>
                    {bestUpgrade > 0 ? <span>+{fmt1(bestUpgrade)} best</span> : <span className="n">Find</span>}
                  </button>
                  <button className="act" type="button" onClick={() => go.char(char.key, 'topgear')}>
                    <IconImg src={iconBags} /><b>Top Gear</b>
                    {gearGain > 0 ? <span>+{fmt1(gearGain)} ready</span> : <span className="n">Try your bags</span>}
                  </button>
                  <button className="act" type="button" onClick={() => go.char(char.key, 'sim')}>
                    <IconImg src={iconSim} /><b>Quick Sim</b><span className="n">Details</span>
                  </button>
                </div>
              </>
            ) : (
              <div>
                <h2 style={{ marginBottom: 6 }}>{spec.name} can't be simmed yet</h2>
                <div className="muted small">{spec.unsupported || 'The sim does not support this spec yet.'}</div>
              </div>
            )}
          </div>
        </div>
        <div className="col right">{pick(RIGHT).map((s) => <Slot key={s.slot} s={s} />)}</div>
      </div>
      {weapons.length > 0 && <div className="weapons">{weapons.map((s) => <Slot key={s.slot} s={s} />)}</div>}
      {(char.warnings?.length ?? 0) > 0 && (
        <div className="warns">{char.warnings!.map((w) => <div className="warn-line" key={w}>{w}</div>)}</div>
      )}
      {(spec.stats?.length ?? 0) > 0 && <Stats stats={spec.stats!} />}
      <div className="lower">
        <div className="pane">
          {spec.supported ? <Playstyles ctx={ctx} /> : (
            <>
              <div className="row-h"><h2>How you play</h2></div>
              <div className="muted">{spec.unsupported || 'The sim does not support this spec yet.'}</div>
            </>
          )}
        </div>
        <div className="pane">
          <div className="row-h">
            <h2>Talents</h2>
            <span className="right">
              <span className="muted small">{pointsText(spec.points)} · from your export</span>
              {spec.supported && (
                <button className="btn sm" type="button" onClick={() => document.getElementById('compare-talents')?.scrollIntoView({ behavior: 'smooth' })}>Compare talents ↓</button>
              )}
            </span>
          </div>
          <Trees trees={spec.trees ?? []} />
        </div>
      </div>
      {spec.supported && <CompareTalents ctx={ctx} />}
    </>
  )
}

const KIND_NAMES: Record<TalentBuild['kind'], string> = { yours: 'Yours', dual: 'Other spec', preset: 'Preset', pasted: 'Pasted' }
const METRIC_NAMES: Record<string, string> = { dps: 'DPS', tps: 'TPS', dtps: 'DTPS', tmi: 'TMI' }

// Your gear under other talents: your other spec's, every preset build of the class, and strings you paste.
function CompareTalents({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, fights } = ctx
  const job = ctx.tools.talents
  const [draft, setDraft] = useState('')
  const [progress, setProgress] = useState(0)
  useEffect(() => {
    if (!job.running) return setProgress(0)
    const t = setInterval(() => api.Status().then((s) => setProgress(s.progress), () => {}), 500)
    return () => clearInterval(t)
  }, [job.running])
  const r = job.result
  const lower = r?.metric === 'dtps' || r?.metric === 'tmi'
  const add = () => {
    const v = draft.trim()
    if (!v) return
    ctx.patch('talents', { pasted: [...job.pasted, v] })
    setDraft('')
  }
  const compare = async () => {
    const res = await ctx.run('talents', ctx.fight, () => api.CompareTalents(char.key, spec.group, ctx.fight, job.pasted))
    if (res) toast(`Simmed ${(res.builds ?? []).filter((b) => !b.error).length} talent builds in ${fmt1(res.seconds)} s.`)
  }
  const copy = (b: TalentBuild) =>
    navigator.clipboard.writeText(b.talents).then(() => toast(`Copied ${b.name}'s talents: ${b.talents}`), () => toastError('Could not copy'))

  return (
    <div className="pane" id="compare-talents" style={{ marginTop: 16 }}>
      <div className="row-h">
        <h2>Compare talents</h2>
        <span className="muted small">Your gear under your other spec, every preset build of your class, and talents you paste, on {fightById(fights, ctx.fight)?.name ?? 'the fight'}</span>
      </div>
      <div className="tcform">
        <label className="field">
          Paste talents
          <span className="tcpaste">
            <input className="input" placeholder="A talent string such as -0053050111-5002302300502210, or a Wowhead talent link" value={draft}
              onChange={(e) => setDraft(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && add()} />
            <button className="btn sm" type="button" onClick={add} disabled={!draft.trim()}>Add</button>
          </span>
        </label>
        <button className="btn gold" type="button" onClick={compare} disabled={job.running}>{job.running ? 'Comparing…' : 'Compare'}</button>
      </div>
      {job.pasted.length > 0 && (
        <div className="picked">
          {job.pasted.map((p, k) => (
            <span className="pk" key={k}>
              <span className="nm">{p}</span>
              <button type="button" aria-label="Remove" onClick={() => ctx.patch('talents', { pasted: job.pasted.filter((_, i) => i !== k) })}>×</button>
            </span>
          ))}
        </div>
      )}
      <Progress on={job.running} value={progress} />
      {r && <div style={{ marginTop: 12 }}><RunNote ctx={ctx} run={job.run} running={job.running} onRun={compare} /></div>}
      {r && (
        <div className="tclist">
          {(r.builds ?? []).map((b) => {
            const good = b.kind !== 'yours' && !b.error && (lower ? b.delta < 0 : b.delta > 0)
            const clear = Math.abs(b.delta) > b.margin
            return (
              <div className={`tcrow${b.kind === 'yours' ? ' mine' : ''}${b.error ? ' err' : ''}`} key={b.id}>
                <span className={`tag k-${b.kind}`}>{KIND_NAMES[b.kind]}</span>
                <span className="tcname">
                  <b>{b.name}</b>
                  {b.tree && <span className="muted"> · {b.tree} {pointsText(b.points)}</span>}
                  <br />
                  <span className="muted small">
                    {b.error ? b.error : `plays ${b.playstyle}${b.same ? ' · your talents' : ''}${b.kind === 'pasted' ? ` · ${b.talents}` : ''}`}
                  </span>
                </span>
                {!b.error && (
                  <>
                    <span className="tcval">{fmt1(b.value)} <small className="muted">{METRIC_NAMES[r.metric]}</small></span>
                    <span className={`tcd ${b.kind === 'yours' ? 'muted' : !clear ? 'tie' : good ? 'pos' : 'neg'}`}>
                      {b.kind === 'yours' ? 'now' : <>{signed1(b.delta)} <small>± {fmt1(b.margin)}</small></>}
                    </span>
                    <button className="btn sm" type="button" title="Copy the talent string" onClick={() => copy(b)}>Copy</button>
                  </>
                )}
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}

function Slot({ s }: { s: GearSlot }) {
  const q = quality(s.item?.quality)
  const name = s.item ? `${s.item.name}${s.suffix ? ` ${s.suffix}` : ''}` : 'Empty'
  const tip = (
    <>
      <div className={`n t-${s.item ? q : 'poor'}`}>{name}</div>
      <div>{s.slot}</div>
      {s.enchant && <div className="g">{s.enchant.name}</div>}
      {s.unknown && <div className="o">Not in the sim's database: sims leave it out</div>}
      {s.upgrade && (
        <div className="ws">
          Upgrade: {s.upgrade.item.name} <b>+{fmt1(s.upgrade.dps)} DPS</b>
          {s.upgrade.source && <><br />from {s.upgrade.source}</>}
        </div>
      )}
    </>
  )
  return (
    <button className={`slot${s.item ? '' : ' empty'}${s.unknown ? ' unknown' : ''}`} type="button" {...tipProps(tip)}>
      <Icon icon={s.item?.icon} className={`lg q-${s.item ? q : 'none'}`}>
        {s.upgrade && s.upgrade.dps > 0 && <span className="badge">+{Math.round(s.upgrade.dps)}</span>}
      </Icon>
      <span className="lbl">
        <span className={`nm t-${q}`}>{name}</span>
        <span className={`en${s.unknown ? ' miss' : ''}`}>{s.unknown ? 'Not simmed' : s.enchant?.name || s.slot}</span>
      </span>
    </button>
  )
}

function capText(s: Stat) {
  return s.value.trim().endsWith('%') ? `${s.cap}%` : s.cap.toLocaleString('en-US')
}

function Stats({ stats }: { stats: Stat[] }) {
  return (
    <div className="stats" style={{ '--n': Math.min(stats.length, 6) } as React.CSSProperties}>
      {stats.map((s) => {
        const short = s.cap > 0 && s.current < s.cap
        return (
          <div className={`stat${short ? ' warn' : ''}`} key={s.name}>
            <span>{s.name}{s.cap > 0 ? ` · cap ${capText(s)}` : ''}</span>
            <b>{s.value}</b>
            {s.cap > 0 && <div className="cap"><i style={{ width: `${Math.min(100, (s.current / s.cap) * 100)}%` }} /></div>}
            {s.hint && <div className="hint">{s.hint}</div>}
          </div>
        )
      })}
    </div>
  )
}

// Playstyle carries no icon; these follow the build names, with the spec's icon for the rest.
const STYLE_ICONS: Record<string, string> = { Weave: 'ability_hunter_runningshot', Melee: 'ability_dualwield', Turret: 'inv_weapon_bow_07' }

function Playstyles({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, tools, fights } = ctx
  const [saving, setSaving] = useState('')
  const list = spec.playstyles ?? []
  const best = Math.max(0, ...list.map((p) => p.dps))
  const missing = list.some((p) => p.usable && !p.dps)

  const choose = async (p: Playstyle) => {
    if (!p.usable || p.id === spec.playstyle || saving) return
    setSaving(p.id)
    try {
      ctx.setChar(await api.SetPlaystyle(char.key, spec.group, p.id))
      toast(`Sims for ${spec.name} now use the ${p.name} rotation.`)
    } catch (e) {
      toastError(errorText(e))
    } finally {
      setSaving('')
    }
  }
  const simAll = async () => {
    ctx.patch('compare', { running: true })
    try {
      const filled = (await api.ComparePlaystyles(char.key, spec.group, practiceFight(fights))) ?? []
      const byId = new Map(filled.map((p) => [p.id, p]))
      ctx.setChar({
        ...char,
        specList: (char.specList ?? []).map((s) =>
          s.group === spec.group ? { ...s, playstyles: (s.playstyles ?? []).map((p) => byId.get(p.id) ?? p) } : s,
        ),
      })
    } catch (e) {
      toastError(errorText(e))
    } finally {
      ctx.patch('compare', { running: false })
    }
  }

  return (
    <>
      <div className="row-h">
        <h2>How you play</h2>
        <span className="right">
          <span className="muted small">Simmed with your talents and gear</span>
          {missing && (
            <button className="btn sm" type="button" onClick={simAll} disabled={tools.compare.running}>
              {tools.compare.running ? 'Simming…' : 'Sim all'}
            </button>
          )}
        </span>
      </div>
      {tools.compare.running && <div className="progress run" style={{ margin: '-6px 0 12px' }}><i /></div>}
      <div className="styles">
        {list.map((p) => {
          const on = p.id === spec.playstyle
          return (
            <button key={p.id} type="button" className={`style${on ? ' on' : ''}${p.usable ? '' : ' na'}`} disabled={!p.usable || !!saving} onClick={() => choose(p)}>
              <Icon icon={STYLE_ICONS[p.name] ?? spec.icon} className="lg" />
              <span>
                <b>{p.name}</b>
                <span className="pips" title="How hard to play">
                  {[1, 2, 3].map((k) => <i key={k} className={k <= p.difficulty ? 'f' : ''} />)}
                </span>
                <br />
                <span className="muted small">{p.usable ? p.description : p.note || p.description}</span>
              </span>
              <span className="d">
                {p.dps > 0 ? fmt(p.dps) : '–'}
                <small className={p.dps > 0 && p.dps === best ? 'pos' : 'muted'}>
                  {p.dps > 0 ? (p.dps === best ? 'Best' : `${fmt(p.dps - best)} DPS`) : ''}
                </small>
              </span>
            </button>
          )
        })}
        {list.length === 0 && <div className="muted">No builds for this spec yet.</div>}
      </div>
    </>
  )
}

function Trees({ trees }: { trees: Tree[] }) {
  const main = trees.reduce((bi, t, i) => (t.points > (trees[bi]?.points ?? -1) ? i : bi), 0)
  return (
    <div className="trees">
      {trees.map((tr, ti) => (
        <div className={`tree${ti === main && tr.points > 0 ? ' main' : ''}`} key={tr.name + ti}>
          <h3>{tr.name}<b>{tr.points}</b></h3>
          <div className="tgrid">
            {(tr.talents ?? []).map((t, k) => (
              <span
                key={k}
                className={`tal${t.rank === 0 ? ' zero' : t.rank >= t.max ? ' max' : ''}`}
                style={{ gridRow: t.row + 1, gridColumn: t.col + 1 }}
                {...tipProps(<><div className="n y">{t.name}</div><div>Rank {t.rank}/{t.max}</div></>)}
              >
                <Icon icon={t.icon} />
                {t.rank > 0 && <em>{t.rank}</em>}
              </span>
            ))}
          </div>
        </div>
      ))}
    </div>
  )
}
