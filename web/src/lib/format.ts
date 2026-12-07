export function formatDuration(ms: number): string {
  if (ms < 1000) {
    return `${ms} ms`
  }
  const seconds = Math.round(ms / 1000)
  if (seconds < 60) {
    return `${seconds} s`
  }
  const minutes = Math.floor(seconds / 60)
  return `${minutes} min ${seconds % 60} s`
}

export function formatPercent(rate: number): string {
  return `${Math.round(rate * 100)}%`
}

export function formatTime(iso: string | undefined): string {
  if (!iso) {
    return '-'
  }
  return new Date(iso).toLocaleString()
}

export function buildDurationMs(startedAt?: string, finishedAt?: string): number | null {
  if (!startedAt || !finishedAt) {
    return null
  }
  return new Date(finishedAt).getTime() - new Date(startedAt).getTime()
}
