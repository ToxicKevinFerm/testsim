import type { Fight, FightGroup, RunInfo } from '../api/types'
import { ago, mmss, practiceFirst, targetsText } from '../lib/format'
import { fightById, type PaneCtx } from './ctx'

export function FightSelect({ groups, value, onChange }: { groups: FightGroup[]; value: string; onChange: (id: string) => void }) {
  return (
    <select className="select" value={value} onChange={(e) => onChange(e.target.value)}>
      {practiceFirst(groups).map((g) => (
        <optgroup key={g.name} label={g.name}>
          {(g.fights ?? []).map((f) => (
            <option key={f.id} value={f.id}>{f.name} · {mmss(f.duration)}</option>
          ))}
        </optgroup>
      ))}
    </select>
  )
}

// The one fight every tool sims, under the tabs.
export function FightBar({ ctx }: { ctx: PaneCtx }) {
  const f = fightById(ctx.fights, ctx.fight)
  return (
    <div className="fightbar">
      <span className="lbl">Fight</span>
      <FightSelect groups={ctx.fights} value={ctx.fight} onChange={ctx.setFight} />
      {f && <FightInfo f={f} />}
    </div>
  )
}

export function FightInfo({ f }: { f: Fight }) {
  return (
    <div className="fightinfo">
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

const STALE: Record<RunInfo['stale'], string> = {
  '': '',
  gear: 'Your gear changed since',
  bags: 'Your bags or bank changed since',
  talents: 'Your talents or playstyle changed since',
  fight: 'You picked another fight since',
}

// When a result was simmed and on what, and whether the character has changed since.
export function RunNote({ ctx, run, running, onRun }: { ctx: PaneCtx; run: RunInfo | null; running: boolean; onRun: () => void }) {
  if (!run) return null
  const f = fightById(ctx.fights, run.fight)
  return (
    <div className={`runnote${run.stale ? ' stale' : ''}`}>
      <span>
        {run.auto ? 'Simmed on its own after your last export' : 'Simmed'} {ago(run.at)}
        {f ? ` · ${f.name}` : ''}
      </span>
      {run.stale && (
        <>
          <b>{STALE[run.stale]}</b>
          <button className="btn sm" type="button" onClick={onRun} disabled={running}>{running ? 'Running…' : 'Run again'}</button>
        </>
      )}
    </div>
  )
}
