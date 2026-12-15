import { useEffect, useRef, useState } from 'react'
import { api, errorText } from '../api/client'
import type { Status } from '../api/types'
import { clock } from '../lib/format'
import { toastError } from '../ui/Toast'
import { WowDir } from '../ui/WowDir'

const join = (dir: string, rest: string) => (dir ? `${dir.replace(/[\\/]+$/, '')}\\${rest}` : rest)

export function GameLinkDialog({ status, onStatus, onClose }: { status: Status; onStatus: (s: Status) => void; onClose: () => void }) {
  const close = useRef<HTMLButtonElement>(null)
  const [installing, setInstalling] = useState(false)
  useEffect(() => {
    close.current?.focus()
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    addEventListener('keydown', key)
    return () => removeEventListener('keydown', key)
  }, [onClose])

  const install = async () => {
    setInstalling(true)
    try {
      onStatus(await api.InstallAddon())
    } catch (e) {
      toastError(errorText(e))
    } finally {
      setInstalling(false)
    }
  }
  const addonOk = status.addonInstalled && !status.addonOutdated
  const files = status.exportFiles ?? []

  return (
    <div className="veil" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="dialog" role="dialog" aria-modal="true" aria-labelledby="dlgT">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <h1 id="dlgT" style={{ fontSize: 20 }}>Game link</h1>
          <button className="btn" type="button" ref={close} onClick={onClose}>Close</button>
        </div>

        <div className="st">
          <span className={`ok${status.found ? '' : ' warn'}`}>{status.found ? '✓' : '!'}</span>
          <div>
            <b>{status.found ? 'Game folder' : 'Game folder not found'}</b>
            <WowDir status={status} onStatus={onStatus} />
          </div>
        </div>

        <div className="st">
          <span className={`ok${addonOk ? '' : ' warn'}`}>{addonOk ? '✓' : '!'}</span>
          <div>
            <b>{addonOk ? 'WoWSims Link addon installed' : status.addonOutdated ? 'WoWSims Link addon out of date' : 'WoWSims Link addon not installed'}</b>
            <div className="path">{join(status.wowDir, 'Interface\\AddOns\\WoWSimsLink')}</div>
            {!addonOk && (
              <button className="btn gold sm" type="button" onClick={install} disabled={installing || !status.found}>
                {installing ? 'Installing…' : status.addonOutdated ? 'Update addon' : 'Install addon'}
              </button>
            )}
          </div>
        </div>

        <div className="st">
          <span className={`ok${status.lastExport ? '' : ' idle'}`}>{status.lastExport ? '✓' : '…'}</span>
          <div>
            <b>{status.lastExport ? `Last export ${clock(status.lastExport)}${status.lastExportCharacter ? `, ${status.lastExportCharacter}` : ''}` : 'No export yet'}</b>
            <div className="muted small">The game saves when you /reload or log out. The app sims the moment the file changes.</div>
            {files.length ? files.map((f) => <div className="path" key={f}>{f}</div>) : <div className="path">WTF\Account\…\SavedVariables\WoWSimsLink.lua</div>}
          </div>
        </div>

        <div className="st">
          <span className={`ok${status.inboxPending ? '' : ' idle'}`}>{status.inboxPending ? '✓' : '–'}</span>
          <div>
            <b>{status.inboxPending ? 'Results waiting for your next /reload' : 'The game has the latest results'}</b>
            <div className="muted small">Upgrade values on item tooltips, and your Best in Bags set ready to equip.</div>
            <div className="path">{join(status.wowDir, 'Interface\\AddOns\\WoWSimsLink\\Inbox.lua')}</div>
          </div>
        </div>

        <div className="muted small">
          WoWSims Desktop {status.version}{status.simVersion ? ` · sim ${status.simVersion}` : ''}
        </div>
      </div>
    </div>
  )
}
