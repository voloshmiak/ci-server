import { Cloud, CloudSunny, Minus, Rain, SunLight, Thunderstorm } from 'iconoir-react'
import type { ComponentType, SVGProps } from 'react'
import { weatherInfo, type WeatherValue } from '../lib/weather'
import './Weather.css'

const icons: Record<WeatherValue, ComponentType<SVGProps<SVGSVGElement>>> = {
  none: Minus,
  sunny: SunLight,
  'partly-cloudy': CloudSunny,
  cloudy: Cloud,
  rain: Rain,
  storm: Thunderstorm,
}

export function Weather({ value }: { value: string | undefined }) {
  const info = weatherInfo(value)
  const Icon = icons[info.value]
  return (
    <span className="weather" title={info.hint} role="img" aria-label={info.hint}>
      <Icon aria-hidden="true" />
    </span>
  )
}
