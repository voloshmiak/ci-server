package pipeline

import (
	"context"
	"io"

	"github.com/voloshmiak/ci-server/internal/toolchain"
)

type Source struct {
	Name    string
	RepoURL string
	Branch  string
	Commit  string
}

type Git interface {
	Clone(ctx context.Context, src Source, dir string, log io.Writer) error
}

type Spec struct {
	Image       string
	Workspace   string
	Deps        map[string]string
	CPUs        float64
	MemoryBytes int64
	Log         io.Writer
}

type Session interface {
	Exec(ctx context.Context, cmd []string, out io.Writer) (int, error)
	Close(ctx context.Context) error
}

type Runner interface {
	Start(ctx context.Context, spec Spec) (Session, error)
}

type Env struct {
	Log       io.Writer
	Runner    Runner
	Git       Git
	Workdir   string
	Project   Source
	Deps      []Source
	Toolchain toolchain.Toolchain
	Session   Session
}
