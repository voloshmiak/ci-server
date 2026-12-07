export type WeatherValue = 'none' | 'sunny' | 'partly-cloudy' | 'cloudy' | 'rain' | 'storm'

export interface WeatherInfo {
  value: WeatherValue
  hint: string
}

const hints: Record<WeatherValue, string> = {
  none: 'No finished builds yet',
  sunny: 'Stable: more than 80% of the last 5 builds passed',
  'partly-cloudy': 'Mostly stable: more than 60% of the last 5 builds passed',
  cloudy: 'Unstable: more than 40% of the last 5 builds passed',
  rain: 'Failing often: more than 20% of the last 5 builds passed',
  storm: 'Broken: 20% or fewer of the last 5 builds passed',
}

export const weatherValues = Object.keys(hints) as WeatherValue[]

export function weatherInfo(value: string | undefined): WeatherInfo {
  const known = value && value in hints ? (value as WeatherValue) : 'none'
  return { value: known, hint: hints[known] }
}
