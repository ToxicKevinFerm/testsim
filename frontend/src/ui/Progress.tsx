// The thin gold bar under a sim button: filled to value (0..1) for a sim that reports how far it is, else running
// indeterminate.
export function Progress({ on, value, style }: { on: boolean; value?: number; style?: React.CSSProperties }) {
  if (!on) return null
  if (value && value > 0) {
    return (
      <div className="progress" style={style} role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(value * 100)}>
        <i style={{ width: `${Math.min(100, value * 100)}%` }} />
      </div>
    )
  }
  return (
    <div className="progress run" style={style}>
      <i />
    </div>
  )
}
