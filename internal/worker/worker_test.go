package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/schedulerclient"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type fakeScheduler struct {
	mu          sync.Mutex
	queue       []*usecase.Assignment
	logs        []usecase.LogInput
	steps       []usecase.StepInput
	finishes    []usecase.FinishInput
	events      []string
	heartbeatFn func(ctx context.Context) error
	appendFn    func(in usecase.LogInput) error
	finishFn    func(attempt int) error
	done        chan struct{}
}

func newFakeScheduler(assignments ...*usecase.Assignment) *fakeScheduler {
	return &fakeScheduler{queue: assignments, done: make(chan struct{}, 16)}
}

func (f *fakeScheduler) Lease(ctx context.Context, _ string) (*usecase.Assignment, error) {
	f.mu.Lock()
	if len(f.queue) > 0 {
		a := f.queue[0]
		f.queue = f.queue[1:]
		f.mu.Unlock()
		return a, nil
	}
	f.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Millisecond):
		return nil, nil
	}
}

func (f *fakeScheduler) Heartbeat(ctx context.Context, _ usecase.BuildReport) error {
	if f.heartbeatFn != nil {
		return f.heartbeatFn(ctx)
	}
	return nil
}

func (f *fakeScheduler) AppendLog(_ context.Context, in usecase.LogInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.appendFn != nil {
		if err := f.appendFn(in); err != nil {
			return err
		}
	}
	f.logs = append(f.logs, in)
	f.events = append(f.events, "log")
	return nil
}

func (f *fakeScheduler) ReportStep(_ context.Context, in usecase.StepInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, in)
	return nil
}

func (f *fakeScheduler) Finish(_ context.Context, in usecase.FinishInput) error {
	f.mu.Lock()
	f.finishes = append(f.finishes, in)
	f.events = append(f.events, "finish")
	attempt := len(f.finishes)
	f.mu.Unlock()
	f.done <- struct{}{}
	if f.finishFn != nil {
		return f.finishFn(attempt)
	}
	return nil
}

func (f *fakeScheduler) logText() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var sb strings.Builder
	for _, l := range f.logs {
		sb.WriteString(l.Text)
	}
	return sb.String()
}

func (f *fakeScheduler) succeededStepNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var names []string
	for _, s := range f.steps {
		if s.Step.Status == pipeline.StatusSuccess {
			names = append(names, s.Step.Name)
		}
	}
	return names
}

type fakeSession struct {
	exec   func(ctx context.Context, n int) (int, error)
	calls  atomic.Int32
	closed atomic.Bool
}

func (s *fakeSession) Exec(ctx context.Context, _ []string, out io.Writer) (int, error) {
	n := int(s.calls.Add(1))
	_, _ = io.WriteString(out, "exec output\n")
	if s.exec != nil {
		return s.exec(ctx, n)
	}
	return 0, nil
}

func (s *fakeSession) Close(ctx context.Context) error {
	s.closed.Store(true)
	return nil
}

type fakeRunner struct {
	session *fakeSession
	started atomic.Int32
}

func (r *fakeRunner) Start(context.Context, pipeline.Spec) (pipeline.Session, error) {
	r.started.Add(1)
	return r.session, nil
}

type fakeGit struct {
	err  error
	mu   sync.Mutex
	dirs []string
}

func (g *fakeGit) Clone(_ context.Context, _ pipeline.Source, dir string, _ io.Writer) error {
	g.mu.Lock()
	g.dirs = append(g.dirs, dir)
	g.mu.Unlock()
	if g.err != nil {
		return g.err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644)
}

func assignment() *usecase.Assignment {
	return &usecase.Assignment{
		BuildID: newID(),
		Project: pipeline.Source{Name: "core", RepoURL: "https://example.com/core.git", Branch: "main", Commit: "abc"},
	}
}

func options() Options {
	return Options{
		ID:             "w1",
		Slots:          1,
		BuildLimit:     10 * time.Minute,
		HeartbeatEvery: 15 * time.Second,
		LogFlushEvery:  300 * time.Millisecond,
	}
}

func runUntilFinished(t *testing.T, w *Worker, s *fakeScheduler, finishes int) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	errCh := make(chan error, 1)
	go func() { errCh <- w.Run(ctx) }()
	for range finishes {
		select {
		case <-s.done:
		case <-time.After(time.Hour):
			t.Fatal("timed out waiting for finish")
		}
	}
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunsAssignmentAndReportsSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		r := &fakeRunner{session: &fakeSession{}}
		w := New(options(), s, r, &fakeGit{})

		runUntilFinished(t, w, s, 1)

		if len(s.finishes) != 1 || !s.finishes[0].Success || s.finishes[0].Reason != "" {
			t.Fatalf("finishes = %+v, want one success", s.finishes)
		}
		if s.finishes[0].WorkerID != "w1" {
			t.Errorf("worker id = %q, want w1", s.finishes[0].WorkerID)
		}
		want := []string{"fetch", "detect", "compile", "test"}
		if diff := cmp.Diff(want, s.succeededStepNames()); diff != "" {
			t.Errorf("steps mismatch (-want +got):\n%s", diff)
		}
		if !r.session.closed.Load() {
			t.Error("session was not closed")
		}
	})
}

func TestUnreachableRepoFailsWithClearMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		r := &fakeRunner{session: &fakeSession{}}
		w := New(options(), s, r, &fakeGit{err: errors.New("connection refused")})

		runUntilFinished(t, w, s, 1)

		f := s.finishes[0]
		if f.Success {
			t.Fatal("Finish success = true, want false")
		}
		for _, want := range []string{"https://example.com/core.git", "could not fetch"} {
			if !strings.Contains(f.Reason, want) {
				t.Errorf("Reason = %q, want it to contain %q", f.Reason, want)
			}
			if !strings.Contains(s.logText(), want) {
				t.Errorf("log = %q, want it to contain %q", s.logText(), want)
			}
		}
		if r.started.Load() != 0 {
			t.Error("Runner.Start was called")
		}
	})
}

func TestCompileFailureSkipsTestStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		sess := &fakeSession{exec: func(context.Context, int) (int, error) { return 2, nil }}
		w := New(options(), s, &fakeRunner{session: sess}, &fakeGit{})

		runUntilFinished(t, w, s, 1)

		if s.finishes[0].Success || !strings.Contains(s.finishes[0].Reason, "compile failed") {
			t.Errorf("finish = %+v, want compile failure", s.finishes[0])
		}
		if sess.calls.Load() != 1 {
			t.Errorf("exec calls = %d, want 1", sess.calls.Load())
		}
		for _, step := range s.steps {
			if step.Step.Name == "test" {
				t.Error("test step was reported")
			}
		}
	})
}

func TestHeartbeatLeaseLostCancelsBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		s.heartbeatFn = func(context.Context) error { return build.ErrLeaseLost }
		sess := &fakeSession{exec: func(ctx context.Context, _ int) (int, error) {
			<-ctx.Done()
			return 0, ctx.Err()
		}}
		w := New(options(), s, &fakeRunner{session: sess}, &fakeGit{})

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		errCh := make(chan error, 1)
		go func() { errCh <- w.Run(ctx) }()

		time.Sleep(options().HeartbeatEvery)
		synctest.Wait()
		if !sess.closed.Load() {
			t.Fatal("build was not cancelled")
		}
		cancel()
		if err := <-errCh; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if len(s.finishes) != 0 {
			t.Errorf("finishes = %+v, want none", s.finishes)
		}
	})
}

func TestSlotsLimitConcurrency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment(), assignment(), assignment(), assignment())
		var current, peak atomic.Int32
		sess := &fakeSession{exec: func(context.Context, int) (int, error) {
			n := current.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(time.Minute)
			current.Add(-1)
			return 0, nil
		}}
		opts := options()
		opts.Slots = 2
		w := New(opts, s, &fakeRunner{session: sess}, &fakeGit{})

		runUntilFinished(t, w, s, 4)

		if got := peak.Load(); got != 2 {
			t.Errorf("peak concurrency = %d, want 2", got)
		}
	})
}

func TestLogChunksAreOrdered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		sess := &fakeSession{exec: func(context.Context, int) (int, error) {
			time.Sleep(time.Second)
			return 0, nil
		}}
		w := New(options(), s, &fakeRunner{session: sess}, &fakeGit{})

		runUntilFinished(t, w, s, 1)

		if len(s.logs) < 2 {
			t.Fatalf("log chunks = %d, want at least 2", len(s.logs))
		}
		for i, l := range s.logs {
			if l.Seq != i+1 {
				t.Errorf("chunk %d seq = %d, want %d", i, l.Seq, i+1)
			}
		}
		if last := s.events[len(s.events)-1]; last != "finish" {
			t.Errorf("last event = %q, want finish", last)
		}
		if !slices.Contains(s.events[:len(s.events)-1], "log") {
			t.Error("no log chunk before finish")
		}
		if !strings.Contains(s.logs[len(s.logs)-1].Text, "<== test ok") {
			t.Errorf("final chunk = %q, want it to contain the last log line", s.logs[len(s.logs)-1].Text)
		}
	})
}

func TestWorkdirRemoved(t *testing.T) {
	for name, gitErr := range map[string]error{"success": nil, "failure": errors.New("boom")} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newFakeScheduler(assignment())
				g := &fakeGit{err: gitErr}
				w := New(options(), s, &fakeRunner{session: &fakeSession{}}, g)

				runUntilFinished(t, w, s, 1)

				if len(g.dirs) == 0 {
					t.Fatal("git was not called")
				}
				workdir := filepath.Dir(g.dirs[0])
				if _, err := os.Stat(workdir); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("workdir %s still exists (err = %v)", workdir, err)
				}
			})
		})
	}
}

func newID() uuid.UUID {
	return uuid.NewV7()
}

var _ schedulerAPI = (*schedulerclient.Client)(nil)

func blockingSession() *fakeSession {
	return &fakeSession{exec: func(ctx context.Context, _ int) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}}
}

func TestHangingHeartbeatDoesNotBlockExecute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		s.heartbeatFn = func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}
		sess := &fakeSession{exec: func(context.Context, int) (int, error) {
			time.Sleep(time.Minute)
			return 0, nil
		}}
		w := New(options(), s, &fakeRunner{session: sess}, &fakeGit{})

		runUntilFinished(t, w, s, 1)

		if len(s.finishes) != 1 || !s.finishes[0].Success {
			t.Errorf("finishes = %+v, want one success", s.finishes)
		}
	})
}

func TestFinalLogChunkRetriedBeforeFinish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		failed := false
		s.appendFn = func(in usecase.LogInput) error {
			if !failed && strings.Contains(in.Text, "<== test ok") {
				failed = true
				return errors.New("transient")
			}
			return nil
		}
		w := New(options(), s, &fakeRunner{session: &fakeSession{}}, &fakeGit{})

		runUntilFinished(t, w, s, 1)

		if !failed {
			t.Fatal("append failure was never injected")
		}
		if !strings.Contains(s.logText(), "<== test ok") {
			t.Errorf("log = %q, want the final line delivered", s.logText())
		}
		if last := s.events[len(s.events)-1]; last != "finish" {
			t.Errorf("last event = %q, want finish", last)
		}
	})
}

func TestLeaseLostFromAppendLogCancelsBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		s.appendFn = func(usecase.LogInput) error { return build.ErrLeaseLost }
		sess := blockingSession()
		w := New(options(), s, &fakeRunner{session: sess}, &fakeGit{})

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		errCh := make(chan error, 1)
		go func() { errCh <- w.Run(ctx) }()

		time.Sleep(options().LogFlushEvery)
		synctest.Wait()
		if !sess.closed.Load() {
			t.Fatal("build was not cancelled")
		}
		cancel()
		if err := <-errCh; err != nil {
			t.Errorf("Run() error = %v", err)
		}
		if len(s.finishes) != 0 {
			t.Errorf("finishes = %+v, want none", s.finishes)
		}
	})
}

func TestShutdownMidBuildReportsReason(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		sess := blockingSession()
		w := New(options(), s, &fakeRunner{session: sess}, &fakeGit{})

		ctx, cancel := context.WithCancel(t.Context())
		errCh := make(chan error, 1)
		go func() { errCh <- w.Run(ctx) }()
		synctest.Wait()
		if sess.calls.Load() == 0 {
			t.Fatal("build did not reach the compile step")
		}
		cancel()
		if err := <-errCh; err != nil {
			t.Fatalf("Run() error = %v", err)
		}

		if len(s.finishes) != 1 || s.finishes[0].Success || s.finishes[0].Reason != "worker shutting down" {
			t.Errorf("finishes = %+v, want shutdown failure", s.finishes)
		}
		if !sess.closed.Load() {
			t.Error("session was not closed")
		}
	})
}

func TestRunRejectsInvalidOptions(t *testing.T) {
	opts := options()
	opts.Slots = 0
	w := New(opts, newFakeScheduler(), &fakeRunner{}, &fakeGit{})
	if err := w.Run(t.Context()); !errors.Is(err, errInvalidOptions) {
		t.Errorf("Run() error = %v, want errInvalidOptions", err)
	}
}

func TestChunkSizeSplitsOnRuneBoundary(t *testing.T) {
	data := []byte(strings.Repeat("a", maxChunkBytes-1) + "é" + "tail")
	size := chunkSize(data)
	if size != maxChunkBytes-1 {
		t.Fatalf("chunkSize = %d, want %d", size, maxChunkBytes-1)
	}
	if !utf8.Valid(data[:size]) || !utf8.Valid(data[size:]) {
		t.Error("split produced invalid UTF-8")
	}
	if got := chunkSize([]byte("short")); got != 5 {
		t.Errorf("chunkSize(short) = %d, want 5", got)
	}
}

type flakyAppender struct {
	mu     sync.Mutex
	failN  int
	chunks []usecase.LogInput
}

func (a *flakyAppender) AppendLog(_ context.Context, in usecase.LogInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failN > 0 {
		a.failN--
		return errors.New("transient")
	}
	a.chunks = append(a.chunks, in)
	return nil
}

func TestLogSinkRetriesWithoutAdvancingSeq(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &flakyAppender{failN: 1}
		sink := newLogSink(a, newID(), "w1", time.Hour, slog.New(slog.DiscardHandler), func() {})
		_, _ = sink.Write([]byte(strings.Repeat("x", maxChunkBytes+10)))

		sink.Close()

		if len(a.chunks) != 2 {
			t.Fatalf("chunks = %d, want 2", len(a.chunks))
		}
		for i, c := range a.chunks {
			if c.Seq != i+1 {
				t.Errorf("chunk %d seq = %d, want %d", i, c.Seq, i+1)
			}
		}
		if len(a.chunks[0].Text) != maxChunkBytes || len(a.chunks[1].Text) != 10 {
			t.Errorf("chunk sizes = %d, %d", len(a.chunks[0].Text), len(a.chunks[1].Text))
		}
	})
}

func TestFinishIsRetriedOnTransientErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		s.finishFn = func(attempt int) error {
			if attempt < 3 {
				return errors.New("scheduler unavailable")
			}
			return nil
		}
		w := New(options(), s, &fakeRunner{session: &fakeSession{}}, &fakeGit{})

		runUntilFinished(t, w, s, 3)

		if len(s.finishes) != 3 {
			t.Errorf("Finish attempts = %d, want 3", len(s.finishes))
		}
	})
}

func TestFinishGivesUpAfterThreeAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		s.finishFn = func(int) error { return errors.New("scheduler unavailable") }
		w := New(options(), s, &fakeRunner{session: &fakeSession{}}, &fakeGit{})

		runUntilFinished(t, w, s, 3)
		synctest.Wait()

		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.finishes) != 3 {
			t.Errorf("Finish attempts = %d, want exactly 3", len(s.finishes))
		}
	})
}

func TestFinishIsNotRetriedWhenLeaseLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFakeScheduler(assignment())
		s.finishFn = func(int) error { return build.ErrLeaseLost }
		w := New(options(), s, &fakeRunner{session: &fakeSession{}}, &fakeGit{})

		runUntilFinished(t, w, s, 1)
		synctest.Wait()

		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.finishes) != 1 {
			t.Errorf("Finish attempts = %d, want 1", len(s.finishes))
		}
	})
}
