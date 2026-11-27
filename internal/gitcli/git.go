package gitcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/voloshmiak/ci-server/internal/pipeline"
)

const (
	authorName  = "ci-server"
	authorEmail = "ci@localhost"

	headTimeout = 30 * time.Second
)

var networkGuardEnv = []string{
	"GIT_TERMINAL_PROMPT=0",
	"GIT_HTTP_LOW_SPEED_LIMIT=1000",
	"GIT_HTTP_LOW_SPEED_TIME=30",
}

type Client struct{}

func New() *Client { return &Client{} }

func (c *Client) Head(ctx context.Context, repoURL, branch string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, headTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	err := run(ctx, &stdout, &stderr, "", "ls-remote", "--exit-code", "--", repoURL, "refs/heads/"+branch)
	if err != nil {
		return "", fmt.Errorf("could not read head of %s on branch %s: %w: %s", repoURL, branch, err, strings.TrimSpace(stderr.String()))
	}
	head, err := parseHead(stdout.String())
	if err != nil {
		return "", fmt.Errorf("could not read head of %s on branch %s: %w", repoURL, branch, err)
	}
	return head, nil
}

func parseHead(output string) (string, error) {
	fields := strings.Fields(output)
	if len(fields) == 0 || !isCommitHash(fields[0]) {
		return "", errors.New("answer does not start with a commit hash")
	}
	return fields[0], nil
}

func isCommitHash(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func (c *Client) Clone(ctx context.Context, src pipeline.Source, dir string, log io.Writer) error {
	if src.Commit != "" && !isCommitHash(src.Commit) {
		return fmt.Errorf("could not fetch %s: %q is not a commit hash", src.RepoURL, src.Commit)
	}
	args := []string{"clone", "--quiet"}
	if src.Branch != "" {
		args = append(args, "--branch", src.Branch)
	}
	args = append(args, "--", src.RepoURL, dir)
	if err := run(ctx, log, log, "", args...); err != nil {
		return fmt.Errorf("could not fetch %s: %w", src.RepoURL, err)
	}
	if src.Commit == "" {
		return nil
	}
	if err := run(ctx, log, log, dir, "checkout", "--quiet", "--detach", src.Commit); err != nil {
		return fmt.Errorf("could not fetch %s: %w", src.RepoURL, err)
	}
	return nil
}

func (c *Client) Init(ctx context.Context, dir string) error {
	identity := []string{"-c", "user.name=" + authorName, "-c", "user.email=" + authorEmail}
	steps := [][]string{
		{"init", "--quiet", "-b", "main"},
		{"add", "-A"},
		append(identity, "commit", "--quiet", "-m", "initial commit"),
	}
	var out bytes.Buffer
	for _, args := range steps {
		out.Reset()
		if err := run(ctx, &out, &out, dir, args...); err != nil {
			return fmt.Errorf("git %s in %s: %w: %s", strings.Join(args, " "), dir, err, strings.TrimSpace(out.String()))
		}
	}
	return nil
}

func run(ctx context.Context, stdout, stderr io.Writer, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), networkGuardEnv...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}
