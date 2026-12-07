import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, describeRunError, type Graph, type ProjectDetail, type RunNotice } from '../lib/api'
import { StatusBadge } from '../components/StatusBadge'
import { Weather } from '../components/Weather'
import { buildDurationMs, formatDuration, formatPercent, formatTime } from '../lib/format'
import { subscribeBuilds } from '../lib/events'
import './Project.css'

export function Project() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const [project, setProject] = useState<ProjectDetail | null>(null)
  const [graph, setGraph] = useState<Graph | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [selected, setSelected] = useState<string[] | null>(null)
  const [depsMessage, setDepsMessage] = useState<{ kind: 'error' | 'ok'; text: string } | null>(null)
  const [actionNotice, setActionNotice] = useState<RunNotice | null>(null)

  const reload = useCallback(async () => {
    try {
      const [detail, g] = await Promise.all([api.project(id), api.graph()])
      setProject(detail)
      setGraph(g)
      setLoadError(null)
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : 'Failed to load the project')
    }
  }, [id])

  useEffect(() => {
    void reload()
    return subscribeBuilds(
      (event) => {
        if (event.projectId === id) {
          void reload()
        }
      },
      () => void reload(),
    )
  }, [id, reload])

  const currentDeps = project?.dependsOn ?? []
  const deps = selected ?? currentDeps

  const toggle = (depId: string) => {
    setDepsMessage(null)
    setSelected(deps.includes(depId) ? deps.filter((d) => d !== depId) : [...deps, depId])
  }

  const saveDeps = async () => {
    setDepsMessage(null)
    try {
      await api.setDependencies(id, deps)
      setSelected(null)
      setDepsMessage({ kind: 'ok', text: 'Dependencies saved' })
      await reload()
    } catch (e) {
      setDepsMessage({ kind: 'error', text: e instanceof Error ? e.message : 'Failed to save' })
    }
  }

  const run = async () => {
    setActionNotice(null)
    try {
      await api.trigger(id)
      await reload()
    } catch (e) {
      setActionNotice(describeRunError(e))
    }
  }

  const remove = async () => {
    if (!window.confirm(`Delete project ${project?.name}?`)) {
      return
    }
    setActionNotice(null)
    try {
      await api.deleteProject(id)
      navigate('/')
    } catch (e) {
      setActionNotice({ kind: 'error', text: e instanceof Error ? e.message : 'Failed to delete the project' })
    }
  }

  if (loadError && !project) {
    return (
      <div className="page frame">
        <div className="alert error">{loadError}</div>
        <Link to="/">Back to projects</Link>
      </div>
    )
  }
  if (!project || !graph) {
    return (
      <div className="page frame">
        <p className="loading">Loading project...</p>
      </div>
    )
  }

  const others = graph.nodes.filter((n) => n.id !== project.id)
  const finishedCount = project.successCount + project.failedCount
  const dirty = selected !== null && selected.slice().sort().join() !== currentDeps.slice().sort().join()

  return (
    <div className="page frame">
      <div className="breadcrumbs">
        <Link to="/">Projects</Link>
      </div>
      <div className="page-head">
        <div>
          <h1>{project.name}</h1>
          <p className="lead mono">
            {project.repoUrl} @ {project.branch}
          </p>
        </div>
        <div className="toolbar">
          <button type="button" className="button primary" onClick={() => void run()}>
            Run now
          </button>
          <button type="button" className="button danger" onClick={() => void remove()}>
            Delete
          </button>
        </div>
      </div>

      {actionNotice && <div className={`alert ${actionNotice.kind}`}>{actionNotice.text}</div>}
      {project.lastPollError && (
        <div className="alert warn">Polling the repository failed: {project.lastPollError}</div>
      )}

      <div className="metrics">
        <div className="metric">
          <span className="metric-label">Status</span>
          <span className="metric-value">
            <StatusBadge status={project.status} />
          </span>
        </div>
        <div className="metric">
          <span className="metric-label">Weather</span>
          <span className="metric-value">
            <Weather value={project.weather} />
          </span>
        </div>
        <div className="metric">
          <span className="metric-label">Success rate</span>
          <span className="metric-value">{formatPercent(project.successRate)}</span>
        </div>
        <div className="metric">
          <span className="metric-label">Succeeded / failed</span>
          <span className="metric-value">
            {project.successCount}
            <span className="metric-unit">/</span>
            {project.failedCount}
          </span>
        </div>
        <div className="metric">
          <span className="metric-label">Mean duration</span>
          <span className="metric-value">
            {finishedCount === 0 ? '-' : formatDuration(project.meanDurationMs)}
          </span>
        </div>
      </div>

      <section className="panel deps">
        <div className="section-head">
          <h2>Depends on</h2>
          <button type="button" className="button compact" disabled={!dirty} onClick={() => void saveDeps()}>
            Save dependencies
          </button>
        </div>
        {others.length === 0 ? (
          <p className="muted">There are no other projects to depend on.</p>
        ) : (
          <div className="checks">
            {others.map((o) => (
              <label key={o.id} className="check">
                <input type="checkbox" checked={deps.includes(o.id)} onChange={() => toggle(o.id)} />
                {o.name}
              </label>
            ))}
          </div>
        )}
        {depsMessage && <div className={`alert ${depsMessage.kind}`}>{depsMessage.text}</div>}
      </section>

      <section>
        <h2>Build history</h2>
        {project.builds.length === 0 ? (
          <p className="muted">No builds yet. Select Run now to start the first one.</p>
        ) : (
          <div className="table-scroll">
            <table className="table">
              <thead>
                <tr>
                  <th>Build</th>
                  <th>Status</th>
                  <th>Commit</th>
                  <th>Reason</th>
                  <th>Started</th>
                  <th>Duration</th>
                </tr>
              </thead>
              <tbody>
                {project.builds.map((b) => {
                  const duration = buildDurationMs(b.startedAt, b.finishedAt)
                  return (
                    <tr key={b.id}>
                      <td>
                        <Link to={`/builds/${b.id}`}>{b.id.slice(-8)}</Link>
                      </td>
                      <td>
                        <StatusBadge status={b.status} />
                      </td>
                      <td className="mono">{b.commit.slice(0, 8)}</td>
                      <td>{b.reason}</td>
                      <td>{formatTime(b.startedAt ?? b.queuedAt)}</td>
                      <td className="num">{duration === null ? '-' : formatDuration(duration)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  )
}
