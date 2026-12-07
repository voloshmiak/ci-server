import { describe, expect, it } from 'vitest'
import { weatherInfo, weatherValues } from './weather'

describe('weatherInfo', () => {
  it('has a hint for each of the six values', () => {
    expect(weatherValues).toHaveLength(6)
    for (const value of weatherValues) {
      const info = weatherInfo(value)
      expect(info.value).toBe(value)
      expect(info.hint).not.toBe('')
    }
  })

  it('gives distinct hints', () => {
    const hints = new Set(weatherValues.map((v) => weatherInfo(v).hint))
    expect(hints.size).toBe(6)
  })

  it('falls back to none for unknown and empty values', () => {
    expect(weatherInfo('')).toEqual(weatherInfo('none'))
    expect(weatherInfo('hail')).toEqual(weatherInfo('none'))
  })
})
