import type { Figures, ProductStats, Stats } from './api'

export function figuresFor(stats: Stats, productId: string): Figures | null {
  if (!productId) {
    return stats
  }
  return productSummary(stats, productId) ?? null
}

export function productSummary(stats: Stats, productId: string): ProductStats | undefined {
  return stats.products.find((p) => p.id === productId)
}
