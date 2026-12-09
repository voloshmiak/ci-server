package usecase

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

const (
	welcomeProduct   = "welcome"
	goModTemplate    = "go.mod.txt"
	goModFile        = "go.mod"
	seededBranchName = "main"
	appExample       = "app"
)

type welcomeExample struct {
	name      string
	dependsOn []string
	triggered bool
}

var welcomeExamples = []welcomeExample{
	{name: "core", triggered: true},
	{name: "api", dependsOn: []string{"core"}},
	{name: "web", dependsOn: []string{"core"}},
	{name: "app", dependsOn: []string{"api", "web", "core"}},
	{name: "broken-demo", triggered: true},
}

type localRepos interface {
	Init(ctx context.Context, dir string) error
}

type dependenciesSetter interface {
	Execute(context.Context, DependencyChange) (ProjectView, error)
}

type SeedInput struct {
	Source  fs.FS
	RepoDir string
}

type buildHistory interface {
	ByProject(ctx context.Context, projectID uuid.UUID, limit int) ([]*build.Build, error)
}

type SeedWelcome struct {
	tx      TransactionProvider
	setDeps dependenciesSetter
	trigger runTrigger
	history buildHistory
	git     localRepos
}

func NewSeedWelcome(tx TransactionProvider, setDeps dependenciesSetter, trigger runTrigger, history buildHistory, git localRepos) *SeedWelcome {
	return &SeedWelcome{tx: tx, setDeps: setDeps, trigger: trigger, history: history, git: git}
}

func (s *SeedWelcome) Execute(ctx context.Context, in SeedInput) error {
	productName, err := project.NewName(welcomeProduct)
	if err != nil {
		return err
	}
	repoDir, err := filepath.Abs(in.RepoDir)
	if err != nil {
		return err
	}
	ids, err := s.existingProjects(ctx, productName)
	freshlyCreated := errors.Is(err, project.ErrNotFound)
	if freshlyCreated {
		ids, err = s.createProduct(ctx, in.Source, repoDir, productName)
	}
	if err != nil {
		return err
	}
	needsLinking := freshlyCreated
	if !needsLinking {
		if needsLinking, err = s.dependenciesMissing(ctx, ids); err != nil {
			return err
		}
	}
	if needsLinking {
		if err = s.linkDependencies(ctx, ids); err != nil {
			return err
		}
	}
	return s.triggerRuns(ctx, ids)
}

func (s *SeedWelcome) dependenciesMissing(ctx context.Context, ids map[string]uuid.UUID) (bool, error) {
	missing := false
	err := s.tx.Transact(ctx, func(a Adapters) error {
		app, err := a.Projects.ByID(ctx, ids[appExample])
		if err != nil {
			return err
		}
		missing = len(app.DependsOn()) == 0
		return nil
	})
	return missing, err
}

func (s *SeedWelcome) createProduct(ctx context.Context, source fs.FS, repoDir string, productName project.Name) (map[string]uuid.UUID, error) {
	for _, example := range welcomeExamples {
		if err := s.publishRepository(ctx, source, repoDir, example.name); err != nil {
			return nil, err
		}
	}
	return s.createProjects(ctx, productName, repoDir)
}

func (s *SeedWelcome) existingProjects(ctx context.Context, productName project.Name) (map[string]uuid.UUID, error) {
	ids := make(map[string]uuid.UUID, len(welcomeExamples))
	err := s.tx.Transact(ctx, func(a Adapters) error {
		product, err := a.Products.ByName(ctx, productName)
		if err != nil {
			return err
		}
		all, err := a.Projects.All(ctx)
		if err != nil {
			return err
		}
		clear(ids)
		for _, p := range all {
			if p.ProductID() != nil && *p.ProductID() == product.ID() {
				ids[p.Name().String()] = p.ID()
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, example := range welcomeExamples {
		if _, ok := ids[example.name]; !ok {
			return nil, fmt.Errorf("product %s exists but project %s is missing", welcomeProduct, example.name)
		}
	}
	return ids, nil
}

func (s *SeedWelcome) publishRepository(ctx context.Context, source fs.FS, repoDir, name string) error {
	target := filepath.Join(repoDir, name)
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	if err := copyExample(source, name, target); err != nil {
		return fmt.Errorf("could not copy example %s: %w", name, err)
	}
	return s.git.Init(ctx, target)
}

func copyExample(source fs.FS, name, target string) error {
	return fs.WalkDir(source, name, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative := file[len(name):]
		destination := filepath.Join(target, filepath.FromSlash(relative))
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		if path.Base(file) == goModTemplate {
			destination = filepath.Join(filepath.Dir(destination), goModFile)
		}
		data, err := fs.ReadFile(source, file)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
}

func (s *SeedWelcome) createProjects(ctx context.Context, productName project.Name, repoDir string) (map[string]uuid.UUID, error) {
	ids := make(map[string]uuid.UUID, len(welcomeExamples))
	branch, err := project.NewBranch(seededBranchName)
	if err != nil {
		return nil, err
	}
	err = s.tx.Transact(ctx, func(a Adapters) error {
		product := project.NewProduct(productName)
		if err := a.Products.Add(ctx, product); err != nil {
			return err
		}
		productID := product.ID()
		for _, example := range welcomeExamples {
			name, err := project.NewName(example.name)
			if err != nil {
				return err
			}
			url := project.NewLocalRepoURL(filepath.Join(repoDir, example.name))
			created := project.New(name, url, branch, &productID)
			if err = a.Projects.Add(ctx, created); err != nil {
				return err
			}
			ids[example.name] = created.ID()
		}
		return nil
	})
	return ids, err
}

func (s *SeedWelcome) linkDependencies(ctx context.Context, ids map[string]uuid.UUID) error {
	for _, example := range welcomeExamples {
		if len(example.dependsOn) == 0 {
			continue
		}
		deps := make([]uuid.UUID, len(example.dependsOn))
		for i, dep := range example.dependsOn {
			deps[i] = ids[dep]
		}
		if _, err := s.setDeps.Execute(ctx, DependencyChange{ProjectID: ids[example.name], DependsOn: deps}); err != nil {
			return err
		}
	}
	return nil
}

func (s *SeedWelcome) triggerRuns(ctx context.Context, ids map[string]uuid.UUID) error {
	for _, example := range welcomeExamples {
		if !example.triggered {
			continue
		}
		existing, err := s.history.ByProject(ctx, ids[example.name], 1)
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			continue
		}
		if _, err := s.trigger.Execute(ctx, RunRequest{ProjectID: ids[example.name], Cause: build.CauseWelcome}); err != nil {
			return err
		}
	}
	return nil
}
