package stats

import "github.com/voloshmiak/ci-server/internal/build"

const stabilityWindow = 5

type Weather string

const (
	WeatherNone         Weather = "none"
	WeatherSunny        Weather = "sunny"
	WeatherPartlyCloudy Weather = "partly-cloudy"
	WeatherCloudy       Weather = "cloudy"
	WeatherRain         Weather = "rain"
	WeatherStorm        Weather = "storm"
)

type Stability struct {
	success int
	total   int
}

func (s *Stability) VisitProduct(*Product) {}

func (s *Stability) VisitProject(*Project) {
	s.success = 0
	s.total = 0
}

func (s *Stability) VisitBuild(b *Build) {
	if s.total >= stabilityWindow {
		return
	}
	switch b.Status {
	case build.StatusSuccess:
		s.success++
	case build.StatusFailed:
	default:
		return
	}
	s.total++
}

func (s *Stability) Weather() Weather {
	if s.total == 0 {
		return WeatherNone
	}
	percent := s.success * 100 / s.total
	switch {
	case percent > 80:
		return WeatherSunny
	case percent > 60:
		return WeatherPartlyCloudy
	case percent > 40:
		return WeatherCloudy
	case percent > 20:
		return WeatherRain
	default:
		return WeatherStorm
	}
}
