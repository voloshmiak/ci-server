export interface LayoutNode {
  id: string
  name?: string
}

export interface LayoutEdge {
  from: string
  to: string
}

export interface Position {
  id: string
  x: number
  y: number
}

export const columnWidth = 260
export const rowHeight = 110

function sortKey(node: LayoutNode): string {
  return `${node.name ?? ''}\u0000${node.id}`
}

function computeDepths(nodes: LayoutNode[], edges: LayoutEdge[]): Map<string, number> {
  const known = new Set(nodes.map((n) => n.id))
  const dependencies = new Map<string, string[]>()
  for (const n of nodes) {
    dependencies.set(n.id, [])
  }
  for (const e of edges) {
    if (known.has(e.from) && known.has(e.to)) {
      dependencies.get(e.to)!.push(e.from)
    }
  }
  const depths = new Map<string, number>()
  const inProgress = new Set<string>()
  const visit = (id: string): number => {
    const cached = depths.get(id)
    if (cached !== undefined) {
      return cached
    }
    if (inProgress.has(id)) {
      return -1
    }
    inProgress.add(id)
    let depth = 0
    for (const dep of dependencies.get(id)!) {
      depth = Math.max(depth, visit(dep) + 1)
    }
    inProgress.delete(id)
    depths.set(id, depth)
    return depth
  }
  for (const n of nodes) {
    visit(n.id)
  }
  return depths
}

export function layoutGraph(nodes: LayoutNode[], edges: LayoutEdge[]): Position[] {
  const depths = computeDepths(nodes, edges)
  const layers = new Map<number, LayoutNode[]>()
  for (const n of nodes) {
    const depth = depths.get(n.id)!
    const layer = layers.get(depth) ?? []
    layer.push(n)
    layers.set(depth, layer)
  }
  const tallest = Math.max(1, ...[...layers.values()].map((l) => l.length))
  const positions: Position[] = []
  for (const [depth, layer] of layers) {
    layer.sort((a, b) => sortKey(a).localeCompare(sortKey(b)))
    const offset = ((tallest - layer.length) * rowHeight) / 2
    layer.forEach((n, index) => {
      positions.push({ id: n.id, x: depth * columnWidth, y: offset + index * rowHeight })
    })
  }
  return positions
}
