package stats

import (
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
)

type Counter struct {
	Success  int
	Failed   int
	duration time.Duration
}

func (c *Counter) VisitProduct(*Product) {}

func (c *Counter) VisitProject(*Project) {}

func (c *Counter) VisitBuild(b *Build) {
	switch b.Status {
	case build.StatusSuccess:
		c.Success++
	case build.StatusFailed:
		c.Failed++
	default:
		return
	}
	c.duration += b.Duration
}

func (c *Counter) Rate() float64 {
	total := c.Success + c.Failed
	if total == 0 {
		return 0
	}
	return float64(c.Success) / float64(total)
}

func (c *Counter) MeanDuration() time.Duration {
	total := c.Success + c.Failed
	if total == 0 {
		return 0
	}
	return c.duration / time.Duration(total)
}
