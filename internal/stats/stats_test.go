package stats

import (
	"testing"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

func builds(spec string) []*Build {
	out := make([]*Build, 0, len(spec))
	for _, c := range spec {
		switch c {
		case 'S':
			out = append(out, &Build{Status: build.StatusSuccess})
		case 'F':
			out = append(out, &Build{Status: build.StatusFailed})
		case 'K':
			out = append(out, &Build{Status: build.StatusSkipped})
		case 'R':
			out = append(out, &Build{Status: build.StatusRunning})
		case 'Q':
			out = append(out, &Build{Status: build.StatusQueued})
		}
	}
	return out
}

func TestCounterIgnoresSkipped(t *testing.T) {
	p := &Project{Builds: []*Build{
		{Status: build.StatusSuccess, Duration: 10 * time.Second},
		{Status: build.StatusFailed, Duration: 20 * time.Second},
		{Status: build.StatusSkipped, Duration: time.Hour},
	}}
	var c Counter
	p.Accept(&c)
	if c.Success != 1 || c.Failed != 1 {
		t.Fatalf("counter = %+v", c)
	}
	if c.Rate() != 0.5 {
		t.Fatalf("rate = %v", c.Rate())
	}
	if c.MeanDuration() != 15*time.Second {
		t.Fatalf("mean = %v", c.MeanDuration())
	}
}

func TestCounterEmpty(t *testing.T) {
	var c Counter
	if c.Rate() != 0 || c.MeanDuration() != 0 {
		t.Fatalf("rate = %v mean = %v", c.Rate(), c.MeanDuration())
	}
}

func TestWeather(t *testing.T) {
	tests := []struct {
		spec string
		want Weather
	}{
		{"", WeatherNone},
		{"SSSSS", WeatherSunny},
		{"SSSSF", WeatherPartlyCloudy},
		{"SSSFF", WeatherCloudy},
		{"SSFFF", WeatherRain},
		{"SFFFF", WeatherStorm},
		{"SSSSSFFFFF", WeatherSunny},
		{"KSSSSS", WeatherSunny},
		{"S", WeatherSunny},
		{"K", WeatherNone},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			p := &Project{Builds: builds(tt.spec)}
			var s Stability
			p.Accept(&s)
			if got := s.Weather(); got != tt.want {
				t.Fatalf("weather = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestWeatherValues(t *testing.T) {
	want := map[Weather]string{
		WeatherNone: "none", WeatherSunny: "sunny", WeatherPartlyCloudy: "partly-cloudy",
		WeatherCloudy: "cloudy", WeatherRain: "rain", WeatherStorm: "storm",
	}
	for w, s := range want {
		if string(w) != s {
			t.Fatalf("%q != %q", w, s)
		}
	}
}

func TestStabilityResetsPerProject(t *testing.T) {
	product := &Product{ID: uuid.New(), Name: "p", Projects: []*Project{
		{Name: "a", Builds: builds("FFFFF")},
		{Name: "b", Builds: builds("SSSSS")},
	}}
	var s Stability
	product.Accept(&s)
	if s.Weather() != WeatherSunny {
		t.Fatalf("weather = %s", s.Weather())
	}
}

func TestVisitorWalksTree(t *testing.T) {
	product := &Product{Projects: []*Project{
		{Builds: builds("SF")},
		{Builds: builds("FS")},
	}}
	var c Counter
	product.Accept(&c)
	if c.Success+c.Failed != 4 {
		t.Fatalf("counter = %+v", c)
	}
}

func TestHealth(t *testing.T) {
	tests := []struct {
		name     string
		projects []string
		want     build.Status
	}{
		{name: "no projects", want: ""},
		{name: "no builds", projects: []string{"", ""}, want: ""},
		{name: "only skipped", projects: []string{"KK"}, want: ""},
		{name: "all succeeded", projects: []string{"S", "SF"}, want: build.StatusSuccess},
		{name: "projects without builds ignored", projects: []string{"S", ""}, want: build.StatusSuccess},
		{name: "latest failed", projects: []string{"S", "FS"}, want: build.StatusFailed},
		{name: "older failure recovered", projects: []string{"SF", "SFF"}, want: build.StatusSuccess},
		{name: "failed beats running", projects: []string{"R", "F", "Q"}, want: build.StatusFailed},
		{name: "running", projects: []string{"S", "RF"}, want: build.StatusRunning},
		{name: "running beats queued", projects: []string{"Q", "R"}, want: build.StatusRunning},
		{name: "queued", projects: []string{"S", "QS"}, want: build.StatusQueued},
		{name: "skipped not a failure", projects: []string{"KS", "S"}, want: build.StatusSuccess},
		{name: "skipped falls back to previous", projects: []string{"KF"}, want: build.StatusFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			product := &Product{}
			for _, spec := range tt.projects {
				product.Projects = append(product.Projects, &Project{Builds: builds(spec)})
			}
			var h Health
			product.Accept(&h)
			if got := h.Status(); got != tt.want {
				t.Fatalf("status = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCounterPerProduct(t *testing.T) {
	tests := []struct {
		name     string
		projects []string
		success  int
		failed   int
		rate     float64
	}{
		{name: "empty", projects: []string{""}},
		{name: "mixed", projects: []string{"SF", "SSK"}, success: 3, failed: 1, rate: 0.75},
		{name: "only running", projects: []string{"RQ"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			product := &Product{}
			for _, spec := range tt.projects {
				product.Projects = append(product.Projects, &Project{Builds: builds(spec)})
			}
			var c Counter
			product.Accept(&c)
			if c.Success != tt.success || c.Failed != tt.failed || c.Rate() != tt.rate {
				t.Fatalf("counter = %+v rate %v", c, c.Rate())
			}
		})
	}
}
