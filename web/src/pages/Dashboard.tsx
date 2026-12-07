import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api, describeRunError, type Product, type RunNotice } from '../lib/api'
import { Graph } from '../components/Graph'
import { EmptyGraphObject } from '../components/Marks'
import { StatusBadge } from '../components/StatusBadge'
import { Weather } from '../components/Weather'
import { formatDuration, formatPercent } from '../lib/format'
import { figuresFor, productSummary } from '../lib/products'
import { useLiveGraph } from '../hooks/useLiveGraph'
import { useStats } from '../hooks/useStats'

export function Dashboard() {
  const [params, setParams] = useSearchParams()
  const productId = params.get('product') ?? ''
  const { graph, error, reload } = useLiveGraph(productId)
  const [products, setProducts] = useState<Product[]>([])
  const [actionNotice, setActionNotice] = useState<RunNotice | null>(null)
  const stats = useStats()
  const figures = stats ? figuresFor(stats, productId) : null
  const summary = stats && productId ? productSummary(stats, productId) : undefined

  useEffect(() => {
    let active = true
    api.products().then(
      (list) => active && setProducts(list),
      () => active && setProducts([]),
    )
    return () => {
      active = false
    }
  }, [])

  const run = async (id: string) => {
    setActionNotice(null)
    try {
      await api.trigger(id)
      await reload()
    } catch (e) {
      setActionNotice(describeRunError(e))
    }
  }

  const changeProduct = (value: string) => {
    setParams(value ? { product: value } : {})
  }

  return (
    <div className="page frame">
      <div className="page-head">
        <h1>Projects</h1>
        <div className="toolbar">
          <label className="inline-field">
            <span>Product</span>
            <select value={productId} onChange={(e) => changeProduct(e.target.value)}>
              <option value="">All products</option>
              {products.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </label>
          {summary && <StatusBadge status={summary.status} />}
        </div>
      </div>

      {error && <div className="alert error">{error}</div>}
      {actionNotice && <div className={`alert ${actionNotice.kind}`}>{actionNotice.text}</div>}

      {figures && (
        <div className="metrics">
          <div className="metric">
            <span className="metric-label">Succeeded builds</span>
            <span className="metric-value">{figures.success}</span>
          </div>
          <div className="metric">
            <span className="metric-label">Failed builds</span>
            <span className="metric-value">{figures.failed}</span>
          </div>
          <div className="metric">
            <span className="metric-label">Success rate</span>
            <span className="metric-value">{formatPercent(figures.rate)}</span>
          </div>
          <div className="metric">
            <span className="metric-label">Mean duration</span>
            <span className="metric-value">
              {figures.success + figures.failed === 0 ? '-' : formatDuration(figures.meanDurationMs)}
            </span>
          </div>
        </div>
      )}

      {stats && !productId && stats.products.length > 0 && (
        <ul className="product-summary" aria-label="Product status">
          {stats.products.map((p) => (
            <li key={p.id}>
              <button type="button" className="product-summary-item" onClick={() => changeProduct(p.id)}>
                <span>{p.name}</span>
                <StatusBadge status={p.status} />
              </button>
            </li>
          ))}
        </ul>
      )}

      {!graph && !error && <p className="loading">Loading projects...</p>}

      {graph && graph.nodes.length === 0 && (
        <div className="empty">
          <EmptyGraphObject />
          <h2>No projects yet</h2>
          <p>Add a Git repository and Flocci will build it and draw its dependencies.</p>
          <Link className="button primary" to="/projects/new">
            Add a project
          </Link>
        </div>
      )}

      {graph && graph.nodes.length > 0 && (
        <>
          <Graph graph={graph} />
          <div className="legend">
            <span className="legend-item"><i className="dot status-success" />success</span>
            <span className="legend-item"><i className="dot status-failed" />failed</span>
            <span className="legend-item"><i className="dot status-running" />running</span>
            <span className="legend-item"><i className="dot status-queued" />queued</span>
            <span className="legend-item"><i className="dot status-skipped" />skipped</span>
            <span className="legend-hint">Arrows point from a dependency to the project that needs it.</span>
          </div>
          <div className="table-scroll">
            <table className="table">
              <thead>
                <tr>
                  <th>Project</th>
                  <th>Status</th>
                  <th className="center">Weather</th>
                  <th className="center">Success rate</th>
                  <th aria-label="Actions" />
                </tr>
              </thead>
              <tbody>
                {graph.nodes.map((p) => (
                  <tr key={p.id}>
                    <td>
                      <Link to={`/projects/${p.id}`}>{p.name}</Link>
                    </td>
                    <td>
                      <StatusBadge status={p.status} />
                    </td>
                    <td className="center">
                      <Weather value={p.weather} />
                    </td>
                    <td className="center num">{formatPercent(p.successRate)}</td>
                    <td className="actions">
                      <button type="button" className="button compact" onClick={() => void run(p.id)}>
                        Run
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  )
}
