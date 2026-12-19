import { useEffect, useMemo, useRef, useState } from 'react'
import { api, errorText } from '../api/client'
import type { DropItem, DropsSetup, ItemGain, Metric, SourceCard, SourceNode, UpgradeResult } from '../api/types'
import { fmt, fmt1, quality, signed1 } from '../lib/format'
import { Icon } from '../ui/Icon'
import { useOpenInSite } from '../ui/OpenInSite'
import { Progress } from '../ui/Progress'
import { toast, toastError } from '../ui/Toast'
import { tipProps } from '../ui/Tooltip'
import { fightById, type PaneCtx } from './ctx'
import { FightSelect } from './FightSelect'

// The site's Drops mode on the character's own gear: pick where loot comes from, and each item there is simmed by
// itself in what the character wears now. The results show the next upgrade and the source to farm for it.

const METRIC_NAMES: Record<Metric, string> = { dps: 'DPS', tps: 'TPS', dtps: 'DTPS', tmi: 'TMI' }
const lowerFirst = (m: Metric) => m === 'dtps' || m === 'tmi'
const lead = (gain: number, m: Metric) => (lowerFirst(m) ? -gain : gain)

type Box = 'checked' | 'unchecked' | 'mixed'
const boxOf = (leaves: string[] | null, selected: Set<string>): Box => {
  const n = (leaves ?? []).filter((k) => selected.has(k)).length
  return n === 0 ? 'unchecked' : n === (leaves ?? []).length ? 'checked' : 'mixed'
}

export function UpgradesTab({ ctx }: { ctx: PaneCtx }) {
  const { char, spec, fights } = ctx
  const job = ctx.tools.upgrades
  const [setup, setSetup] = useState<DropsSetup | null>(null)
  const [dialog, setDialog] = useState<'sources' | 'items' | null>(null)
  const [progress, setProgress] = useState(0)
  useEffect(() => {
    setSetup(null)
    api.DropsSetup(char.key, spec.group).then(setSetup, (e) => toastError(errorText(e)))
  }, [char.key, spec.group, char.lastSync])
  // The run reports how far it is through the app's status.
  useEffect(() => {
    if (!job.running) return setProgress(0)
    const t = setInterval(() => api.Status().then((s) => setProgress(s.progress), () => {}), 500)
    return () => clearInterval(t)
  }, [job.running])

  const site = useOpenInSite(char.key, spec.group)
  const metrics = setup?.metrics ?? ['dps']
  const metric: Metric = job.metric && metrics.includes(job.metric) ? job.metric : metrics[0]
  const selected = useMemo(() => new Set(job.sources ?? setup?.defaults ?? []), [job.sources, setup])
  const excluded = useMemo(() => new Set(job.excluded), [job.excluded])
  const listed = useMemo(() => (setup?.items ?? []).filter((i) => (i.sources ?? []).some((k) => selected.has(k))), [setup, selected])
  const toSim = listed.filter((i) => !i.worn && !excluded.has(i.item.id))
  const fight = fightById(fights, job.fightId)
  const result = job.result

  const setSources = (keys: Iterable<string>) => ctx.patch('upgrades', { sources: [...new Set(keys)].sort() })
  const togglePick = (keys: string[], on: boolean) => {
    const next = new Set(selected)
    for (const k of keys) {
      if (on) next.add(k)
      else next.delete(k)
    }
    setSources(next)
  }
  const find = async () => {
    const opts = { sources: [...selected], excluded: job.excluded, metric, combined: job.combined }
    const r = await ctx.run('upgrades', job.fightId, () => api.UpgradeFinder(char.key, spec.group, job.fightId, opts))
    if (r) toast(`Simmed ${fmt(r.checked)} items (${fmt(r.candidates)} gear sets) in ${fmt1(r.seconds)} s.`)
  }

  return (
    <div className="two drops">
      <div className="pane">
        <h2 style={{ marginBottom: 10 }}>Look in</h2>
        {!setup ? (
          <Progress on />
        ) : (
          <>
            <div className="chips">
              {(setup.picks ?? []).map((p) => {
                const box = boxOf(p.keys, selected)
                return (
                  <button key={p.id} type="button" className={`chip${box === 'checked' ? ' on' : box === 'mixed' ? ' part' : ''}`} onClick={() => togglePick(p.keys ?? [], box !== 'checked')}>
                    {p.label}
                  </button>
                )
              })}
            </div>
            <Picked tree={setup.tree ?? []} selected={selected} onRemove={(keys) => togglePick(keys, false)} />
            <div className="pickrow">
              <button className="btn sm" type="button" onClick={() => setDialog('sources')}>All sources…</button>
              <button className="btn sm" type="button" disabled={listed.length === 0} onClick={() => setDialog('items')}>Choose items…</button>
            </div>
            <div className="muted small" style={{ marginTop: 6 }}>
              {fmt(toSim.length)} items to sim{excluded.size > 0 ? ` · ${fmt(listed.filter((i) => excluded.has(i.item.id)).length)} taken out` : ''}
            </div>
          </>
        )}
        <label className="field" style={{ marginTop: 14 }}>
          Fight
          <FightSelect groups={fights} value={job.fightId} onChange={(id) => ctx.patch('upgrades', { fightId: id })} />
        </label>
        {metrics.length > 1 && (
          <label className="field" style={{ marginTop: 10 }}>
            Rank by
            <select className="select" value={metric} onChange={(e) => ctx.patch('upgrades', { metric: e.target.value as Metric })}>
              {metrics.map((m) => <option key={m} value={m}>{METRIC_NAMES[m]}</option>)}
            </select>
          </label>
        )}
        <label className="inst" style={{ marginTop: 8 }} {...tipProps('Also sims each source’s upgrades worn together, such as everything one boss drops for you. It runs after the items and takes a little longer.')}>
          <input type="checkbox" checked={job.combined} onChange={(e) => ctx.patch('upgrades', { combined: e.target.checked })} />
          Calculate combined gain
        </label>
        <button className="btn gold" type="button" style={{ width: '100%', marginTop: 12 }} disabled={job.running || toSim.length === 0} onClick={find}>
          {job.running ? 'Finding upgrades…' : 'Find next upgrade'}
        </button>
        <Progress on={job.running} value={progress} />
      </div>

      <div className="pane">
        <div className="row-h">
          <h2>Your next upgrade</h2>
          <span className="muted small">Each item simmed by itself in your gear{fight ? ` · ${fight.name}` : ''}</span>
        </div>
        {!result ? (
          <div className="muted">Pick where you can get loot and press Find next upgrade.</div>
        ) : (
          <Results result={result} onOpen={(g) => site.open(job.fightId, [{ slot: g.slot, from: null, to: g.item, suffixId: g.suffixId }])} view={job.view} setView={(v) => ctx.patch('upgrades', { view: v })} />
        )}
      </div>

      {dialog === 'sources' && setup && (
        <SourcesDialog tree={setup.tree ?? []} selected={selected} defaults={setup.defaults ?? []} onChange={setSources} onClose={() => setDialog(null)} />
      )}
      {dialog === 'items' && setup && (
        <ItemsDialog items={listed} excluded={excluded} tree={setup.tree ?? []} onChange={(ids) => ctx.patch('upgrades', { excluded: [...ids].sort((a, b) => a - b) })} onClose={() => setDialog(null)} />
      )}
    </div>
  )
}

// One chip per fully ticked category; under a partly ticked one, one per zone or source with something ticked.
function Picked({ tree, selected, onRemove }: { tree: SourceNode[]; selected: Set<string>; onRemove: (keys: string[]) => void }) {
  const chips: { node: SourceNode; part: boolean }[] = []
  for (const cat of tree) {
    const box = boxOf(cat.leaves, selected)
    if (box === 'checked') chips.push({ node: cat, part: false })
    if (box !== 'mixed') continue
    for (const child of cat.children ?? []) {
      const b = boxOf(child.leaves, selected)
      if (b !== 'unchecked') chips.push({ node: child, part: b === 'mixed' })
    }
  }
  if (chips.length === 0) return <div className="muted small" style={{ marginTop: 10 }}>Nothing ticked yet.</div>
  return (
    <div className="picked">
      {chips.map(({ node, part }) => {
        const n = (node.leaves ?? []).filter((k) => selected.has(k)).length
        return (
          <span className="pk" key={node.key}>
            <span className="nm">{node.label}</span>
            {part && <span className="c">{n} of {(node.leaves ?? []).length}</span>}
            <button type="button" aria-label={`Remove ${node.label}`} onClick={() => onRemove(node.leaves ?? [])}>×</button>
          </span>
        )
      })}
    </div>
  )
}

function useDialogKeys(onClose: () => void) {
  const first = useRef<HTMLInputElement>(null)
  useEffect(() => {
    first.current?.focus()
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  }, [onClose])
  return first
}

function SourcesDialog({ tree, selected, defaults, onChange, onClose }: { tree: SourceNode[]; selected: Set<string>; defaults: string[]; onChange: (keys: Iterable<string>) => void; onClose: () => void }) {
  const search = useDialogKeys(onClose)
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState<Set<string>>(() => new Set(tree.filter((c) => boxOf(c.leaves, selected) !== 'unchecked').map((c) => c.key)))
  const q = query.trim().toLowerCase()
  const set = (node: SourceNode, on: boolean) => {
    const next = new Set(selected)
    for (const k of node.leaves ?? []) {
      if (on) next.add(k)
      else next.delete(k)
    }
    onChange(next)
  }
  const matches = (n: SourceNode): boolean => q.length < 2 || n.label.toLowerCase().includes(q) || (n.children ?? []).some(matches)
  const row = (n: SourceNode, depth: number) => {
    const box = boxOf(n.leaves, selected)
    const kids = n.children ?? []
    const expanded = kids.length > 0 && (q.length >= 2 || open.has(n.key))
    return (
      <div key={n.key}>
        <div className={`srow d${depth}`}>
          {kids.length > 0 ? (
            <button type="button" className="tw" aria-label={expanded ? 'Collapse' : 'Expand'} onClick={() => setOpen((o) => { const x = new Set(o); if (x.has(n.key)) x.delete(n.key); else x.add(n.key); return x })}>
              {expanded ? '▾' : '▸'}
            </button>
          ) : (
            <span className="tw" />
          )}
          <label>
            <input type="checkbox" checked={box === 'checked'} ref={(el) => { if (el) el.indeterminate = box === 'mixed' }} onChange={(e) => set(n, e.target.checked)} />
            <span className="nm">{n.label}</span>
            {n.level > 0 && <span className="lv">{n.level}</span>}
          </label>
          <span className="c">{fmt(n.items)} {n.items === 1 ? 'item' : 'items'}</span>
        </div>
        {expanded && kids.filter(matches).map((c) => row(c, depth + 1))}
      </div>
    )
  }
  return (
    <div className="veil" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="dialog wide" role="dialog" aria-modal="true" aria-labelledby="srcT">
        <div className="dlg-h">
          <h1 id="srcT" style={{ fontSize: 20 }}>Where to look</h1>
          <button className="btn" type="button" onClick={onClose}>Done</button>
        </div>
        <input ref={search} className="input" placeholder="Search a boss, zone, profession or faction" value={query} onChange={(e) => setQuery(e.target.value)} />
        <div className="stree">{tree.filter(matches).map((c) => row(c, 0))}</div>
        <div className="dlg-f">
          <button className="btn sm" type="button" onClick={() => onChange(defaults)}>Back to the defaults</button>
          <button className="btn sm" type="button" onClick={() => onChange([])}>Untick all</button>
        </div>
      </div>
    </div>
  )
}

const SLOT_ORDER = ['Head', 'Neck', 'Shoulder', 'Back', 'Chest', 'Wrist', 'Hands', 'Waist', 'Legs', 'Feet', 'Finger', 'Trinket', 'Weapon', 'Main Hand', 'Off Hand', 'Ranged']
const slotRank = (s: string) => {
  const i = SLOT_ORDER.indexOf(s)
  return i < 0 ? SLOT_ORDER.length : i
}

function ItemsDialog({ items, excluded, tree, onChange, onClose }: { items: DropItem[]; excluded: Set<number>; tree: SourceNode[]; onChange: (ids: Set<number>) => void; onClose: () => void }) {
  const search = useDialogKeys(onClose)
  const [query, setQuery] = useState('')
  const [armor, setArmor] = useState('')
  const [minIlvl, setMinIlvl] = useState(0)
  const labels = useMemo(() => {
    const m = new Map<string, { label: string; detail: string }>()
    const walk = (n: SourceNode) => {
      if (!n.children?.length) m.set(n.key, { label: n.label, detail: n.detail })
      n.children?.forEach(walk)
    }
    tree.forEach(walk)
    return m
  }, [tree])
  const armors = [...new Set(items.map((i) => i.armor).filter((a) => a && a !== 'Unknown'))]
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  const shown = items.filter((i) => {
    if (i.worn || (armor && i.armor !== 'Unknown' && i.armor !== armor) || i.ilvl < minIlvl) return false
    // A source's zone or category counts too, so "hyjal" finds every Hyjal Summit drop.
    const text = [i.item.name, ...(i.sources ?? []).flatMap((k) => [labels.get(k)?.label ?? '', labels.get(k)?.detail ?? ''])].join(' ').toLowerCase()
    return words.every((w) => text.includes(w))
  })
  const bySlot = new Map<string, DropItem[]>()
  for (const i of shown) bySlot.set(i.slot, [...(bySlot.get(i.slot) ?? []), i])
  const groups = [...bySlot].sort(([a], [b]) => slotRank(a) - slotRank(b))
  const setMany = (ids: number[], on: boolean) => {
    const next = new Set(excluded)
    for (const id of ids) {
      if (on) next.delete(id)
      else next.add(id)
    }
    onChange(next)
  }
  const ticked = shown.filter((i) => !excluded.has(i.item.id)).length
  return (
    <div className="veil" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="dialog wide" role="dialog" aria-modal="true" aria-labelledby="itT">
        <div className="dlg-h">
          <h1 id="itT" style={{ fontSize: 20 }}>Choose items</h1>
          <button className="btn" type="button" onClick={onClose}>Done</button>
        </div>
        <div className="filters">
          <input ref={search} className="input" placeholder="Search an item or source" value={query} onChange={(e) => setQuery(e.target.value)} />
          {armors.length > 1 && (
            <select className="select" value={armor} onChange={(e) => setArmor(e.target.value)}>
              <option value="">Any armor</option>
              {armors.map((a) => <option key={a} value={a}>{a} only</option>)}
            </select>
          )}
          <label className="ilvl">
            Item level ≥
            <input className="input" type="number" min={0} step={1} value={minIlvl || ''} placeholder="any" onChange={(e) => setMinIlvl(Number(e.target.value) || 0)} />
          </label>
        </div>
        <div className="dlg-f" style={{ justifyContent: 'space-between' }}>
          <span className="muted small">{fmt(ticked)} of {fmt(shown.length)} shown items ticked · worn items are never simmed</span>
          <span style={{ display: 'flex', gap: 6 }}>
            <button className="btn sm" type="button" onClick={() => setMany(shown.map((i) => i.item.id), true)}>Tick shown</button>
            <button className="btn sm" type="button" onClick={() => setMany(shown.map((i) => i.item.id), false)}>Untick shown</button>
          </span>
        </div>
        <div className="ilist">
          {groups.map(([slot, list]) => (
            <div key={slot}>
              <div className="group-h">{slot}</div>
              {list.map((i) => {
                const q = quality(i.item.quality)
                return (
                  <label className="irow" key={i.item.id}>
                    <input type="checkbox" checked={!excluded.has(i.item.id)} onChange={(e) => setMany([i.item.id], e.target.checked)} />
                    <Icon icon={i.item.icon} className={`sm q-${q}`} />
                    <span className="nm">
                      <b className={`t-${q}`}>{i.item.name}</b>
                      {i.suffix && <span className="muted"> · best suffix</span>}
                      <br />
                      <span className="muted small">{(i.sources ?? []).map((k) => { const l = labels.get(k); return l ? `${l.label} · ${l.detail}` : k }).join(', ')}</span>
                    </span>
                    <span className="c">ilvl {i.ilvl}</span>
                  </label>
                )
              })}
            </div>
          ))}
          {groups.length === 0 && <div className="muted">No items match.</div>}
        </div>
      </div>
    </div>
  )
}

function Results({ result, onOpen, view, setView }: { result: UpgradeResult; onOpen: (g: ItemGain) => void; view: 'sources' | 'items'; setView: (v: 'sources' | 'items') => void }) {
  const m = result.metric
  const unit = METRIC_NAMES[m]
  const cards = result.cards ?? []
  const withUpgrades = cards.filter((c) => c.upgrades > 0)
  const [showAll, setShowAll] = useState(false)
  const ff = result.farmFirst
  return (
    <>
      <div className="kv">
        <div>
          <span>Now</span>
          <b>{fmt1(result.current)}</b>
          <span>{unit} ± {fmt1(result.currentMargin)}</span>
        </div>
        <div>
          <span>Best drop</span>
          {result.bestDrop ? (
            <>
              <b className="pos">{signed1(result.bestDrop.gain)}</b>
              <span className="ell">{result.bestDrop.item.name}</span>
            </>
          ) : (
            <><b className="muted">none</b><span>Nothing here beats your gear</span></>
          )}
        </div>
        <div className="wide2">
          <span>Farm first</span>
          {ff ? (
            <>
              <b className="ell">{ff.label}</b>
              <span>{ff.detail} · {ff.upgrades} of {ff.total} {ff.total === 1 ? 'drop is' : 'drops are'} upgrades</span>
            </>
          ) : (
            <><b className="muted">nowhere</b><span>Tick more places and run again</span></>
          )}
        </div>
      </div>
      <div className="row-h" style={{ marginBottom: 6 }}>
        <div className="chips">
          <button type="button" className={`chip${view === 'sources' ? ' on' : ''}`} onClick={() => setView('sources')}>Sources</button>
          <button type="button" className={`chip${view === 'items' ? ' on' : ''}`} onClick={() => setView('items')}>Items</button>
        </div>
        <span className="muted small">{fmt(result.checked)} items · {fmt(result.candidates)} gear sets · {unit}</span>
      </div>
      {view === 'sources' ? (
        <>
          {withUpgrades.length === 0 && <div className="muted" style={{ padding: '10px 0' }}>No upgrades from these places.</div>}
          {(showAll ? cards : withUpgrades).map((c) => <Card key={c.key} c={c} m={m} onOpen={onOpen} />)}
          {cards.length > withUpgrades.length && (
            <button className="btn sm" type="button" style={{ marginTop: 10 }} onClick={() => setShowAll(!showAll)}>
              {showAll ? 'Hide' : 'Show'} {cards.length - withUpgrades.length} {cards.length - withUpgrades.length === 1 ? 'source' : 'sources'} with no upgrade
            </button>
          )}
        </>
      ) : (
        <ItemsView items={result.items ?? []} m={m} onOpen={onOpen} />
      )}
    </>
  )
}

function Card({ c, m, onOpen }: { c: SourceCard; m: Metric; onOpen: (g: ItemGain) => void }) {
  const items = c.items ?? []
  const cb = c.combined
  return (
    <div className="boss">
      <Icon icon={c.icon} className="lg" />
      <div>
        <div className="bn">{c.label}</div>
        <div className="muted small">{c.detail} · {c.upgrades} of {c.total} {c.total === 1 ? 'is an upgrade' : 'are upgrades'}</div>
      </div>
      <div className={`best${c.best ? '' : ' none'}`}>{c.best ? signed1(c.best.gain) : 'none'}</div>
      {cb && (
        <div className="together" {...tipProps(<>
          <div>Worn together: {(cb.items ?? []).map((i) => i.name).join(', ')}</div>
          {(cb.leftOut ?? []).length > 0 && <div className="muted">Left out, they clash with a better one: {(cb.leftOut ?? []).map((i) => i.name).join(', ')}</div>}
          <div className="muted">{cb.proven ? 'Clearly better than now.' : 'Within the margin of now.'}</div>
        </>)}>
          Together <b className={cb.proven ? 'pos' : ''}>{signed1(cb.gain)}</b> <span className="muted">± {fmt1(cb.margin)} ({signed1(cb.pct)}%)</span>
        </div>
      )}
      {items.length > 0 && <div className="loot">{items.map((g, k) => <Loot key={k} g={g} m={m} onOpen={() => onOpen(g)} />)}</div>}
    </div>
  )
}

function gainClass(g: ItemGain, m: Metric) {
  if (g.upgrade) return 'pos'
  return lead(g.gain, m) < 0 && Math.abs(g.gain) > g.margin ? 'neg' : 'tie'
}

function Loot({ g, m, onOpen }: { g: ItemGain; m: Metric; onOpen: () => void }) {
  const q = quality(g.item.quality)
  if (g.worn) {
    return (
      <span className="li no" {...tipProps(<><div className={`n t-${q}`}>{g.item.name}</div><div className="muted">You wear it already.</div></>)}>
        <Icon icon={g.item.icon} className={`q-${q}`} />
        <span><b className={`t-${q}`}>{g.item.name}</b><br /><span className="d muted">worn</span></span>
      </span>
    )
  }
  const tip = (
    <>
      <div className={`n t-${q}`}>{g.item.name}</div>
      <div>{g.slot}</div>
      <div className="ws">{signed1(g.gain)} {METRIC_NAMES[m]} ± {fmt1(g.margin)} ({signed1(g.pct)}%)</div>
      {!g.upgrade && <div className="muted">{lead(g.gain, m) > 0 ? 'Within the margin: not clearly better.' : 'Not an upgrade.'}</div>}
      <div className="muted">Click to open in WoWSims with it on</div>
    </>
  )
  return (
    <span className={`li clickable${g.upgrade ? '' : ' no'}`} {...tipProps(tip)} onClick={onOpen} role="button" tabIndex={0} onKeyDown={(e) => e.key === 'Enter' && onOpen()}>
      <Icon icon={g.item.icon} className={`q-${q}`} />
      <span>
        <b className={`t-${q}`}>{g.item.name}</b>
        <br />
        <span className={`d ${gainClass(g, m)}`}>{signed1(g.gain)} {METRIC_NAMES[m]}</span>
      </span>
    </span>
  )
}

function ItemsView({ items, m, onOpen }: { items: ItemGain[]; m: Metric; onOpen: (g: ItemGain) => void }) {
  const [onlyUpgrades, setOnlyUpgrades] = useState(true)
  const shown = onlyUpgrades ? items.filter((g) => g.upgrade) : items
  const bySlot = new Map<string, ItemGain[]>()
  for (const g of shown) {
    const slot = g.slot.replace(/ \d$/, '')
    bySlot.set(slot, [...(bySlot.get(slot) ?? []), g])
  }
  const groups = [...bySlot].sort(([a], [b]) => slotRank(a) - slotRank(b))
  return (
    <>
      <label className="inst" style={{ marginBottom: 4 }}>
        <input type="checkbox" checked={onlyUpgrades} onChange={(e) => setOnlyUpgrades(e.target.checked)} />
        Upgrades only
      </label>
      {groups.length === 0 && <div className="muted">No upgrades. Untick Upgrades only to see how every item did.</div>}
      {groups.map(([slot, list]) => (
        <div key={slot}>
          <div className="group-h">{slot}</div>
          {list.map((g) => {
            const q = quality(g.item.quality)
            return (
              <div className="irow clickable" key={g.item.id} role="button" tabIndex={0} onClick={() => onOpen(g)} onKeyDown={(e) => e.key === 'Enter' && onOpen(g)} {...tipProps('Click to open in WoWSims with it on')}>
                <Icon icon={g.item.icon} className={`sm q-${q}`} />
                <span className="nm">
                  <b className={`t-${q}`}>{g.item.name}</b>
                  <br />
                  <span className="muted small">{g.slot} · {(g.sources ?? []).join(', ')}</span>
                </span>
                <span className={`c ${gainClass(g, m)}`}>
                  <b>{signed1(g.gain)}</b> <span className="muted">± {fmt1(g.margin)}</span>
                </span>
              </div>
            )
          })}
        </div>
      ))}
    </>
  )
}
