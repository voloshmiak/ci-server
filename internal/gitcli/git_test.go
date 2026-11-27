package gitcli_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voloshmiak/ci-server/internal/gitcli"
	"github.com/voloshmiak/ci-server/internal/pipeline"
)

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not in PATH")
	}
}

func commitFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	git := gitcli.New()
	if err := git.Init(t.Context(), dir); err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	return headOf(t, dir)
}

func headOf(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("rev-parse error: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func TestHead(t *testing.T) {
	requireGit(t)
	repo := t.TempDir()
	want := commitFile(t, repo, "a.txt", "one")
	git := gitcli.New()

	got, err := git.Head(t.Context(), repo, "main")
	if err != nil {
		t.Fatalf("Head() error: %v", err)
	}
	if got != want {
		t.Errorf("Head() = %q, want %q", got, want)
	}

	_, err = git.Head(t.Context(), repo, "nope")
	if err == nil {
		t.Fatal("Head() on a missing branch returned nil error")
	}
	if !strings.Contains(err.Error(), "nope") || !strings.Contains(err.Error(), repo) {
		t.Errorf("Head() error = %q, want url and branch", err)
	}
}

func TestCloneChecksOutPinnedCommit(t *testing.T) {
	requireGit(t)
	repo := t.TempDir()
	first := commitFile(t, repo, "a.txt", "one")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two"), 0o644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	if err := gitcli.New().Init(t.Context(), repo); err != nil {
		t.Fatalf("second Init() error: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "clone")
	var log bytes.Buffer

	err := gitcli.New().Clone(t.Context(), pipeline.Source{RepoURL: repo, Branch: "main", Commit: first}, dir, &log)
	if err != nil {
		t.Fatalf("Clone() error: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if string(got) != "one" {
		t.Errorf("a.txt = %q, want pinned content %q", got, "one")
	}
}

func TestCloneWithoutBranch(t *testing.T) {
	requireGit(t)
	repo := t.TempDir()
	commit := commitFile(t, repo, "a.txt", "one")
	dir := filepath.Join(t.TempDir(), "clone")

	err := gitcli.New().Clone(t.Context(), pipeline.Source{RepoURL: repo, Commit: commit}, dir, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("Clone() error: %v", err)
	}
	if got := headOf(t, dir); got != commit {
		t.Errorf("HEAD = %q, want %q", got, commit)
	}
}

func TestCloneFailureNamesURL(t *testing.T) {
	requireGit(t)
	missing := filepath.Join(t.TempDir(), "missing")

	err := gitcli.New().Clone(t.Context(), pipeline.Source{RepoURL: missing, Branch: "main"}, filepath.Join(t.TempDir(), "x"), &bytes.Buffer{})
	if err == nil {
		t.Fatal("Clone() of a missing repository returned nil error")
	}
	if want := "could not fetch " + missing; !strings.Contains(err.Error(), want) {
		t.Errorf("Clone() error = %q, want it to contain %q", err, want)
	}
}

func TestCloneRejectsNonHashCommit(t *testing.T) {
	requireGit(t)
	repo := t.TempDir()
	commitFile(t, repo, "a.txt", "one")

	err := gitcli.New().Clone(t.Context(), pipeline.Source{RepoURL: repo, Branch: "main", Commit: "--help"}, filepath.Join(t.TempDir(), "x"), &bytes.Buffer{})
	if err == nil {
		t.Fatal("Clone() with a non-hash commit returned nil error")
	}
}

func TestHeadStopsOnCanceledContext(t *testing.T) {
	requireGit(t)
	repo := t.TempDir()
	commitFile(t, repo, "a.txt", "one")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := gitcli.New().Head(ctx, repo, "main"); err == nil {
		t.Fatal("Head() with a canceled context returned nil error")
	}
}
