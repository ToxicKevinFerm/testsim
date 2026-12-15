import { useEffect, useState } from 'react'

let push: ((text: string, error?: boolean) => void) | null = null
export const toast = (text: string) => push?.(text)
export const toastError = (text: string) => push?.(text, true)

export function Toast() {
  const [msg, setMsg] = useState<{ text: string; error: boolean; n: number } | null>(null)
  const [show, setShow] = useState(false)
  useEffect(() => {
    push = (text, error = false) => {
      setMsg((m) => ({ text, error, n: (m?.n ?? 0) + 1 }))
      setShow(true)
    }
    return () => {
      push = null
    }
  }, [])
  useEffect(() => {
    if (!msg) return
    const t = setTimeout(() => setShow(false), msg.error ? 6000 : 3600)
    return () => clearTimeout(t)
  }, [msg])
  return (
    <div className={`toast${show ? ' show' : ''}${msg?.error ? ' err' : ''}`} role="status" aria-live="polite">
      {msg?.text}
    </div>
  )
}
