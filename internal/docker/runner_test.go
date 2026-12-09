package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/client"

	"github.com/voloshmiak/ci-server/internal/pipeline"
)

const testImage = "alpine:3.20"

func testRunner(t *testing.T) *Runner {
	t.Helper()
	if os.Getenv("TEST_DOCKER") != "1" {
		t.Skip("TEST_DOCKER is not set")
	}
	r, err := NewRunner()
	if err != nil {
		t.Fatalf("NewRunner() error = %v", err)
	}
	return r
}

func startSession(t *testing.T, r *Runner, spec pipeline.Spec) *session {
	t.Helper()
	spec.Image = testImage
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	s, err := r.Start(ctx, spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s.(*session)
}

func execOutput(t *testing.T, s pipeline.Session, cmd ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := s.Exec(context.Background(), cmd, &out)
	if err != nil {
		t.Fatalf("Exec(%v) error = %v", cmd, err)
	}
	return code, out.String()
}

func TestExecReturnsExitCodeAndOutput(t *testing.T) {
	s := startSession(t, testRunner(t), pipeline.Spec{})

	code, out := execOutput(t, s, "sh", "-c", "echo hi; exit 3")

	if code != 3 {
		t.Errorf("exit code = %d, want 3", code)
	}
	if strings.TrimSpace(out) != "hi" {
		t.Errorf("output = %q, want %q", out, "hi")
	}
}

func TestWorkspaceAndDepsAreCopied(t *testing.T) {
	workspace := t.TempDir()
	dep := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "main.txt"), []byte("main"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "sub", "run.sh"), []byte("#!/bin/sh\necho ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".git", "HEAD"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dep, "core.txt"), []byte("core"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := startSession(t, testRunner(t), pipeline.Spec{Workspace: workspace, Deps: map[string]string{"core": dep}})

	_, out := execOutput(t, s, "sh", "-c", "cat /workspace/main.txt /deps/core/core.txt; sh /workspace/sub/run.sh; test -e /workspace/.git && echo hasgit")

	if out != "maincoreran\n" {
		t.Errorf("output = %q, want %q", out, "maincoreran\n")
	}
}

func TestContainerHasNoDockerSocket(t *testing.T) {
	s := startSession(t, testRunner(t), pipeline.Spec{})

	code, _ := execOutput(t, s, "test", "-e", "/var/run/docker.sock")

	if code == 0 {
		t.Error("docker.sock exists in the container")
	}
}

func TestLimitsApplied(t *testing.T) {
	r := testRunner(t)
	s := startSession(t, r, pipeline.Spec{CPUs: 1.5, MemoryBytes: 256 << 20})

	res, err := r.cli.ContainerInspect(context.Background(), s.id, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatalf("ContainerInspect() error = %v", err)
	}

	if got := res.Container.HostConfig.NanoCPUs; got != 1_500_000_000 {
		t.Errorf("NanoCPUs = %d, want 1500000000", got)
	}
	if got := res.Container.HostConfig.Memory; got != 256<<20 {
		t.Errorf("Memory = %d, want %d", got, 256<<20)
	}
	if len(res.Container.HostConfig.Binds) != 0 {
		t.Errorf("Binds = %v, want none", res.Container.HostConfig.Binds)
	}
}

func buildContainerCount(t *testing.T, r *Runner, id string) int {
	t.Helper()
	filters := make(client.Filters).Add("label", "ci-server.build=true").Add("id", id)
	res, err := r.cli.ContainerList(context.Background(), client.ContainerListOptions{All: true, Filters: filters})
	if err != nil {
		t.Fatalf("ContainerList() error = %v", err)
	}
	return len(res.Items)
}

func TestCloseRemovesContainer(t *testing.T) {
	r := testRunner(t)
	s := startSession(t, r, pipeline.Spec{})
	if got := buildContainerCount(t, r, s.id); got != 1 {
		t.Fatalf("containers before Close = %d, want 1", got)
	}

	if err := s.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}

	if got := buildContainerCount(t, r, s.id); got != 0 {
		t.Errorf("containers after Close = %d, want 0", got)
	}
}

func TestContextCancelStopsExec(t *testing.T) {
	s := startSession(t, testRunner(t), pipeline.Spec{})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(500*time.Millisecond, cancel)

	started := time.Now()
	_, err := s.Exec(ctx, []string{"sleep", "60"}, &bytes.Buffer{})

	if err == nil {
		t.Error("Exec() error = nil, want context error")
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("Exec() took %v after cancel", elapsed)
	}

	cancelled, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if err := s.Close(cancelled); err != nil {
		t.Errorf("Close() with cancelled context error = %v", err)
	}
}

func TestSourcesArchivePreservesModesAndSkipsGit(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".git", "HEAD"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(workspace, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	want := mustStat(t, script).Mode().Perm()

	archive, err := sourcesArchive(pipeline.Spec{Workspace: workspace})
	if err != nil {
		t.Fatalf("sourcesArchive() error = %v", err)
	}

	modes := map[string]os.FileMode{}
	tr := tar.NewReader(archive)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		modes[h.Name] = os.FileMode(h.Mode).Perm()
	}
	if got, ok := modes["workspace/run.sh"]; !ok || got != want {
		t.Errorf("mode of run.sh = %v (present %v), want %v", got, ok, want)
	}
	for name := range modes {
		if strings.Contains(name, ".git") {
			t.Errorf("archive contains %s", name)
		}
	}
}

func mustStat(t *testing.T, p string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

type lateWriter struct {
	mu       sync.Mutex
	finished bool
	late     bool
}

func (w *lateWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.finished {
		w.late = true
	}
	return len(p), nil
}

func (w *lateWriter) finish() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.finished = true
}

func TestCancelledExecDoesNotWriteAfterReturn(t *testing.T) {
	s := startSession(t, testRunner(t), pipeline.Spec{})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(time.Second, cancel)
	w := &lateWriter{}

	_, _ = s.Exec(ctx, []string{"sh", "-c", "while true; do echo x; sleep 0.05; done"}, w)
	w.finish()
	time.Sleep(500 * time.Millisecond)

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.late {
		t.Error("output written after Exec returned")
	}
}

func TestStartReportsPullFailure(t *testing.T) {
	r := testRunner(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	var log bytes.Buffer

	_, err := r.Start(ctx, pipeline.Spec{Image: "ci-server-does-not-exist:0", Log: &log})

	if err == nil || !strings.Contains(err.Error(), "pull image ci-server-does-not-exist:0") {
		t.Errorf("Start() error = %v, want pull failure naming the image", err)
	}
	if want := "pulling ci-server-does-not-exist:0…\n"; log.String() != want {
		t.Errorf("log = %q, want %q", log.String(), want)
	}
}

func TestSourcesArchiveRejectsBadDepNames(t *testing.T) {
	for _, name := range []string{"", "..", "a/b", `a\b`} {
		_, err := sourcesArchive(pipeline.Spec{Deps: map[string]string{name: t.TempDir()}})
		if err == nil {
			t.Errorf("sourcesArchive() with dep %q: error = nil", name)
		}
	}
}
