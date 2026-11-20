package pipeline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/voloshmiak/ci-server/internal/toolchain"
)

const (
	sessionWorkdir = "/workspace"
	sessionCPUs    = 2
	sessionMemory  = 2 << 30
)

type step struct {
	name    string
	execute func(ctx context.Context, env *Env) error
}

func (s step) Name() string { return s.name }

func (s step) Execute(ctx context.Context, env *Env) error { return s.execute(ctx, env) }

func sourceDir(env *Env) string {
	return filepath.Join(env.Workdir, "src")
}

func depDir(env *Env, dep Source) string {
	return filepath.Join(env.Workdir, "deps", dep.Name)
}

func Fetch() Step {
	return step{name: "fetch", execute: func(ctx context.Context, env *Env) error {
		if err := env.Git.Clone(ctx, env.Project, sourceDir(env), env.Log); err != nil {
			return fmt.Errorf("could not fetch %s: %w", env.Project.RepoURL, err)
		}
		for _, dep := range env.Deps {
			if err := env.Git.Clone(ctx, dep, depDir(env, dep), env.Log); err != nil {
				return fmt.Errorf("could not fetch %s: %w", dep.RepoURL, err)
			}
		}
		return nil
	}}
}

func Detect() Step {
	return step{name: "detect", execute: func(_ context.Context, env *Env) error {
		tc, err := toolchain.Detect(os.DirFS(sourceDir(env)))
		if err != nil {
			return err
		}
		env.Toolchain = tc
		return nil
	}}
}

func Compile() Step {
	return commandStep("compile", func(tc toolchain.Toolchain) []string { return tc.Compile })
}

func Test() Step {
	return commandStep("test", func(tc toolchain.Toolchain) []string { return tc.Test })
}

func commandStep(name string, command func(toolchain.Toolchain) []string) Step {
	return step{name: name, execute: func(ctx context.Context, env *Env) error {
		if err := ensureSession(ctx, env); err != nil {
			return err
		}
		code, err := env.Session.Exec(ctx, inWorkdir(command(env.Toolchain)), env.Log)
		if err != nil {
			return fmt.Errorf("%s failed: %w", name, err)
		}
		if code != 0 {
			return fmt.Errorf("%s failed: exit code %d", name, code)
		}
		return nil
	}}
}

func ensureSession(ctx context.Context, env *Env) error {
	if env.Session != nil {
		return nil
	}
	deps := make(map[string]string, len(env.Deps))
	for _, dep := range env.Deps {
		deps[dep.Name] = depDir(env, dep)
	}
	session, err := env.Runner.Start(ctx, Spec{
		Image:       env.Toolchain.Image,
		Workspace:   sourceDir(env),
		Deps:        deps,
		CPUs:        sessionCPUs,
		MemoryBytes: sessionMemory,
		Log:         env.Log,
	})
	if err != nil {
		return fmt.Errorf("could not start build container: %w", err)
	}
	env.Session = session
	return nil
}

func inWorkdir(command []string) []string {
	script := "cd " + sessionWorkdir + ` && exec "$@"`
	return append([]string{"sh", "-c", script, "sh"}, command...)
}

func Default(report func(StepEvent), limit time.Duration) Step {
	steps := []Step{Fetch(), Detect(), Compile(), Test()}
	for i, s := range steps {
		steps[i] = WithReporting(WithLogging(s), report)
	}
	return WithTimeout(Sequence("build", steps...), limit)
}
