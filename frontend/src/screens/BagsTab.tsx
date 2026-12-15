import { useState } from 'react'
import { api, errorText } from '../api/client'
import type { BagItem, BagSet, Fight, ItemRef } from '../api/types'
import { ago, fmt, fmt1, mmss, quality, signed1, targetsText } from '../lib/format'
import { Icon } from '../ui/Icon'
import { OpenInSite } from '../ui/OpenInSite'
import { Progress } from '../ui/Progress'
import { toast, toastError } from '../ui/Toast'
import { tipProps } from '../ui/Tooltip'
import { allFights, fightById, type PaneCtx } from './ctx'

export function BagsTab({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, fights } = ctx
  const job = ctx.tools.bags
  const fight = fightById(fights, job.fightId) ?? allFights(fights)[0]
  const [groupName, setGroupName] = useState(fight?.group ?? fights[0]?.name ?? '')
  const shown = fights.find((g) => g.name === groupName) ?? fights[0]
  const bags = char.bags ?? []
  const off = new Set(job.exclude)
  const result = job.result
  const resultFight = result ? fightById(fights, job.fightId) : undefined

  const toggle = (id: number) => {
    const next = new Set(off)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    ctx.patch('bags', { exclude: [...next] })
  }
  const find = async () => {
    if (!fight) return
    const r = await ctx.run('bags', fight.id, () => api.BestInBags(char.key, spec.group, fight.id, job.exclude))
    if (r) toast(`Simmed ${fmt(r.checked)} gear sets in ${fmt1(r.seconds)} s.`)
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
            <button key={f.id} type="button" className={`tile${f.id === fight?.id ? ' on' : ''}`} onClick={() => ctx.patch('bags', { fightId: f.id })}>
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
          {bags.length === 0 ? (
            <div className="muted small">No gear for this character in the bags or the bank. Open your bank once in game and /reload.</div>
          ) : (
            <>
              <div className="muted small" style={{ marginBottom: 8 }}>In your bags and bank. Click an item to leave it out.</div>
              <div className="bag">
                {bags.map((b, k) => <Bag key={`${b.item.id}-${k}`} b={b} off={off.has(b.item.id)} onClick={() => toggle(b.item.id)} />)}
              </div>
              <div className="muted small" style={{ marginTop: 10 }}>
                {bags.filter((b) => !off.has(b.item.id)).length} of {bags.length} items ·{' '}
                {char.bankUpdated ? `bank seen ${ago(char.bankUpdated)}` : 'open your bank in game to add it'}
              </div>
            </>
          )}
          <button className="btn gold" type="button" style={{ width: '100%', marginTop: 14 }} disabled={job.running || !fight} onClick={find}>
            {job.running ? 'Finding the best set…' : 'Find best set'}
          </button>
          <Progress on={job.running} />
        </div>
        <div className="pane">
          <div className="step"><span className="n">3</span><h2>{resultFight ? `Wear this for ${resultFight.name}` : 'Wear this'}</h2></div>
          {result && resultFight ? (
            <Result ctx={ctx} sets={result.sets ?? []} fight={resultFight} />
          ) : (
            <div className="muted">Pick the boss, then press Find best set.</div>
          )}
        </div>
      </div>
    </>
  )
}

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

function Result({ ctx, sets, fight }: { ctx: PaneCtx; sets: BagSet[]; fight: Fight }) {
  const [sending, setSending] = useState(false)
  const best = sets[0]
  if (!best) return <div className="muted">Nothing to compare.</div>
  const swaps = best.swaps ?? []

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
          <div className="muted">What you wear now is the best set from your bags for this fight.</div>
          <div><OpenInSite charKey={ctx.char.key} group={ctx.spec.group} fightId={fight.id} /></div>
        </>
      ) : (
        <>
          <div style={{ display: 'flex', alignItems: 'baseline', gap: 10, flexWrap: 'wrap' }}>
            <span className="gain">{signed1(best.delta)}</span>
            <span className="muted">DPS over what you wear now</span>
          </div>
          {swaps.map((s, k) => (
            <div className="swap" key={k}>
              <span className="old"><ItemIcon it={s.from} cls="lg" /></span>
              <span className="arrow">→</span>
              <ItemIcon it={s.to} cls="lg" />
              <span>
                <b className={`t-${quality(s.to.quality)}`}>{s.to.name}</b>
                <br />
                <span className="muted small">{s.from ? `replaces ${s.from.name}` : `goes in the empty ${s.slot} slot`}</span>
              </span>
            </div>
          ))}
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <button className="btn gold" type="button" onClick={equip} disabled={sending}>{sending ? 'Sending…' : 'Make a set in game'}</button>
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
                  {first ? <b className={`t-${quality(first.quality)}`}>{first.name}</b> : <b>What you wear now</b>}{' '}
                  <span className="muted">{sw.length > 1 ? `and ${sw.slice(1).map((s) => s.to.name).join(', ')}` : sw.length === 1 ? 'alone' : ''}</span>
                  {set.tie && <span className="muted small"> · tied with the top set</span>}
                </span>
                <span className={`d ${set.delta > 0 ? 'pos' : set.delta < 0 ? 'neg' : 'muted'}`}>{signed1(set.delta)}</span>
                <OpenInSite charKey={ctx.char.key} group={ctx.spec.group} fightId={fight.id} swaps={sw} compact />
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
