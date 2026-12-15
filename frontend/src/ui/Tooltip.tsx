import { useEffect, useRef, useState, type ReactNode } from 'react'

// One game-style tooltip that follows the mouse. Elements get handlers from tipProps(content).
type Listener = (content: ReactNode | null) => void
let listener: Listener | null = null
let pos = { x: 0, y: 0 }
let el: HTMLDivElement | null = null

function place() {
  if (!el) return
  const w = el.offsetWidth || 280
  const h = el.offsetHeight || 80
  const x = Math.min(pos.x + 16, innerWidth - w - 8)
  const y = pos.y + 16 + h > innerHeight - 8 ? pos.y - h - 12 : pos.y + 16
  el.style.left = `${Math.max(8, x)}px`
  el.style.top = `${Math.max(8, y)}px`
}

export function tipProps(content: ReactNode) {
  return {
    onMouseEnter: (e: React.MouseEvent) => {
      pos = { x: e.clientX, y: e.clientY }
      listener?.(content)
    },
    onMouseMove: (e: React.MouseEvent) => {
      pos = { x: e.clientX, y: e.clientY }
      place()
    },
    onMouseLeave: () => listener?.(null),
  }
}

export const hideTip = () => listener?.(null)

export function Tooltip() {
  const [content, setContent] = useState<ReactNode | null>(null)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    listener = setContent
    return () => {
      listener = null
    }
  }, [])
  useEffect(() => {
    el = ref.current
    place()
  })
  if (content == null) return null
  return (
    <div className="tt" ref={ref}>
      {content}
    </div>
  )
}
