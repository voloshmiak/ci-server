import type { BuildStatus, LogChunk } from './api'

export interface BuildEvent {
  buildId: string
  projectId: string
  status: BuildStatus
}

function watchConnection(source: EventSource, onReset: () => void) {
  let dropped = false
  source.addEventListener('error', () => {
    dropped = true
  })
  source.addEventListener('open', () => {
    if (dropped) {
      dropped = false
      onReset()
    }
  })
}

export function subscribeBuilds(
  onBuild: (event: BuildEvent) => void,
  onReset: () => void,
): () => void {
  const source = new EventSource('/api/events')
  source.addEventListener('build', (e) => {
    onBuild(JSON.parse((e as MessageEvent<string>).data) as BuildEvent)
  })
  source.addEventListener('reset', () => onReset())
  watchConnection(source, onReset)
  return () => source.close()
}

export function subscribeLog(
  buildId: string,
  onChunk: (chunk: LogChunk) => void,
): () => void {
  const source = new EventSource(`/api/builds/${buildId}/logs/stream`)
  source.addEventListener('log', (e) => {
    onChunk(JSON.parse((e as MessageEvent<string>).data) as LogChunk)
  })
  return () => source.close()
}
