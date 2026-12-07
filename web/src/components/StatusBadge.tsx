import type { BuildStatus } from '../api'

export function StatusBadge({ status }: { status: BuildStatus | undefined }) {
  const value = status ?? 'none'
  const label = status ?? 'no builds'
  return (
    <span className={`badge status-${value}`}>
      <i className={`dot status-${value}`} />
      {label}
    </span>
  )
}
