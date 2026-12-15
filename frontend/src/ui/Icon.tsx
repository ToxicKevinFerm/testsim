import { useState, type ReactNode } from 'react'

export const iconUrl = (icon: string) => `https://wow.zamimg.com/images/wow/icons/large/${icon}.jpg`

// A game icon in a framed square. An empty name, or one that fails to load, leaves the neutral square.
export function Icon({ icon, className = '', children }: { icon: string | undefined; className?: string; children?: ReactNode }) {
  const [failed, setFailed] = useState<string | null>(null)
  const show = !!icon && failed !== icon
  return (
    <span className={`ic ${className}${show ? '' : ' none'}`}>
      {show && <img src={iconUrl(icon)} alt="" loading="lazy" onError={() => setFailed(icon)} />}
      {children}
    </span>
  )
}

// A bare <img> icon (tabs, buttons), with the same fallback.
export function IconImg({ icon, src }: { icon?: string; src?: string }) {
  const [failed, setFailed] = useState(false)
  const url = src ?? (icon ? iconUrl(icon) : '')
  if (!url || failed) return <span className="img-none" />
  return <img src={url} alt="" onError={() => setFailed(true)} />
}
