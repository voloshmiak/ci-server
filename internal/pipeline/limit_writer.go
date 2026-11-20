package pipeline

import (
	"io"
	"sync"

	"github.com/voloshmiak/ci-server/internal/build"
)

type limitWriter struct {
	mu        sync.Mutex
	w         io.Writer
	remaining int64
	truncated bool
}

func NewLimitWriter(w io.Writer, max int64) io.Writer {
	return &limitWriter{w: w, remaining: max}
}

func (l *limitWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.truncated {
		return len(p), nil
	}
	if int64(len(p)) <= l.remaining {
		l.remaining -= int64(len(p))
		return l.w.Write(p)
	}
	kept := p[:l.remaining]
	l.remaining = 0
	l.truncated = true
	if _, err := l.w.Write(kept); err != nil {
		return 0, err
	}
	if _, err := io.WriteString(l.w, build.TruncatedMarker); err != nil {
		return 0, err
	}
	return len(p), nil
}
