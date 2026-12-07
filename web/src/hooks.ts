import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type Graph, type Stats } from './api'
import { subscribeBuilds } from './events'

export function useLiveGraph(productId: string) {
  const [graph, setGraph] = useState<Graph | null>(null)
  const [error, setError] = useState<string | null>(null)
  const generation = useRef(0)

  const reload = useCallback(async () => {
    const current = ++generation.current
    try {
      const next = await api.graph(productId || undefined)
      if (current === generation.current) {
        setGraph(next)
        setError(null)
      }
    } catch (e) {
      if (current === generation.current) {
        setError(e instanceof Error ? e.message : 'Failed to load the graph')
      }
    }
  }, [productId])

  useEffect(() => {
    void reload()
    return subscribeBuilds((event) => {
      setGraph((g) =>
        g
          ? {
              ...g,
              nodes: g.nodes.map((n) =>
                n.id === event.projectId ? { ...n, status: event.status } : n,
              ),
            }
          : g,
      )
      void reload()
    }, () => void reload())
  }, [reload])

  return { graph, error, reload }
}

export function useStats() {
  const [stats, setStats] = useState<Stats | null>(null)

  const reload = useCallback(async () => {
    try {
      setStats(await api.stats())
    } catch {
      setStats(null)
    }
  }, [])

  useEffect(() => {
    void reload()
    return subscribeBuilds(() => void reload(), () => void reload())
  }, [reload])

  return stats
}
