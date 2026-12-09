import { describe, expect, it } from 'vitest'
import { layoutGraph } from './graph-layout'

const diamondNodes = ['app', 'web', 'api', 'core'].map((id) => ({ id }))
const diamondEdges = [
  { from: 'core', to: 'api' },
  { from: 'core', to: 'web' },
  { from: 'api', to: 'app' },
  { from: 'web', to: 'app' },
]

function byId(result: { id: string; x: number; y: number }[]) {
  return Object.fromEntries(result.map((p) => [p.id, p]))
}

describe('layoutGraph', () => {
  it('places a diamond in layers by dependency depth', () => {
    const p = byId(layoutGraph(diamondNodes, diamondEdges))
    expect(p.core.x).toBeLessThan(p.api.x)
    expect(p.api.x).toBe(p.web.x)
    expect(p.api.x).toBeLessThan(p.app.x)
  })

  it('gives nodes of one layer different y', () => {
    const p = byId(layoutGraph(diamondNodes, diamondEdges))
    expect(p.api.y).not.toBe(p.web.y)
  })

  it('returns one position per node', () => {
    expect(layoutGraph(diamondNodes, diamondEdges)).toHaveLength(4)
  })

  it('puts isolated nodes in the first layer', () => {
    const p = byId(layoutGraph([{ id: 'a' }, { id: 'b' }], []))
    expect(p.a.x).toBe(p.b.x)
    expect(p.a.y).not.toBe(p.b.y)
  })

  it('ignores edges that reference unknown nodes', () => {
    const p = byId(layoutGraph([{ id: 'a' }], [{ from: 'ghost', to: 'a' }]))
    expect(p.a.x).toBe(0)
  })

  it('does not hang on a cycle', () => {
    const result = layoutGraph(
      [{ id: 'a' }, { id: 'b' }],
      [
        { from: 'a', to: 'b' },
        { from: 'b', to: 'a' },
      ],
    )
    expect(result).toHaveLength(2)
  })

  it('is stable regardless of input order', () => {
    const a = byId(layoutGraph(diamondNodes, diamondEdges))
    const b = byId(layoutGraph([...diamondNodes].reverse(), diamondEdges))
    expect(a).toEqual(b)
  })
})
