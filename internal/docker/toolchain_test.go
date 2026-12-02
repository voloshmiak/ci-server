package docker

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/pipeline"
)

const toolchainBuildLimit = 20 * time.Minute

type copyGit struct{}

func (copyGit) Clone(_ context.Context, src pipeline.Source, dir string, _ io.Writer) error {
	return os.CopyFS(dir, os.DirFS(src.RepoURL))
}

type toolchainCase struct {
	name      string
	toolchain string
	wantErr   string
	steps     map[string]string
	logWant   string
}

func toolchainCases() []toolchainCase {
	passed := map[string]string{"fetch": pipeline.StatusSuccess, "detect": pipeline.StatusSuccess, "compile": pipeline.StatusSuccess, "test": pipeline.StatusSuccess}
	testFailed := map[string]string{"fetch": pipeline.StatusSuccess, "detect": pipeline.StatusSuccess, "compile": pipeline.StatusSuccess, "test": pipeline.StatusFailed}
	const failErr = "test failed: exit code"
	return []toolchainCase{
		{name: "maven-ok", toolchain: "maven", steps: passed, logWant: "Tests run: 1, Failures: 0, Errors: 0, Skipped: 0"},
		{name: "maven-fail", toolchain: "maven", wantErr: failErr, steps: testFailed, logWant: "Tests run: 1, Failures: 1, Errors: 0, Skipped: 0"},
		{name: "ant-ok", toolchain: "ant", steps: passed, logWant: "PASS addsNumbers"},
		{name: "ant-fail", toolchain: "ant", wantErr: failErr, steps: testFailed, logWant: "FAIL addsNumbers: got 5, want 6"},
		{name: "msbuild-ok", toolchain: "msbuild", steps: passed, logWant: "Passed!"},
		{name: "msbuild-fail", toolchain: "msbuild", wantErr: failErr, steps: testFailed, logWant: "Failed!"},
	}
}

func TestToolchainBuildsInContainer(t *testing.T) {
	r := testRunner(t)
	for _, tc := range toolchainCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runToolchainCase(t, r, tc)
		})
	}
}

func runToolchainCase(t *testing.T, r *Runner, tc toolchainCase) {
	t.Helper()
	repo, err := filepath.Abs(filepath.Join("testdata", tc.name))
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	steps := map[string]string{}
	env := &pipeline.Env{
		Log:     &log,
		Runner:  r,
		Git:     copyGit{},
		Workdir: t.TempDir(),
		Project: pipeline.Source{Name: tc.name, RepoURL: repo},
	}
	report := func(e pipeline.StepEvent) { steps[e.Name] = e.Status }
	t.Cleanup(func() {
		if env.Session != nil {
			_ = env.Session.Close(context.Background())
		}
	})

	err = pipeline.Default(report, toolchainBuildLimit).Execute(context.Background(), env)

	if tc.wantErr == "" && err != nil {
		t.Fatalf("Execute() error = %v\n%s", err, log.String())
	}
	if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
		t.Fatalf("Execute() error = %v, want %q\n%s", err, tc.wantErr, log.String())
	}
	if env.Toolchain.Name != tc.toolchain {
		t.Errorf("toolchain = %q, want %q", env.Toolchain.Name, tc.toolchain)
	}
	if diff := cmp.Diff(tc.steps, steps); diff != "" {
		t.Errorf("step statuses (-want +got):\n%s\n%s", diff, log.String())
	}
	if !strings.Contains(log.String(), tc.logWant) {
		t.Errorf("log does not contain %q\n%s", tc.logWant, log.String())
	}
}
