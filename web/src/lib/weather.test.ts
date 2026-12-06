import { describe, expect, it } from 'vitest'
import { weatherInfo, weatherValues } from './weather'

describe('weatherInfo', () => {
  it('has an icon and a hint for each of the six values', () => {
    expect(weatherValues).toHaveLength(6)
    for (const value of weatherValues) {
      const info = weatherInfo(value)
      expect(info.icon).not.toBe('')
      expect(info.hint).not.toBe('')
    }
  })

  it('gives distinct icons', () => {
    const icons = new Set(weatherValues.map((v) => weatherInfo(v).icon))
    expect(icons.size).toBe(6)
  })

  it('falls back to none for unknown and empty values', () => {
    expect(weatherInfo('')).toEqual(weatherInfo('none'))
    expect(weatherInfo('hail')).toEqual(weatherInfo('none'))
  })
})
