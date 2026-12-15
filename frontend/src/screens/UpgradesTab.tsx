import { api } from '../api/client'
import type { Instance, ItemUpgrade } from '../api/types'
import { fmt, fmt1, quality, signed1 } from '../lib/format'
import { Icon } from '../ui/Icon'
import { Progress } from '../ui/Progress'
import { toast } from '../ui/Toast'
import { tipProps } from '../ui/Tooltip'
import { fightById, type PaneCtx } from './ctx'
import { FightSelect } from './FightSelect'

// Ticked by default: the instances whose loot fits the character's level, up to five levels past it.
const fits = (level: number, i: Instance) => level >= i.minLevel && level <= i.maxLevel + 5

export function UpgradesTab({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, fights, instances } = ctx
  const job = ctx.tools.upgrades
  const zones = new Set(job.zones ?? (instances ?? []).filter((i) => fits(char.level, i)).map((i) => i.zoneId))
  const fight = fightById(fights, job.fightId)
  const result = job.result

  const toggle = (id: number, on: boolean) => {
    const next = new Set(zones)
    if (on) next.add(id)
    else next.delete(id)
    ctx.patch('upgrades', { zones: [...next] })
  }
  const find = async () => {
    const ids = [...zones]
    const r = await ctx.run('upgrades', job.fightId, () => api.UpgradeFinder(char.key, spec.group, job.fightId, ids))
    if (r) toast(`Simmed ${fmt(r.checked)} items from ${ids.length} ${ids.length === 1 ? 'place' : 'places'} in ${fmt1(r.seconds)} s.`)
  }

  return (
    <div className="two">
      <div className="pane">
        <h2 style={{ marginBottom: 10 }}>Look in</h2>
        {!instances && <Progress on />}
        {(instances ?? []).map((i) => (
          <label className="inst" key={i.zoneId}>
            <input type="checkbox" checked={zones.has(i.zoneId)} onChange={(e) => toggle(i.zoneId, e.target.checked)} />
            {i.name}
            <span className="c">{i.bosses} {i.bosses === 1 ? 'boss' : 'bosses'}</span>
          </label>
        ))}
        {instances && instances.length === 0 && <div className="muted small">No dungeons near this character's level.</div>}
        <label className="field" style={{ marginTop: 12 }}>
          Fight
          <FightSelect groups={fights} value={job.fightId} onChange={(id) => ctx.patch('upgrades', { fightId: id })} />
        </label>
        <button className="btn gold" type="button" style={{ width: '100%', marginTop: 12 }} disabled={job.running || zones.size === 0} onClick={find}>
          {job.running ? 'Finding upgrades…' : 'Find upgrades'}
        </button>
        <Progress on={job.running} />
      </div>
      <div className="pane">
        <div className="row-h">
          <h2>Bosses worth killing</h2>
          <span className="muted small">Each item simmed in your gear{fight ? ` · ${fight.name}` : ''}</span>
        </div>
        {!result ? (
          <div className="muted">Tick the places you can run and press Find upgrades.</div>
        ) : (result.bosses ?? []).length === 0 ? (
          <div className="muted">No upgrades from these places. Tick more on the left and press Find upgrades.</div>
        ) : (
          <>
            <div className="muted small" style={{ marginTop: -6 }}>
              {fmt(result.baseDps)} DPS now · {fmt(result.checked)} items checked
            </div>
            {result.bosses!.map((b) => {
              const items = b.items ?? []
              const good = b.best > 0
              return (
                <div className="boss" key={`${b.npcId}-${b.name}`}>
                  <Icon icon={b.icon} className="lg" />
                  <div><div className="bn">{b.name}</div><div className="muted small">{b.zone}</div></div>
                  <div className={`best${good ? '' : ' none'}`}>{good ? `+${fmt1(b.best)}` : 'none'}</div>
                  {items.length > 0 && <div className="loot">{items.map((u, k) => <Loot key={k} u={u} />)}</div>}
                </div>
              )
            })}
          </>
        )}
      </div>
    </div>
  )
}

function Loot({ u }: { u: ItemUpgrade }) {
  const q = quality(u.item.quality)
  const tip = (
    <>
      <div className={`n t-${q}`}>{u.item.name}</div>
      <div>{u.slot}</div>
      <div className="ws">{signed1(u.dps)} DPS ± {fmt1(u.stdev)}</div>
    </>
  )
  return (
    <span className={`li${u.dps <= 0 ? ' no' : ''}`} {...tipProps(tip)}>
      <Icon icon={u.item.icon} className={`q-${q}`} />
      <span>
        <b className={`t-${q}`}>{u.item.name}</b>
        <br />
        <span className={`d ${u.dps > 0 ? 'pos' : 'neg'}`}>{signed1(u.dps)} DPS</span>
      </span>
    </span>
  )
}
