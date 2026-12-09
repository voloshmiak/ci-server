import { useCallback, useEffect, useState } from 'react'
import { api, type Stats } from '../lib/api'
import { subscribeBuilds } from '../lib/events'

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
