import type { FightGroup } from '../api/types'
import { mmss, practiceFirst } from '../lib/format'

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
