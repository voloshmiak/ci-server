export type BuildStatus = 'queued' | 'running' | 'success' | 'failed' | 'skipped'

export interface Project {
  id: string
  name: string
  repoUrl: string
  branch: string
  productId: string | null
  dependsOn: string[]
  status?: BuildStatus
  weather?: string
  successRate: number
  successCount: number
  failedCount: number
  meanDurationMs: number
  lastPollError: string
}

export interface Edge {
  from: string
  to: string
}

export interface Graph {
  nodes: Project[]
  edges: Edge[]
}

export interface Step {
  name: string
  status: BuildStatus
  startedAt: string
  durationMs: number
}

export interface Build {
  id: string
  runId: string
  projectId: string
  projectName: string
  commit: string
  reason: string
  cause: string
  status: BuildStatus
  queuedAt: string
  startedAt?: string
  finishedAt?: string
  steps: Step[]
}

export interface ProjectDetail extends Project {
  builds: Build[]
}

export interface Product {
  id: string
  name: string
  status?: BuildStatus
}

export interface LogChunk {
  seq: number
  text: string
}

export interface ProjectStats {
  id: string
  name: string
  weather: string
  successRate: number
}

export interface Figures {
  success: number
  failed: number
  rate: number
  meanDurationMs: number
}

export interface ProductStats extends Figures {
  id: string
  name: string
  status?: BuildStatus
}

export interface Stats extends Figures {
  products: ProductStats[]
  projects: ProjectStats[]
}

export interface NewProject {
  name: string
  repoUrl: string
  branch: string
  productId: string
}

const wireFields = ['name', 'repoUrl', 'branch', 'dependsOn']

export class ApiError extends Error {
  readonly status: number
  readonly field: string | null

  constructor(status: number, message: string) {
    const separator = message.indexOf(': ')
    const prefix = separator > 0 ? message.slice(0, separator) : ''
    const field = status === 400 && wireFields.includes(prefix) ? prefix : null
    super(field ? message.slice(separator + 2) : message)
    this.status = status
    this.field = field
  }
}

const projectNameTaken = 'project name already exists'
const productNameTaken = 'product name already exists'
const cyclePrefix = 'dependency cycle'

export function projectFieldOf(e: ApiError): string | null {
  if (e.field) {
    return e.field
  }
  if (e.status === 409 && e.message === projectNameTaken) {
    return 'name'
  }
  if (e.status === 409 && e.message.startsWith(cyclePrefix)) {
    return 'dependsOn'
  }
  return null
}

export interface RunNotice {
  kind: 'warn' | 'error'
  text: string
}

const runAlreadyActive = 'project already has an active build'

export function describeRunError(e: unknown): RunNotice {
  if (e instanceof ApiError && e.status === 409 && e.message === runAlreadyActive) {
    return { kind: 'warn', text: e.message }
  }
  return { kind: 'error', text: e instanceof Error ? e.message : 'Failed to start the run' }
}

export function productFieldOf(e: ApiError): string | null {
  if (e.field === 'name') {
    return 'name'
  }
  if (e.status === 409 && e.message === productNameTaken) {
    return 'name'
  }
  return null
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {}
  if (init?.body) {
    headers['Content-Type'] = 'application/json'
  }
  const response = await fetch(`/api${path}`, { ...init, headers })
  if (!response.ok) {
    let message = response.statusText
    try {
      const body = (await response.json()) as { error?: string }
      if (body.error) {
        message = body.error
      }
    } catch {
      message = response.statusText
    }
    throw new ApiError(response.status, message)
  }
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}

export const api = {
  graph: (productId?: string) =>
    request<Graph>(productId ? `/graph?product=${encodeURIComponent(productId)}` : '/graph'),
  project: (id: string) => request<ProjectDetail>(`/projects/${id}`),
  build: (id: string) => request<Build>(`/builds/${id}`),
  logs: (id: string, after = 0) => request<LogChunk[]>(`/builds/${id}/logs?after=${after}`),
  products: () => request<Product[]>('/products'),
  stats: () => request<Stats>('/stats'),
  createProject: (body: NewProject) =>
    request<Project>('/projects', { method: 'POST', body: JSON.stringify(body) }),
  createProduct: (name: string) =>
    request<Product>('/products', { method: 'POST', body: JSON.stringify({ name }) }),
  setDependencies: (id: string, dependsOn: string[]) =>
    request<Project>(`/projects/${id}/dependencies`, {
      method: 'PUT',
      body: JSON.stringify({ dependsOn }),
    }),
  deleteProject: (id: string) => request<void>(`/projects/${id}`, { method: 'DELETE' }),
  trigger: (id: string) =>
    request<{ runId: string }>(`/projects/${id}/runs`, { method: 'POST' }),
}
