import { describe, expect, it } from 'vitest'
import type { Stats } from './api'
import { figuresFor, productSummary } from './products'

const stats: Stats = {
  success: 5,
  failed: 2,
  rate: 5 / 7,
  meanDurationMs: 1200,
  products: [
    { id: 'shop', name: 'shop', status: 'failed', success: 3, failed: 2, rate: 0.6, meanDurationMs: 1500 },
    { id: 'idle', name: 'idle', success: 0, failed: 0, rate: 0, meanDurationMs: 0 },
  ],
  projects: [],
}

describe('figuresFor', () => {
  it('uses overall figures when no product is selected', () => {
    expect(figuresFor(stats, '')).toBe(stats)
  })

  it('uses the selected product figures', () => {
    expect(figuresFor(stats, 'shop')).toEqual(stats.products[0])
  })

  it('returns null for an unknown product', () => {
    expect(figuresFor(stats, 'gone')).toBeNull()
  })
})

describe('productSummary', () => {
  it('keeps the aggregated status', () => {
    expect(productSummary(stats, 'shop')?.status).toBe('failed')
  })

  it('leaves status unset for a product without builds', () => {
    expect(productSummary(stats, 'idle')?.status).toBeUndefined()
  })
})
