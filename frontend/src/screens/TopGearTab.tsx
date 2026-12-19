import { useEffect, useMemo, useState } from 'react'
import { api, errorText } from '../api/client'
import type { BagItem, Fight, GearSet, ItemRef, Metric, Swap, TopGearOptions, TopGearSetup, TopGearSlot } from '../api/types'
import { fmt, fmt1, mmss, quality, signed1, targetsText } from '../lib/format'
import { Icon } from '../ui/Icon'
import { OpenInSite } from '../ui/OpenInSite'
import { Progress } from '../ui/Progress'
import { toast, toastError } from '../ui/Toast'
import { tipProps } from '../ui/Tooltip'
import { allFights, fightById, type PaneCtx } from './ctx'

// The site's Combinations mode on the character's own gear: every mix of what it wears and carries, each item crossed
// with the enchants ticked for its slot, ranked against what it wears now.

const METRIC_NAMES: Record<Metric, string> = { dps: 'DPS', tps: 'TPS', dtps: 'DTPS', tmi: 'TMI' }
const lowerFirst = (m: Metric) => m === 'dtps' || m === 'tmi'

export function TopGearTab({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, fights } = ctx
  const job = ctx.tools.topgear
  const fight = fightById(fights, job.fightId) ?? allFights(fights)[0]
  const [groupName, setGroupName] = useState(fight?.group ?? fights[0]?.name ?? '')
  const shown = fights.find((g) => g.name === groupName) ?? fights[0]
  const [setup, setSetup] = useState<TopGearSetup | null>(null)
  const [count, setCount] = useState<number | null>(null)
  const [progress, setProgress] = useState(0)
  useEffect(() => {
    setSetup(null)
    api.TopGearSetup(char.key, spec.group).then(setSetup, (e) => toastError(errorText(e)))
  }, [char.key, spec.group, char.lastSync])
  useEffect(() => {
    if (!job.running) return setProgress(0)
    const t = setInterval(() => api.Status().then((s) => setProgress(s.progress), () => {}), 500)
    return () => clearInterval(t)
  }, [job.running])

  const metrics = setup?.metrics ?? ['dps']
  const metric: Metric = job.metric && metrics.includes(job.metric) ? job.metric : metrics[0]
  const slots = setup?.slots ?? []
  const enchants = useMemo(
    () => job.enchants ?? Object.fromEntries(slots.map((s) => [s.slot, s.defaults ?? []])),
    [job.enchants, slots],
  )
  const off = new Set(job.exclude)
  const opts: TopGearOptions = { excluded: job.exclude, enchants, metric }
  const optsKey = JSON.stringify([opts, fight?.id])
  // The count follows every change, a moment after the last.
  useEffect(() => {
    if (!setup || !fight) return
    setCount(null)
    const t = setTimeout(() => {
      api.TopGearCount(char.key, spec.group, fight.id, opts).then(setCount, () => setCount(null))
    }, 300)
    return () => clearTimeout(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [optsKey, setup])

  const toggleItem = (id: number) => {
    const next = new Set(off)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    ctx.patch('topgear', { exclude: [...next] })
  }
  const setEnchants = (slot: string, ids: number[]) => ctx.patch('topgear', { enchants: { ...enchants, [slot]: ids } })
  const result = job.result
  const resultFight = result ? fightById(fights, job.fightId) : undefined
  const find = async () => {
    if (!fight) return
    const r = await ctx.run('topgear', fight.id, () => api.TopGear(char.key, spec.group, fight.id, opts))
    if (r) toast(`Simmed ${fmt(r.combinations)} gear sets in ${fmt1(r.seconds)} s.`)
  }

  return (
    <>
      <div className="pane" style={{ marginBottom: 16 }}>
        <div className="step"><span className="n">1</span><h2>Who are you fighting?</h2></div>
        <div className="chips" style={{ marginBottom: 12 }}>
          {fights.map((g) => (
            <button key={g.name} type="button" className={`chip${g.name === shown?.name ? ' on' : ''}`} onClick={() => setGroupName(g.name)}>
              {g.name}
            </button>
          ))}
        </div>
        <div className="tiles">
          {(shown?.fights ?? []).map((f) => (
            <button key={f.id} type="button" className={`tile${f.id === fight?.id ? ' on' : ''}`} onClick={() => ctx.patch('topgear', { fightId: f.id })}>
              <Icon icon={f.icon} className="lg" />
              {f.name}
            </button>
          ))}
        </div>
        {fight && <FightInfo f={fight} />}
      </div>
      <div className="two bags">
        <div className="pane">
          <div className="step"><span className="n">2</span><h2>What to try</h2></div>
          <div className="muted small" style={{ marginBottom: 6 }}>
            Your gear is always in. Click a bag or bank item to leave it out; tick the enchants to try on each slot.
          </div>
          {!setup ? (
            <Progress on />
          ) : (
            <div className="tgslots">
              {slots.map((s) => (
                <SlotRow key={s.slot} s={s} off={off} onToggle={toggleItem} ticked={enchants[s.slot] ?? []} onEnchants={(ids) => setEnchants(s.slot, ids)} />
              ))}
            </div>
          )}
          {metrics.length > 1 && (
            <label className="field" style={{ marginTop: 12 }}>
              Rank by
              <select className="select" value={metric} onChange={(e) => ctx.patch('topgear', { metric: e.target.value as Metric })}>
                {metrics.map((m) => <option key={m} value={m}>{METRIC_NAMES[m]}</option>)}
              </select>
            </label>
          )}
          <div className="tgfoot">
            <span className="muted small">
              {count === null ? 'Counting gear sets…' : `${fmt(count)} gear ${count === 1 ? 'set' : 'sets'} to sim`}
            </span>
            {setup && (
              <button className="btn sm" type="button" onClick={() => ctx.patch('topgear', { enchants: null, exclude: [] })}>Back to the defaults</button>
            )}
          </div>
          <button className="btn gold" type="button" style={{ width: '100%', marginTop: 10 }} disabled={job.running || !fight || count === 0} onClick={find}>
            {job.running ? 'Finding the best set…' : 'Find best set'}
          </button>
          <Progress on={job.running} value={progress} />
        </div>
        <div className="pane">
          <div className="step"><span className="n">3</span><h2>{resultFight ? `Wear this for ${resultFight.name}` : 'Wear this'}</h2></div>
          {result && resultFight ? (
            <Result ctx={ctx} sets={result.sets ?? []} fight={resultFight} metric={result.metric} />
          ) : (
            <div className="muted">Pick the boss, then press Find best set.</div>
          )}
        </div>
      </div>
    </>
  )
}

function SlotRow({ s, off, onToggle, ticked, onEnchants }: { s: TopGearSlot; off: Set<number>; onToggle: (id: number) => void; ticked: number[]; onEnchants: (ids: number[]) => void }) {
  const all = s.enchants ?? []
  const byId = new Map(all.map((e) => [e.id, e]))
  const rest = all.filter((e) => !ticked.includes(e.id))
  return (
    <div className="tgslot">
      <div className="tgname">{s.slot}</div>
      <div className="tgitems">
        {(s.worn ?? []).map((it, k) => <Worn key={`w${k}`} it={it} />)}
        {(s.items ?? []).map((b, k) => <Bag key={`${b.item.id}-${k}`} b={b} off={off.has(b.item.id)} onClick={() => onToggle(b.item.id)} />)}
      </div>
      {all.length > 0 && (
        <div className="tgench">
          {ticked.map((id) => (
            <span className="pk" key={id}>
              <span className="nm">{shortEnchant(byId.get(id)?.name ?? `Enchant ${id}`)}</span>
              <button type="button" aria-label="Remove" onClick={() => onEnchants(ticked.filter((x) => x !== id))}>×</button>
            </span>
          ))}
          {rest.length > 0 && (
            <select className="addench" value="" aria-label={`Add an enchant to ${s.slot}`} onChange={(e) => e.target.value && onEnchants([...ticked, Number(e.target.value)])}>
              <option value="">{ticked.length ? '+ enchant' : 'Keep enchants · + try one'}</option>
              {rest.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}
            </select>
          )}
        </div>
      )}
    </div>
  )
}

// "Enchant Cloak - Agility" reads as "Agility"; an Arcanum or a kit keeps its name.
const shortEnchant = (name: string) => name.replace(/^Enchant [^-]+ - /, '')

function FightInfo({ f }: { f: Fight }) {
  return (
    <div className="fightinfo">
      <span><b>{f.name}</b></span>
      {(f.enemies ?? []).length > 1 ? (
        <span>{f.enemies!.map((e) => `${e.name} (${e.mobType})`).join(' + ')}</span>
      ) : (
        f.mobType && f.mobType !== 'Unknown' && <span>{f.mobType}</span>
      )}
      {f.level > 0 && <span>Level {f.level}</span>}
      {(f.enemies ?? []).length <= 1 && <span>{targetsText(f)}</span>}
      {f.raidSize > 0 && <span>{f.raidSize}-player</span>}
      <span>About {mmss(f.duration)}</span>
      {f.damage && <span>Damage in real kills: {f.damage}</span>}
      {f.estimated && <span className="est">Level, type or length estimated</span>}
    </div>
  )
}

function Worn({ it }: { it: ItemRef }) {
  const q = quality(it.quality)
  return (
    <span className="bagitem worn" {...tipProps(<><div className={`n t-${q}`}>{it.name}</div><div className="muted">Worn: always in</div></>)}>
      <Icon icon={it.icon} className={`q-${q}`} />
    </span>
  )
}

function Bag({ b, off, onClick }: { b: BagItem; off: boolean; onClick: () => void }) {
  const q = quality(b.item.quality)
  const tip = (
    <>
      <div className={`n t-${q}`}>{b.item.name}</div>
      <div>{b.slot}</div>
      <div className="muted">In your {b.where === 'bank' ? 'bank' : 'bags'}</div>
      {off && <div className="o">Left out</div>}
    </>
  )
  return (
    <button type="button" className={`bagitem${off ? ' off' : ''}`} onClick={onClick} aria-pressed={!off} aria-label={b.item.name} {...tipProps(tip)}>
      <Icon icon={b.item.icon} className={`q-${q}`}>
        <span className="check">✕</span>
      </Icon>
    </button>
  )
}

const ItemIcon = ({ it, cls }: { it: ItemRef | null; cls: string }) => (
  <Icon icon={it?.icon} className={`${cls} q-${it ? quality(it.quality) : 'none'}`} />
)

const enchantOnly = (s: Swap) => !!s.from && s.from.id === s.to.id

function swapText(s: Swap) {
  if (enchantOnly(s)) return `${s.slot}: enchant ${s.enchant ? shortEnchant(s.enchant.name) : ''}`
  return s.to.name + (s.enchant ? ` with ${shortEnchant(s.enchant.name)}` : '')
}

function Result({ ctx, sets, fight, metric }: { ctx: PaneCtx; sets: GearSet[]; fight: Fight; metric: Metric }) {
  const [sending, setSending] = useState(false)
  const best = sets[0]
  if (!best) return <div className="muted">Nothing to compare.</div>
  const swaps = best.swaps ?? []
  const itemSwaps = swaps.filter((s) => !enchantOnly(s))
  const enchants = swaps.filter((s) => s.enchant)
  const unit = METRIC_NAMES[metric]
  const good = (d: number) => (lowerFirst(metric) ? d < 0 : d > 0)

  const equip = async () => {
    setSending(true)
    try {
      ctx.onStatus(await api.SendSetToGame(ctx.char.key, `WoWSims · ${fight.name}`, swaps))
      toast('Sent to the game. /reload, then press Create set to save it as an equipment set.')
    } catch (e) {
      toastError(errorText(e))
    } finally {
      setSending(false)
    }
  }

  return (
    <div className="result">
      {swaps.length === 0 ? (
        <>
          <div className="muted">What you wear now is the best set for this fight.</div>
          <div><OpenInSite charKey={ctx.char.key} group={ctx.spec.group} fightId={fight.id} /></div>
        </>
      ) : (
        <>
          <div style={{ display: 'flex', alignItems: 'baseline', gap: 10, flexWrap: 'wrap' }}>
            <span className={`gain${good(best.delta) ? '' : ' flat'}`}>{signed1(best.delta)}</span>
            <span className="muted">{unit} over what you wear now · ± {fmt1(best.margin)}</span>
          </div>
          {swaps.map((s, k) => (
            <div className="swap" key={k}>
              <span className="old"><ItemIcon it={s.from} cls="lg" /></span>
              <span className="arrow">→</span>
              <ItemIcon it={s.to} cls="lg" />
              <span>
                <b className={`t-${quality(s.to.quality)}`}>{s.to.name}</b>
                <br />
                <span className="muted small">
                  {enchantOnly(s) ? 'keep it, ' : s.from ? `replaces ${s.from.name}` : `goes in the empty ${s.slot} slot`}
                  {s.enchant && <>{enchantOnly(s) ? '' : ', '}enchant <span className="ench">{shortEnchant(s.enchant.name)}</span></>}
                </span>
              </span>
            </div>
          ))}
          {enchants.length > 0 && (
            <div className="muted small">The game set puts the items on; the enchants you apply yourself.</div>
          )}
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            {itemSwaps.length > 0 && <button className="btn gold" type="button" onClick={equip} disabled={sending}>{sending ? 'Sending…' : 'Make a set in game'}</button>}
            <OpenInSite charKey={ctx.char.key} group={ctx.spec.group} fightId={fight.id} swaps={swaps} />
          </div>
        </>
      )}
      {sets.length > 1 && (
        <div>
          {sets.slice(1).map((set, k) => {
            const sw = set.swaps ?? []
            const first = sw[0]?.to ?? null
            return (
              <div className="alt" key={k}>
                <ItemIcon it={first} cls="sm" />
                <span>
                  {sw.length === 0 ? <b>What you wear now</b> : <b className={`t-${quality(first!.quality)}`}>{swapText(sw[0])}</b>}{' '}
                  <span className="muted">{sw.length > 1 ? `and ${sw.slice(1).map(swapText).join(', ')}` : ''}</span>
                  {set.tie && <span className="muted small"> · tied with the top set</span>}
                </span>
                <span className={`d ${set.delta === 0 ? 'muted' : good(set.delta) ? 'pos' : 'neg'}`}>{signed1(set.delta)}</span>
                <OpenInSite charKey={ctx.char.key} group={ctx.spec.group} fightId={fight.id} swaps={sw} compact />
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
