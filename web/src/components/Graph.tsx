import { useMemo } from 'react'
import {
  Background,
  BackgroundVariant,
  Controls,
  Handle,
  MarkerType,
  Position,
  ReactFlow,
  type Edge,
  type Node,
  type NodeProps,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useNavigate } from 'react-router-dom'
import type { Graph as GraphData, Project } from '../lib/api'
import { layoutGraph } from '../lib/graph-layout'
import { formatPercent } from '../lib/format'
import { Weather } from './Weather'
import './Graph.css'

type ProjectNode = Node<{ project: Project }, 'project'>

function ProjectCard({ data }: NodeProps<ProjectNode>) {
  const project = data.project
  const status = project.status ?? 'none'
  return (
    <div className={`node status-${status}`} data-testid={`node-${project.name}`} data-status={status}>
      <Handle type="target" position={Position.Left} className="node-handle" isConnectable={false} />
      <div className="node-name">
        <i className={`dot status-${status}`} />
        {project.name}
      </div>
      <div className="node-meta">
        <span className="node-status">{project.status ?? 'no builds'}</span>
        <span className="node-weather">
          <Weather value={project.weather} />
          <span className="node-rate">{formatPercent(project.successRate)}</span>
        </span>
      </div>
      <Handle type="source" position={Position.Right} className="node-handle" isConnectable={false} />
    </div>
  )
}

const nodeTypes = { project: ProjectCard }

const fitOptions = { padding: 0.2, maxZoom: 1 }

export function Graph({ graph }: { graph: GraphData }) {
  const navigate = useNavigate()

  const nodes = useMemo<ProjectNode[]>(() => {
    const positions = new Map(
      layoutGraph(
        graph.nodes.map((n) => ({ id: n.id, name: n.name })),
        graph.edges,
      ).map((p) => [p.id, p]),
    )
    return graph.nodes.map((project) => {
      const position = positions.get(project.id)!
      return {
        id: project.id,
        type: 'project',
        position: { x: position.x, y: position.y },
        data: { project },
        draggable: false,
      }
    })
  }, [graph])

  const edges = useMemo<Edge[]>(
    () =>
      graph.edges.map((e) => ({
        id: `${e.from}-${e.to}`,
        source: e.from,
        target: e.to,
        type: 'smoothstep',
        style: { stroke: '#a8a8a8', strokeWidth: 1 },
        markerEnd: { type: MarkerType.ArrowClosed, width: 14, height: 14, color: '#a8a8a8' },
      })),
    [graph],
  )

  const nodeSet = graph.nodes.map((n) => n.id).sort().join(',')

  return (
    <div className="graph">
      <ReactFlow
        key={nodeSet}
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        fitView
        fitViewOptions={fitOptions}
        nodesConnectable={false}
        nodesDraggable={false}
        elementsSelectable={false}
        onNodeClick={(_, node) => navigate(`/projects/${node.id}`)}
      >
        <Background variant={BackgroundVariant.Dots} gap={16} size={1} color="#d9d9d9" />
        <Controls showInteractive={false} fitViewOptions={{ ...fitOptions, duration: 400 }} />
      </ReactFlow>
    </div>
  )
}
