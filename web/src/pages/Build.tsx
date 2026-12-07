import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api, type Build as BuildData, type LogChunk } from '../lib/api'
import { StatusBadge } from '../components/StatusBadge'
import { formatDuration, formatTime } from '../lib/format'
import { subscribeBuilds, subscribeLog } from '../lib/events'
import './Build.css'

const bottomTolerance = 24
const logFlushMs = 250
const stepRefreshMs = 2000

export function Build() {
  const { id = '' } = useParams()
  const [build, setBuild] = useState<BuildData | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [logText, setLogText] = useState('')
  const logBuffer = useRef({ text: '', lastSeq: -1 })
  const [follow, setFollow] = useState(true)
  const logRef = useRef<HTMLPreElement>(null)
  const followRef = useRef(true)

  const reload = useCallback(async () => {
    try {
      setBuild(await api.build(id))
      setError(null)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load the build')
    }
  }, [id])

  const active = build?.status === 'running' || build?.status === 'queued'

  useEffect(() => {
    void reload()
    const stopBuilds = subscribeBuilds(
      (event) => {
        if (event.buildId === id) {
          void reload()
        }
      },
      () => void reload(),
    )
    const flush = setInterval(() => {
      setLogText((current) => (current === logBuffer.current.text ? current : logBuffer.current.text))
    }, logFlushMs)
    const stopLog = subscribeLog(id, (chunk: LogChunk) => {
      if (chunk.seq > logBuffer.current.lastSeq) {
        logBuffer.current.lastSeq = chunk.seq
        logBuffer.current.text += chunk.text
      }
    })
    return () => {
      stopBuilds()
      stopLog()
      clearInterval(flush)
    }
  }, [id, reload])

  useEffect(() => {
    if (!active) {
      return
    }
    const timer = setInterval(() => void reload(), stepRefreshMs)
    return () => clearInterval(timer)
  }, [active, reload])

  useEffect(() => {
    const el = logRef.current
    if (el && followRef.current) {
      el.scrollTop = el.scrollHeight
    }
  }, [logText])

  const onScroll = () => {
    const el = logRef.current
    if (!el) {
      return
    }
    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight <= bottomTolerance
    followRef.current = atBottom
    setFollow(atBottom)
  }

  const resumeFollow = () => {
    const el = logRef.current
    followRef.current = true
    setFollow(true)
    if (el) {
      el.scrollTop = el.scrollHeight
    }
  }

  if (error && !build) {
    return (
      <div className="page frame">
        <div className="alert error">{error}</div>
        <Link to="/">Back to projects</Link>
      </div>
    )
  }
  if (!build) {
    return (
      <div className="page frame">
        <p className="loading">Loading build...</p>
      </div>
    )
  }

  return (
    <div className="page frame">
      <div className="breadcrumbs">
        <Link to="/">Projects</Link>
        <span>/</span>
        <Link to={`/projects/${build.projectId}`}>{build.projectName}</Link>
      </div>
      {error && <div className="alert error">{error}</div>}
      <div className="page-head">
        <div>
          <h1>
            {build.projectName} <span className="muted mono">#{build.id.slice(-8)}</span>
          </h1>
          <p className="lead">
            {build.reason && `${build.reason}. `}Commit <span className="mono">{build.commit.slice(0, 8)}</span>, cause{' '}
            {build.cause}, queued {formatTime(build.queuedAt)}.
          </p>
        </div>
        <StatusBadge status={build.status} />
      </div>

      <section>
        <h2>Steps</h2>
        {build.steps.length === 0 ? (
          <p className="muted">No steps reported yet.</p>
        ) : (
          <ol className="steps">
            {build.steps.map((s) => (
              <li key={s.name} className="step">
                <span className="step-name">{s.name}</span>
                <span className="step-time">{s.status === 'running' ? 'running' : formatDuration(s.durationMs)}</span>
                <StatusBadge status={s.status} />
              </li>
            ))}
          </ol>
        )}
      </section>

      <section>
        <h2>Log</h2>
        <div className="code-panel">
          <div className="code-bar">
            <span>build-{build.id.slice(-8)}.log</span>
            {!follow && (
              <button type="button" className="button compact" onClick={resumeFollow}>
                Follow log
              </button>
            )}
          </div>
          <pre className={logText === '' ? 'log empty-log' : 'log'} ref={logRef} onScroll={onScroll}>
            {logText === '' ? 'No output yet.' : logText}
          </pre>
        </div>
      </section>
    </div>
  )
}
