// The thin gold bar under a sim button. Sims report no progress, so it runs indeterminate.
export function Progress({ on, style }: { on: boolean; style?: React.CSSProperties }) {
  if (!on) return null
  return (
    <div className="progress run" style={style}>
      <i />
    </div>
  )
}
