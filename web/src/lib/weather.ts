export type WeatherValue = 'none' | 'sunny' | 'partly-cloudy' | 'cloudy' | 'rain' | 'storm'

export interface WeatherInfo {
  icon: string
  hint: string
}

const table: Record<WeatherValue, WeatherInfo> = {
  none: { icon: '➖', hint: 'No finished builds yet' },
  sunny: { icon: '☀️', hint: 'Stable: more than 80% of the last 5 builds passed' },
  'partly-cloudy': { icon: '⛅', hint: 'Mostly stable: more than 60% of the last 5 builds passed' },
  cloudy: { icon: '☁️', hint: 'Unstable: more than 40% of the last 5 builds passed' },
  rain: { icon: '🌧️', hint: 'Failing often: more than 20% of the last 5 builds passed' },
  storm: { icon: '⛈️', hint: 'Broken: 20% or fewer of the last 5 builds passed' },
}

export const weatherValues = Object.keys(table) as WeatherValue[]

export function weatherInfo(value: string | undefined): WeatherInfo {
  if (value && value in table) {
    return table[value as WeatherValue]
  }
  return table.none
}
