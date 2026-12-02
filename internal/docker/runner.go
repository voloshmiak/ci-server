package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/voloshmiak/ci-server/internal/pipeline"
)

const (
	buildLabel      = "ci-server.build"
	workspaceTarget = "workspace"
	depsTarget      = "deps"
	keepAliveSecs   = "900"
	removeTimeout   = 30 * time.Second
	gitDirName      = ".git"
)

type Runner struct {
	cli *client.Client
}

func NewRunner() (*Runner, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return nil, fmt.Errorf("could not create docker client: %w", err)
	}
	return &Runner{cli: cli}, nil
}

func (r *Runner) Start(ctx context.Context, spec pipeline.Spec) (pipeline.Session, error) {
	if err := r.ensureImage(ctx, spec.Image, spec.Log); err != nil {
		return nil, err
	}

	created, err := r.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Config: &container.Config{
			Image:      spec.Image,
			Cmd:        []string{"sleep", keepAliveSecs},
			WorkingDir: "/" + workspaceTarget,
			Labels:     map[string]string{buildLabel: "true"},
		},
		HostConfig: &container.HostConfig{
			AutoRemove: true,
			Resources: container.Resources{
				NanoCPUs: int64(math.Round(spec.CPUs * 1e9)),
				Memory:   spec.MemoryBytes,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("could not create container from %s: %w", spec.Image, err)
	}

	s := &session{cli: r.cli, id: created.ID}

	if err := r.populate(ctx, s, spec); err != nil {
		_ = s.Close(ctx)
		return nil, err
	}
	return s, nil
}

func (r *Runner) populate(ctx context.Context, s *session, spec pipeline.Spec) error {
	if _, err := r.cli.ContainerStart(ctx, s.id, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("could not start container: %w", err)
	}

	archive, err := sourcesArchive(spec)
	if err != nil {
		return err
	}
	_, err = r.cli.CopyToContainer(ctx, s.id, client.CopyToContainerOptions{
		DestinationPath: "/",
		Content:         archive,
	})
	if err != nil {
		return fmt.Errorf("could not copy sources into container: %w", err)
	}
	return nil
}

func (r *Runner) ensureImage(ctx context.Context, image string, log io.Writer) error {
	_, err := r.cli.ImageInspect(ctx, image)
	if err == nil {
		return nil
	}
	if !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("could not inspect image %s: %w", image, err)
	}

	if log != nil {
		_, _ = fmt.Fprintf(log, "pulling %s…\n", image)
	}
	pull, err := r.cli.ImagePull(ctx, image, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("could not pull image %s: %w", image, err)
	}
	defer func() { _ = pull.Close() }()

	if err := pull.Wait(ctx); err != nil {
		return fmt.Errorf("could not pull image %s: %w", image, err)
	}
	return nil
}

func sourcesArchive(spec pipeline.Spec) (io.Reader, error) {
	for name := range spec.Deps {
		if !validDepName(name) {
			return nil, fmt.Errorf("invalid dependency name %q", name)
		}
	}

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)

	if err := addDirectory(tw, workspaceTarget, spec.Workspace); err != nil {
		return nil, err
	}

	names := slices.Sorted(maps.Keys(spec.Deps))

	if len(names) > 0 {
		if err := writeDirHeader(tw, depsTarget); err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		if err := addDirectory(tw, path.Join(depsTarget, name), spec.Deps[name]); err != nil {
			return nil, err
		}
	}

	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("could not finish archive: %w", err)
	}
	return &buf, nil
}

func validDepName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

func writeDirHeader(tw *tar.Writer, name string) error {
	err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: name + "/", Mode: 0o755})
	if err != nil {
		return fmt.Errorf("could not write archive entry %s: %w", name, err)
	}
	return nil
}

func addDirectory(tw *tar.Writer, target, hostDir string) error {
	if hostDir == "" {
		return writeDirHeader(tw, target)
	}

	return filepath.WalkDir(hostDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == gitDirName {
			return filepath.SkipDir
		}

		rel, err := filepath.Rel(hostDir, p)
		if err != nil {
			return err
		}
		name := target
		if rel != "." {
			name = path.Join(target, filepath.ToSlash(rel))
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil
		}
		return writeEntry(tw, name, p, info)
	})
}

func writeEntry(tw *tar.Writer, name, hostPath string, info fs.FileInfo) error {
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return fmt.Errorf("could not describe %s: %w", hostPath, err)
	}
	header.Name = name
	header.Uid, header.Gid = 0, 0
	header.Uname, header.Gname = "", ""
	if info.IsDir() {
		header.Name += "/"
		header.Mode |= 0o755
	}
	if err := tw.WriteHeader(header); err != nil {
		return fmt.Errorf("could not write archive entry %s: %w", name, err)
	}
	if info.IsDir() {
		return nil
	}

	return copyFile(tw, hostPath)
}

func copyFile(w io.Writer, hostPath string) error {
	f, err := os.Open(hostPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(w, f); err != nil {
		return fmt.Errorf("could not archive %s: %w", hostPath, err)
	}
	return nil
}

type session struct {
	cli  *client.Client
	id   string
	once sync.Once
	err  error
}

func (s *session) Exec(ctx context.Context, cmd []string, out io.Writer) (int, error) {
	created, err := s.cli.ExecCreate(ctx, s.id, client.ExecCreateOptions{
		AttachStdout: true,
		AttachStderr: true,
		Cmd:          cmd,
	})
	if err != nil {
		return 0, fmt.Errorf("could not create exec: %w", err)
	}

	attached, err := s.cli.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return 0, fmt.Errorf("could not attach to exec: %w", err)
	}
	defer attached.Close()

	var copyErr error
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		_, copyErr = stdcopy.StdCopy(out, out, attached.Reader)
	}()

	select {
	case <-copied:
		if copyErr != nil {
			return 0, fmt.Errorf("could not read exec output: %w", copyErr)
		}
	case <-ctx.Done():
		attached.Close()
		<-copied
		return 0, ctx.Err()
	}

	inspected, err := s.cli.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
	if err != nil {
		return 0, fmt.Errorf("could not inspect exec: %w", err)
	}
	return inspected.ExitCode, nil
}

func (s *session) Close(ctx context.Context) error {
	s.once.Do(func() {
		removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
		defer cancel()
		_, err := s.cli.ContainerRemove(removeCtx, s.id, client.ContainerRemoveOptions{Force: true})
		if err != nil && !cerrdefs.IsNotFound(err) {
			s.err = fmt.Errorf("could not remove container: %w", err)
		}
	})
	return s.err
}
