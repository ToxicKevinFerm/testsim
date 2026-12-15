import { api } from '../api/client'
import type { QuickSimResult } from '../api/types'
import { fmt, fmt1, mmss, practiceFirst } from '../lib/format'
import { FightSelect } from './FightSelect'
import { OpenInSite } from '../ui/OpenInSite'
import { Icon } from '../ui/Icon'
import { Progress } from '../ui/Progress'
import { toast } from '../ui/Toast'
import { tipProps } from '../ui/Tooltip'
import type { PaneCtx } from './ctx'

export function SimTab({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, fights } = ctx
  const job = ctx.tools.quick
  const r = job.result
  // The practice fights as chips; every boss is in the select next to them.
  const list = practiceFirst(fights).slice(0, 1).flatMap((g) => g.fights ?? [])

  const run = async () => {
    const res = await ctx.run('quick', job.fightId, () => api.QuickSim(char.key, spec.group, job.fightId))
    if (res) toast(`${fmt(res.iterations)} fights in ${fmt1(res.seconds)} s.`)
  }

  return (
    <>
      <div className="row-h simhead">
        <div className="chips">
          {list.map((f) => (
            <button key={f.id} type="button" className={`chip${f.id === job.fightId ? ' on' : ''}`} onClick={() => ctx.patch('quick', { fightId: f.id })}>
              {f.name}
            </button>
          ))}
          <FightSelect groups={fights} value={job.fightId} onChange={(id) => ctx.patch('quick', { fightId: id })} />
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <OpenInSite charKey={char.key} group={spec.group} fightId={job.fightId} />
          <button className="btn gold" type="button" onClick={run} disabled={job.running || !job.fightId}>
            {job.running ? 'Running…' : r ? 'Run again' : 'Run'}
          </button>
        </div>
      </div>
      <Progress on={job.running} style={{ margin: '-6px 0 14px' }} />
      {r ? <SimResult ctx={ctx} r={r} /> : (
        <div className="pane notice">
          <h2>Quick Sim</h2>
          <div>Pick a fight and press Run. It sims what you wear with your {spec.name} talents.</div>
        </div>
      )}
    </>
  )
}

function SimResult({ ctx, r }: { ctx: PaneCtx; r: QuickSimResult }) {
  const { char, spec } = ctx
  const abilities = r.abilities ?? []
  const top = Math.max(0.0001, ...abilities.map((a) => a.share))
  const stats = r.stats ?? []
  const capped = stats.find((s) => s.cap > 0)
  const hasMana = r.oomSeconds > 0 || stats.some((s) => s.name === 'Mana')
  const capText = capped ? (capped.value.trim().endsWith('%') ? `${capped.cap}%` : capped.cap.toLocaleString('en-US')) : ''
  const sub = [spec.name, char.pet || (char.class === 'HUNTER' ? 'no pet' : ''), r.petShare > 0 ? `pet ${Math.round(r.petShare * 100)}%` : '']
    .filter(Boolean)
    .join(' · ')

  return (
    <>
      <div className="kv">
        <div><b style={{ color: 'var(--gold)' }}>{fmt(r.dps)}</b><span>DPS · ± {fmt1(r.stdev)}</span></div>
        <div><b>{r.playstyle || '–'}</b><span>{sub}</span></div>
        {r.oomSeconds > 0 ? (
          <div><b>{mmss(r.oomSeconds)}</b><span>until out of mana</span></div>
        ) : hasMana ? (
          <div><b>Never</b><span>runs out of mana</span></div>
        ) : (
          <div><b>{mmss(r.fight.duration)}</b><span>fight length</span></div>
        )}
        {capped ? (
          <div><b>{capped.value}</b><span>{capped.name.toLowerCase()} · cap is {capText}</span></div>
        ) : stats[0] ? (
          <div><b>{stats[0].value}</b><span>{stats[0].name}</span></div>
        ) : (
          <div><b>{fmt(r.iterations)}</b><span>fights simmed</span></div>
        )}
      </div>
      <div className="pane">
        <div className="row-h">
          <h2>Damage done</h2>
          <span className="muted small">Average over {fmt(r.iterations)} fights · {r.fight.name}</span>
        </div>
        <div className="meter">
          {abilities.map((a, k) => (
            <div className="bar" key={`${a.name}-${k}`} {...tipProps(<><div className="n y">{a.name}</div><div>{fmt1(a.dps)} DPS</div><div>{fmt1(a.casts)} per fight</div></>)}>
              <i style={{ width: `${((a.share / top) * 100).toFixed(1)}%` }} />
              <Icon icon={a.icon} />
              <span className="nm">{a.name}</span>
              <span className="v">{fmt(a.dps)}</span>
              <span className="p">{Math.round(a.share * 100)}%</span>
            </div>
          ))}
          {abilities.length === 0 && <div className="muted">No damage recorded.</div>}
        </div>
      </div>
    </>
  )
}
