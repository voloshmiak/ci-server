package pipeline

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/toolchain"
)

type stepFunc struct {
	name string
	run  func(ctx context.Context, env *Env) error
}

func (s stepFunc) Name() string { return s.name }

func (s stepFunc) Execute(ctx context.Context, env *Env) error { return s.run(ctx, env) }

type fakeSession struct {
	cmds   [][]string
	exit   int
	closed bool
}

func (s *fakeSession) Exec(_ context.Context, cmd []string, out io.Writer) (int, error) {
	s.cmds = append(s.cmds, cmd)
	_, _ = io.WriteString(out, "ran\n")
	return s.exit, nil
}

func (s *fakeSession) Close(context.Context) error {
	s.closed = true
	return nil
}

type fakeRunner struct {
	session *fakeSession
	specs   []Spec
}

func (r *fakeRunner) Start(_ context.Context, spec Spec) (Session, error) {
	r.specs = append(r.specs, spec)
	return r.session, nil
}

type fakeGit struct {
	dirs  []string
	files map[string]string
	err   error
}

func (g *fakeGit) Clone(_ context.Context, _ Source, dir string, _ io.Writer) error {
	g.dirs = append(g.dirs, dir)
	if g.err != nil {
		return g.err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, content := range g.files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func ok(name string) Step {
	return stepFunc{name: name, run: func(context.Context, *Env) error { return nil }}
}

func newEnv(t *testing.T) (*Env, *bytes.Buffer) {
	t.Helper()
	log := &bytes.Buffer{}
	return &Env{
		Log:     log,
		Workdir: t.TempDir(),
		Project: Source{Name: "app", RepoURL: "https://example.com/app.git", Branch: "main", Commit: "abc"},
		Deps:    []Source{{Name: "core", RepoURL: "https://example.com/core.git", Branch: "main", Commit: "def"}},
	}, log
}

func TestSequenceStopsOnFirstFailure(t *testing.T) {
	var ran []string
	record := func(name string, err error) Step {
		return stepFunc{name: name, run: func(context.Context, *Env) error {
			ran = append(ran, name)
			return err
		}}
	}
	boom := errors.New("boom")
	seq := Sequence("build", record("a", nil), record("b", boom), record("c", nil))
	err := seq.Execute(context.Background(), &Env{})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if diff := cmp.Diff([]string{"a", "b"}, ran); diff != "" {
		t.Fatal(diff)
	}
	if seq.Name() != "build" {
		t.Fatalf("name = %s", seq.Name())
	}
}

func TestWithTimeoutReturnsErrTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		blocked := stepFunc{name: "slow", run: func(ctx context.Context, _ *Env) error {
			<-ctx.Done()
			return ctx.Err()
		}}
		start := time.Now()
		err := WithTimeout(blocked, 10*time.Minute).Execute(context.Background(), &Env{})
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("err = %v", err)
		}
		if elapsed := time.Since(start); elapsed != 10*time.Minute {
			t.Errorf("step interrupted after %v, want 10m", elapsed)
		}
	})
}

func TestWithTimeoutPassesThroughStepError(t *testing.T) {
	boom := errors.New("boom")
	step := stepFunc{name: "x", run: func(context.Context, *Env) error { return boom }}
	err := WithTimeout(step, time.Minute).Execute(context.Background(), &Env{})
	if !errors.Is(err, boom) || errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v", err)
	}
}

func TestWithLoggingWritesStepBoundaries(t *testing.T) {
	env, log := newEnv(t)
	if err := WithLogging(ok("compile")).Execute(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	out := log.String()
	if !strings.Contains(out, "==> compile\n") || !strings.Contains(out, "<== compile ok (") {
		t.Fatalf("log = %q", out)
	}

	env, log = newEnv(t)
	failing := stepFunc{name: "test", run: func(context.Context, *Env) error { return errors.New("boom") }}
	if err := WithLogging(failing).Execute(context.Background(), env); err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(log.String(), "<== test failed: boom\n") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestWithReportingEmitsRunningThenResult(t *testing.T) {
	var events []StepEvent
	report := func(e StepEvent) { events = append(events, e) }
	if err := WithReporting(ok("fetch"), report).Execute(context.Background(), &Env{}); err != nil {
		t.Fatal(err)
	}
	failing := stepFunc{name: "test", run: func(context.Context, *Env) error { return errors.New("boom") }}
	_ = WithReporting(failing, report).Execute(context.Background(), &Env{})
	var got []string
	for _, e := range events {
		got = append(got, e.Name+":"+e.Status)
	}
	want := []string{"fetch:running", "fetch:success", "test:running", "test:failed"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatal(diff)
	}
	if events[0].StartedAt.IsZero() {
		t.Fatal("running event has no start time")
	}
}

func TestCompileFailsOnNonZeroExit(t *testing.T) {
	env, _ := newEnv(t)
	session := &fakeSession{exit: 2}
	env.Runner = &fakeRunner{session: session}
	env.Toolchain = toolchain.Toolchain{Name: "go", Image: "golang:1.27-alpine", Compile: []string{"go", "build", "./..."}}
	err := Compile().Execute(context.Background(), env)
	if err == nil || !strings.Contains(err.Error(), "exit code 2") {
		t.Fatalf("err = %v", err)
	}
	if err.Error() != "compile failed: exit code 2" {
		t.Fatalf("err = %v", err)
	}
}

func TestCompileStartsSessionOnce(t *testing.T) {
	env, _ := newEnv(t)
	runner := &fakeRunner{session: &fakeSession{}}
	env.Runner = runner
	env.Toolchain = toolchain.Toolchain{Image: "img", Compile: []string{"c"}, Test: []string{"t"}}
	for _, step := range []Step{Compile(), Test()} {
		if err := step.Execute(context.Background(), env); err != nil {
			t.Fatal(err)
		}
	}
	if len(runner.specs) != 1 {
		t.Fatalf("starts = %d", len(runner.specs))
	}
	spec := runner.specs[0]
	if spec.Image != "img" || spec.CPUs != 2 || spec.MemoryBytes != 2<<30 {
		t.Fatalf("spec = %+v", spec)
	}
	if spec.Log != env.Log {
		t.Fatalf("spec log = %v, want the build log", spec.Log)
	}
	if runner.session.closed {
		t.Fatal("steps must not close the session")
	}
	if len(runner.session.cmds) != 2 {
		t.Fatalf("cmds = %v", runner.session.cmds)
	}
}

func TestFetchClonesProjectAndDeps(t *testing.T) {
	env, _ := newEnv(t)
	git := &fakeGit{files: map[string]string{"go.mod": "module x"}}
	env.Git = git
	if err := Fetch().Execute(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(env.Workdir, "src"), filepath.Join(env.Workdir, "deps", "core")}
	if diff := cmp.Diff(want, git.dirs); diff != "" {
		t.Fatal(diff)
	}
}

func TestFetchErrorNamesRepository(t *testing.T) {
	env, _ := newEnv(t)
	env.Git = &fakeGit{err: errors.New("denied")}
	err := Fetch().Execute(context.Background(), env)
	if err == nil || !strings.Contains(err.Error(), "could not fetch https://example.com/app.git") {
		t.Fatalf("err = %v", err)
	}
}

func TestDefaultRunsAllStepsInOrder(t *testing.T) {
	env, log := newEnv(t)
	env.Git = &fakeGit{files: map[string]string{"go.mod": "module x"}}
	env.Runner = &fakeRunner{session: &fakeSession{}}
	var events []StepEvent
	step := Default(func(e StepEvent) { events = append(events, e) }, time.Minute)
	if err := step.Execute(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	var started []string
	for _, e := range events {
		if e.Status == "running" {
			started = append(started, e.Name)
		}
	}
	if diff := cmp.Diff([]string{"fetch", "detect", "compile", "test"}, started); diff != "" {
		t.Fatal(diff)
	}
	if !strings.Contains(log.String(), "==> fetch") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestDefaultReportsUnknownToolchain(t *testing.T) {
	env, log := newEnv(t)
	env.Git = &fakeGit{}
	runner := &fakeRunner{session: &fakeSession{}}
	env.Runner = runner
	err := Default(func(StepEvent) {}, time.Minute).Execute(context.Background(), env)
	if !errors.Is(err, toolchain.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(log.String(), "no go.mod, pom.xml, build.xml") {
		t.Fatalf("log = %q", log.String())
	}
	if len(runner.specs) != 0 {
		t.Fatal("runner started")
	}
}

func TestLimitWriterTruncates(t *testing.T) {
	var buf bytes.Buffer
	w := NewLimitWriter(&buf, 10)
	for _, chunk := range []string{"0123456", "789abcdef", "more"} {
		n, err := w.Write([]byte(chunk))
		if err != nil || n != len(chunk) {
			t.Fatalf("n = %d err = %v", n, err)
		}
	}
	got := buf.String()
	if !strings.HasPrefix(got, "0123456789") {
		t.Fatalf("got = %q", got)
	}
	if strings.Count(got, build.TruncatedMarker) != 1 || !strings.HasSuffix(got, build.TruncatedMarker) {
		t.Fatalf("got = %q", got)
	}
	if len(got) != 10+len(build.TruncatedMarker) {
		t.Fatalf("len = %d", len(got))
	}
}
