import { useState } from 'react'
import { api, errorText, openURL } from '../api/client'
import type { Swap } from '../api/types'
import { toastError } from './Toast'

// Opens wowsims.com with exactly what the app sims: the character's gear (with the swaps made), talents, race,
// professions, rotation, buffs, consumables and the fight.
export function useOpenInSite(charKey: string, group: number) {
  const [opening, setOpening] = useState(false)
  const open = (fightId: string, swaps: Swap[] = []) => {
    setOpening(true)
    api.SimLink(charKey, group, fightId, swaps).then(openURL, (e) => toastError(errorText(e))).finally(() => setOpening(false))
  }
  return { open, opening }
}

export function OpenInSite({ charKey, group, fightId, swaps, compact }: { charKey: string; group: number; fightId: string; swaps?: Swap[]; compact?: boolean }) {
  const { open, opening } = useOpenInSite(charKey, group)
  if (compact) {
    return (
      <button className="sitelink" type="button" title="Open this in WoWSims" onClick={() => open(fightId, swaps)} disabled={opening}>
        ↗
      </button>
    )
  }
  return (
    <button className="btn" type="button" onClick={() => open(fightId, swaps)} disabled={opening || !fightId}>
      {opening ? 'Opening…' : 'Open in WoWSims ↗'}
    </button>
  )
}
