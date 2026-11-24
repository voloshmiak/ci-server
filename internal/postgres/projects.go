package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/voloshmiak/ci-server/internal/project"
)

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type Projects struct{ sql sqlExecutor }

type transactionProjects struct{ *Projects }

func NewProjects(db *Database) *Projects { return &Projects{sql: db.pool} }

const selectProjects = `SELECT p.id, p.name, p.repo_url, p.branch, p.product_id, p.last_seen_commit, p.last_poll_error, p.created_at,
		array_to_string(ARRAY(SELECT d.depends_on_id::text FROM project_dependencies d WHERE d.project_id = p.id ORDER BY d.depends_on_id), ',')
	FROM projects p`

func (ps *Projects) ByID(ctx context.Context, id uuid.UUID) (*project.Project, error) {
	query := selectProjects + ` WHERE p.id = $1`

	p, err := scanProject(ps.sql.QueryRowContext(ctx, query, id.String()))
	if err != nil && !errors.Is(err, project.ErrNotFound) {
		return nil, fmt.Errorf("select project by id: %w", err)
	}
	return p, err
}

func (ps *Projects) All(ctx context.Context) ([]*project.Project, error) {
	query := selectProjects + ` ORDER BY p.name`

	rows, err := ps.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("select projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var projects []*project.Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		projects = append(projects, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return projects, nil
}

func (ps *Projects) Graph(ctx context.Context) (*project.Graph, error) {
	projects, err := ps.All(ctx)
	if err != nil {
		return nil, err
	}
	return project.NewGraph(projects), nil
}

func (ps *transactionProjects) Graph(ctx context.Context) (*project.Graph, error) {
	lockQuery := `SELECT pg_advisory_xact_lock(hashtext('project_graph'))`

	if _, err := ps.sql.ExecContext(ctx, lockQuery); err != nil {
		return nil, fmt.Errorf("lock project graph: %w", err)
	}
	return ps.Projects.Graph(ctx)
}

func (ps *transactionProjects) Add(ctx context.Context, p *project.Project) error {
	query := `INSERT INTO projects (id, name, repo_url, branch, product_id, last_seen_commit, last_poll_error, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	s := p.Snapshot()
	_, err := ps.sql.ExecContext(ctx, query,
		s.ID.String(),
		s.Name.String(),
		s.RepoURL.String(),
		s.Branch.String(),
		nullableUUID(s.ProductID),
		s.LastSeenCommit,
		s.LastPollError,
		s.CreatedAt,
	)
	if err != nil {
		if isConstraintViolation(err, uniqueViolation, projectNameConstraint) {
			return project.ErrNameTaken
		}
		return fmt.Errorf("insert project: %w", err)
	}
	return nil
}

func (ps *transactionProjects) SaveDependencies(ctx context.Context, p *project.Project) error {
	deleteQuery := `DELETE FROM project_dependencies WHERE project_id = $1`
	insertQuery := `INSERT INTO project_dependencies (project_id, depends_on_id) VALUES ($1, $2)`

	if _, err := ps.sql.ExecContext(ctx, deleteQuery, p.ID().String()); err != nil {
		return fmt.Errorf("delete project dependencies: %w", err)
	}
	for _, dep := range p.DependsOn() {
		if _, err := ps.sql.ExecContext(ctx, insertQuery, p.ID().String(), dep.String()); err != nil {
			return fmt.Errorf("insert project dependency: %w", err)
		}
	}
	return nil
}

func (ps *transactionProjects) UpdateByID(ctx context.Context, id uuid.UUID, update project.Update) (*project.Project, error) {
	lockQuery := `SELECT id FROM projects WHERE id = $1 FOR UPDATE`
	updateQuery := `UPDATE projects SET name = $1, repo_url = $2, branch = $3, product_id = $4,
		last_seen_commit = $5, last_poll_error = $6 WHERE id = $7`

	var lockedID string
	if err := ps.sql.QueryRowContext(ctx, lockQuery, id.String()).Scan(&lockedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, project.ErrNotFound
		}
		return nil, fmt.Errorf("lock project for update: %w", err)
	}

	p, err := ps.ByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err = update(p); err != nil {
		return nil, err
	}

	s := p.Snapshot()
	_, err = ps.sql.ExecContext(ctx, updateQuery,
		s.Name.String(),
		s.RepoURL.String(),
		s.Branch.String(),
		nullableUUID(s.ProductID),
		s.LastSeenCommit,
		s.LastPollError,
		s.ID.String(),
	)
	if err != nil {
		if isConstraintViolation(err, uniqueViolation, projectNameConstraint) {
			return nil, project.ErrNameTaken
		}
		return nil, fmt.Errorf("update project: %w", err)
	}
	return p, nil
}

func (ps *transactionProjects) Remove(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM projects WHERE id = $1`

	res, err := ps.sql.ExecContext(ctx, query, id.String())
	if err != nil {
		if isConstraintViolation(err, foreignKeyViolation, dependsOnConstraint) {
			return project.ErrHasDependents
		}
		return fmt.Errorf("delete project: %w", err)
	}
	count, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("count deleted projects: %w", err)
	}
	if count == 0 {
		return project.ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanProject(row rowScanner) (*project.Project, error) {
	var (
		rawID, name, repoURL, branch, lastSeenCommit, lastPollError, rawDeps string
		rawProductID                                                         sql.NullString
		createdAt                                                            time.Time
	)
	err := row.Scan(&rawID, &name, &repoURL, &branch, &rawProductID, &lastSeenCommit, &lastPollError, &createdAt, &rawDeps)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, project.ErrNotFound
		}
		return nil, err
	}

	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("restore project id: %w", err)
	}
	var productID *uuid.UUID
	if rawProductID.Valid {
		parsed, err := uuid.Parse(rawProductID.String)
		if err != nil {
			return nil, fmt.Errorf("restore project product id: %w", err)
		}
		productID = &parsed
	}
	var dependsOn []uuid.UUID
	if rawDeps != "" {
		for raw := range strings.SplitSeq(rawDeps, ",") {
			dep, err := uuid.Parse(raw)
			if err != nil {
				return nil, fmt.Errorf("restore project dependency: %w", err)
			}
			dependsOn = append(dependsOn, dep)
		}
	}

	return project.Restore(project.Snapshot{
		ID:             id,
		Name:           project.RestoreName(name),
		RepoURL:        project.RestoreRepoURL(repoURL),
		Branch:         project.RestoreBranch(branch),
		ProductID:      productID,
		DependsOn:      dependsOn,
		LastSeenCommit: lastSeenCommit,
		LastPollError:  lastPollError,
		CreatedAt:      createdAt,
	}), nil
}

func nullableUUID(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

const (
	uniqueViolation       = "23505"
	foreignKeyViolation   = "23503"
	projectNameConstraint = "projects_name_key"
	productNameConstraint = "products_name_key"
	dependsOnConstraint   = "project_dependencies_depends_on_id_fkey"
)

func isConstraintViolation(err error, code, constraint string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return false
	}
	return pgErr.Code == code && pgErr.ConstraintName == constraint
}
