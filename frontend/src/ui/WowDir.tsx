import { useState } from 'react'
import { api, errorText } from '../api/client'
import type { Status } from '../api/types'
import { toast, toastError } from './Toast'

// The _forever_ folder the app reads, with a text field to change it.
export function WowDir({ status, onStatus }: { status: Status; onStatus: (s: Status) => void }) {
  const [editing, setEditing] = useState(false)
  const [path, setPath] = useState(status.wowDir)
  const [saving, setSaving] = useState(false)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const s = await api.SetWowDir(path.trim())
      onStatus(s)
      setEditing(false)
      if (!s.found) toast('No WTF folder there. Pick the _forever_ folder inside World of Warcraft.')
    } catch (err) {
      toastError(errorText(err))
    } finally {
      setSaving(false)
    }
  }
  if (!editing) {
    return (
      <div>
        <div className="path">{status.wowDir || 'No game folder set'}</div>
        {!status.found && <div className="small" style={{ color: 'var(--amber)' }}>No WTF folder here.</div>}
        <button className="btn sm" type="button" style={{ marginTop: 8 }} onClick={() => { setPath(status.wowDir); setEditing(true) }}>
          Change folder
        </button>
      </div>
    )
  }
  return (
    <form className="dirform" onSubmit={save}>
      <input className="input mono" value={path} autoFocus spellCheck={false} onChange={(e) => setPath(e.target.value)}
        placeholder="C:\Program Files (x86)\World of Warcraft\_forever_" aria-label="Game folder" />
      <button className="btn sm gold" type="submit" disabled={saving || !path.trim()}>Save</button>
      <button className="btn sm" type="button" onClick={() => setEditing(false)}>Cancel</button>
    </form>
  )
}
