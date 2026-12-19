import { useEffect, useState } from 'react'
import { api, errorText, openURL } from './api/client'
import type { Status, Update } from './api/types'
import { ago } from './lib/format'
import appIcon from './assets/icons/inv_weapon_bow_03.jpg'
import { Toast, toastError } from './ui/Toast'
import { Tooltip, hideTip } from './ui/Tooltip'
import { Characters } from './screens/Characters'
import { CharacterScreen } from './screens/CharacterScreen'
import { parseHash } from './lib/route'
import { GameLinkDialog } from './screens/GameLinkDialog'

function useStatus() {
  const [status, setStatus] = useState<Status | null>(null)
  useEffect(() => {
    let alive = true
    let failed = false
    const poll = () =>
      api.Status().then(
        (s) => {
          failed = false
          if (alive) setStatus(s)
        },
        (e) => {
          if (!failed) toastError(errorText(e))
          failed = true
        },
      )
    poll()
    const t = setInterval(poll, 2000)
    return () => {
      alive = false
      clearInterval(t)
    }
  }, [])
  return [status, setStatus] as const
}

export function App() {
  const [route, setRoute] = useState(parseHash)
  const [status, setStatus] = useStatus()
  const [linkOpen, setLinkOpen] = useState(false)

  useEffect(() => {
    const on = () => {
      setRoute(parseHash())
      hideTip()
    }
    addEventListener('hashchange', on)
    return () => removeEventListener('hashchange', on)
  }, [])

  // A new export (a /reload in game) refetches whatever is open.
  const stamp = status?.lastExport ?? 0

  return (
    <div className="window">
      <div className="titlebar">
        <img src={appIcon} alt="" />
        <span className="t">WoWSims</span>
        <UpdateButton />
        <SyncButton status={status} onClick={() => setLinkOpen(true)} />
      </div>
      {route.screen === 'list' ? (
        <Characters stamp={stamp} status={status} onStatus={setStatus} />
      ) : (
        <CharacterScreen key={route.key} charKey={route.key} tab={route.tab} stamp={stamp} savedAt={status?.savedAt ?? 0} onStatus={setStatus} />
      )}
      {linkOpen && status && <GameLinkDialog status={status} onStatus={setStatus} onClose={() => setLinkOpen(false)} />}
      <Tooltip />
      <Toast />
    </div>
  )
}

// The newest release: checked at start and every few minutes while it downloads. A copy that can update itself
// downloads it in the background, then asks once to restart into it; the title bar keeps a button for later.
// One that cannot (it lives where it cannot write) sends the player to the release page.
function UpdateButton() {
  const [u, setU] = useState<Update | null>(null)
  const [asked, setAsked] = useState(false)
  const [installing, setInstalling] = useState(false)
  useEffect(() => {
    let alive = true
    const check = () => api.CheckUpdate().then((x) => alive && setU(x), () => {})
    check()
    const t = setInterval(check, 5000)
    return () => {
      alive = false
      clearInterval(t)
    }
  }, [])
  if (!u?.available) return null
  const install = () => {
    setInstalling(true)
    api.InstallUpdate().catch((e) => {
      setInstalling(false)
      toastError(errorText(e))
    })
  }
  if (!u.installable) {
    return <button className="update" type="button" onClick={() => openURL(u.url)} title={u.notes || undefined}>Get {u.latest}</button>
  }
  if (!u.ready) {
    return (
      <span className="update pending" title={u.error || undefined}>
        {u.error ? `Update ${u.latest} failed, retrying` : `Downloading ${u.latest} · ${Math.round(u.progress * 100)}%`}
      </span>
    )
  }
  return (
    <>
      <button className="update" type="button" onClick={install} disabled={installing}>
        {installing ? 'Restarting…' : `Restart to update to ${u.latest}`}
      </button>
      {!asked && (
        <div className="veil" onClick={(e) => e.target === e.currentTarget && setAsked(true)}>
          <div className="dialog" role="dialog" aria-modal="true" aria-labelledby="updT">
            <h1 id="updT" style={{ fontSize: 20 }}>WoWSims {u.latest} is ready</h1>
            <div className="muted small">You run {u.current}. The new version is downloaded and checked; the app restarts into it.</div>
            {u.notes && <pre className="notes">{u.notes}</pre>}
            <div style={{ display: 'flex', gap: 8, justifyContent: 'flex-end' }}>
              <button className="btn" type="button" onClick={() => setAsked(true)}>Later</button>
              <button className="btn gold" type="button" onClick={install} disabled={installing}>{installing ? 'Restarting…' : 'Restart and update'}</button>
            </div>
          </div>
        </div>
      )}
    </>
  )
}

function SyncButton({ status, onClick }: { status: Status | null; onClick: () => void }) {
  let dot = 'warn'
  let text = 'Connecting…'
  if (status) {
    if (status.busy) {
      dot = 'busy'
      text = status.busy
    } else if (!status.found) text = 'Game folder not found'
    else if (!status.addonInstalled) text = 'Addon not installed'
    else if (!status.lastExport) text = 'Waiting for the first /reload'
    else {
      dot = status.addonOutdated ? 'warn' : ''
      text = `Synced ${ago(status.lastExport)}`
    }
  }
  return (
    <button className="sync" type="button" onClick={onClick} title="Game link">
      <span className={`dot ${dot}`} />
      {text}
    </button>
  )
}
