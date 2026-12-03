package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const (
	maxChunkBytes   = 64 << 10
	sendTimeout     = 10 * time.Second
	closeAttempts   = 3
	closeRetryPause = 500 * time.Millisecond
)

type logAppender interface {
	AppendLog(ctx context.Context, in usecase.LogInput) error
}

type logSink struct {
	api      logAppender
	buildID  uuid.UUID
	workerID string
	logger   *slog.Logger
	onLost   func()
	retryGap time.Duration

	mu      sync.Mutex
	pending []byte
	seq     int

	stop chan struct{}
	done chan struct{}
}

func newLogSink(api logAppender, buildID uuid.UUID, workerID string, flushEvery time.Duration, logger *slog.Logger, onLeaseLost func()) *logSink {
	s := &logSink{
		api:      api,
		buildID:  buildID,
		workerID: workerID,
		logger:   logger,
		onLost:   onLeaseLost,
		retryGap: closeRetryPause,
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go s.flushPeriodically(flushEvery)
	return s
}

func (s *logSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.pending = append(s.pending, p...)
	s.mu.Unlock()
	return len(p), nil
}

func (s *logSink) Close() {
	close(s.stop)
	<-s.done
	for attempt := 1; attempt <= closeAttempts; attempt++ {
		if s.flush() {
			return
		}
		if attempt < closeAttempts {
			time.Sleep(s.retryGap)
		}
	}
	s.logger.Error("final log chunk dropped", "build", s.buildID)
}

func (s *logSink) flushPeriodically(every time.Duration) {
	defer close(s.done)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.flush()
		}
	}
}

func (s *logSink) flush() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.pending) > 0 {
		size := chunkSize(s.pending)
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		err := s.api.AppendLog(ctx, usecase.LogInput{
			BuildID:  s.buildID,
			WorkerID: s.workerID,
			Seq:      s.seq + 1,
			Text:     string(s.pending[:size]),
		})
		cancel()
		if err != nil {
			return s.handleSendError(err)
		}
		s.seq++
		s.pending = s.pending[size:]
	}
	s.pending = nil
	return true
}

func (s *logSink) handleSendError(err error) bool {
	if errors.Is(err, build.ErrLeaseLost) {
		s.pending = nil
		s.onLost()
		return true
	}
	s.logger.Warn("append log, will retry", "build", s.buildID, "err", err)
	return false
}

func chunkSize(p []byte) int {
	if len(p) <= maxChunkBytes {
		return len(p)
	}
	size := maxChunkBytes
	for size > 0 && !utf8.RuneStart(p[size]) {
		size--
	}
	if size == 0 {
		return maxChunkBytes
	}
	return size
}
