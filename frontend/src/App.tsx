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
        <CharacterScreen key={route.key} charKey={route.key} tab={route.tab} stamp={stamp} onStatus={setStatus} />
      )}
      {linkOpen && status && <GameLinkDialog status={status} onStatus={setStatus} onClose={() => setLinkOpen(false)} />}
      <Tooltip />
      <Toast />
    </div>
  )
}

// Asks for a newer release at start and then every hour; shows a button to its page when there is one.
function UpdateButton() {
  const [u, setU] = useState<Update | null>(null)
  useEffect(() => {
    const check = () => api.CheckUpdate().then(setU, () => {})
    check()
    const t = setInterval(check, 3600_000)
    return () => clearInterval(t)
  }, [])
  if (!u?.available) return null
  return (
    <button className="update" type="button" onClick={() => openURL(u.url)} title={u.notes || undefined}>
      Update to {u.latest}
    </button>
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
