package stats

import "github.com/voloshmiak/ci-server/internal/build"

type Health struct {
	decided bool
	failed  bool
	running bool
	queued  bool
	success bool
}

func (h *Health) VisitProduct(*Product) {}

func (h *Health) VisitProject(*Project) {
	h.decided = false
}

func (h *Health) VisitBuild(b *Build) {
	if h.decided || b.Status == build.StatusSkipped {
		return
	}
	h.decided = true
	switch b.Status {
	case build.StatusFailed:
		h.failed = true
	case build.StatusRunning:
		h.running = true
	case build.StatusQueued:
		h.queued = true
	case build.StatusSuccess:
		h.success = true
	}
}

func (h *Health) Status() build.Status {
	switch {
	case h.failed:
		return build.StatusFailed
	case h.running:
		return build.StatusRunning
	case h.queued:
		return build.StatusQueued
	case h.success:
		return build.StatusSuccess
	default:
		return ""
	}
}
