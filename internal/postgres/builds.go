package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type Builds struct{ sql sqlExecutor }

type transactionBuilds struct{ *Builds }

func NewBuilds(db *Database) *Builds { return &Builds{sql: db.pool} }

const selectBuilds = `SELECT b.id, b.run_id, b.project_id, b.project_name, b.repo_url, b.branch, b.status, b.commit, b.reason,
		b.worker_id, b.heartbeat_at, b.queued_at, b.started_at, b.finished_at,
		COALESCE((SELECT json_agg(json_build_object('project_id', d.project_id, 'name', d.name, 'repo_url', d.repo_url, 'commit', d.commit) ORDER BY d.name)
			FROM build_dependencies d WHERE d.build_id = b.id), '[]'::json)
	FROM builds b`

const nextLeasableFilter = ` WHERE b.status = 'queued'
	AND NOT EXISTS (SELECT 1 FROM builds running WHERE running.project_id = b.project_id AND running.status = 'running')
	AND NOT EXISTS (
		SELECT 1 FROM build_dependencies d
		JOIN builds dependency ON dependency.run_id = b.run_id AND dependency.project_id = d.project_id
		WHERE d.build_id = b.id AND dependency.status <> 'success')
	ORDER BY b.queued_at, b.id
	LIMIT 1
	FOR UPDATE OF b SKIP LOCKED`

func (bs *Builds) ByID(ctx context.Context, id uuid.UUID) (*build.Build, error) {
	query := selectBuilds + ` WHERE b.id = $1`

	b, err := scanBuild(bs.sql.QueryRowContext(ctx, query, id.String()))
	if err != nil && !errors.Is(err, build.ErrNotFound) {
		return nil, fmt.Errorf("select build by id: %w", err)
	}
	return b, err
}

func (bs *Builds) ByProject(ctx context.Context, projectID uuid.UUID, limit int) ([]*build.Build, error) {
	query := selectBuilds + ` WHERE b.project_id = $1 ORDER BY b.queued_at DESC, b.id DESC LIMIT $2`

	builds, err := bs.queryBuilds(ctx, query, projectID.String(), limit)
	if err != nil {
		return nil, fmt.Errorf("select builds by project: %w", err)
	}
	return builds, nil
}

func (bs *Builds) RunCauses(ctx context.Context, runIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	query := `SELECT id, cause FROM runs WHERE id = ANY($1::uuid[])`

	ids := make([]string, len(runIDs))
	for i, id := range runIDs {
		ids[i] = id.String()
	}
	rows, err := bs.sql.QueryContext(ctx, query, "{"+strings.Join(ids, ",")+"}")
	if err != nil {
		return nil, fmt.Errorf("select run causes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	causes := make(map[uuid.UUID]string, len(runIDs))
	for rows.Next() {
		var rawID, cause string
		if err := rows.Scan(&rawID, &cause); err != nil {
			return nil, fmt.Errorf("scan run cause: %w", err)
		}
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, fmt.Errorf("restore run id: %w", err)
		}
		causes[id] = cause
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate run causes: %w", err)
	}
	return causes, nil
}

func (bs *Builds) Steps(ctx context.Context, buildID uuid.UUID) ([]build.Step, error) {
	query := `SELECT name, status, started_at, duration_ms FROM build_steps WHERE build_id = $1 ORDER BY started_at NULLS LAST, name`

	rows, err := bs.sql.QueryContext(ctx, query, buildID.String())
	if err != nil {
		return nil, fmt.Errorf("select build steps: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var steps []build.Step
	for rows.Next() {
		var (
			s          build.Step
			startedAt  sql.NullTime
			durationMS int64
		)
		if err := rows.Scan(&s.Name, &s.Status, &startedAt, &durationMS); err != nil {
			return nil, fmt.Errorf("scan build step: %w", err)
		}
		s.StartedAt = startedAt.Time
		s.Duration = time.Duration(durationMS) * time.Millisecond
		steps = append(steps, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate build steps: %w", err)
	}
	return steps, nil
}

func (bs *Builds) Logs(ctx context.Context, buildID uuid.UUID, afterSeq int) ([]build.LogChunk, error) {
	query := `SELECT seq, text FROM build_logs WHERE build_id = $1 AND seq > $2 ORDER BY seq`

	rows, err := bs.sql.QueryContext(ctx, query, buildID.String(), afterSeq)
	if err != nil {
		return nil, fmt.Errorf("select build logs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var chunks []build.LogChunk
	for rows.Next() {
		var c build.LogChunk
		if err := rows.Scan(&c.Seq, &c.Text); err != nil {
			return nil, fmt.Errorf("scan build log: %w", err)
		}
		chunks = append(chunks, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate build logs: %w", err)
	}
	return chunks, nil
}

func (bs *Builds) LatestByProject(ctx context.Context) (map[uuid.UUID]build.Status, error) {
	query := `SELECT DISTINCT ON (project_id) project_id, status FROM builds ORDER BY project_id, queued_at DESC, id DESC`

	rows, err := bs.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("select latest build statuses: %w", err)
	}
	defer func() { _ = rows.Close() }()

	statuses := make(map[uuid.UUID]build.Status)
	for rows.Next() {
		var rawID, status string
		if err := rows.Scan(&rawID, &status); err != nil {
			return nil, fmt.Errorf("scan latest build status: %w", err)
		}
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, fmt.Errorf("restore project id: %w", err)
		}
		statuses[id] = build.Status(status)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest build statuses: %w", err)
	}
	return statuses, nil
}

func (bs *Builds) queryBuilds(ctx context.Context, query string, args ...any) ([]*build.Build, error) {
	rows, err := bs.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var builds []*build.Build
	for rows.Next() {
		b, err := scanBuild(rows)
		if err != nil {
			return nil, fmt.Errorf("scan build: %w", err)
		}
		builds = append(builds, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate builds: %w", err)
	}
	return builds, nil
}

func (bs *transactionBuilds) AddRun(ctx context.Context, run build.Run, builds []*build.Build) error {
	runQuery := `INSERT INTO runs (id, initiator_id, cause, created_at) VALUES ($1, $2, $3, $4)`
	buildQuery := `INSERT INTO builds (id, run_id, project_id, project_name, repo_url, branch, status, commit, reason, worker_id,
			heartbeat_at, queued_at, started_at, finished_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`
	depQuery := `INSERT INTO build_dependencies (build_id, project_id, name, repo_url, commit) VALUES ($1, $2, $3, $4, $5)`

	_, err := bs.sql.ExecContext(ctx, runQuery, run.ID.String(), run.InitiatorID.String(), run.Cause, run.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert run: %w", err)
	}
	for _, b := range builds {
		s := b.Snapshot()
		_, err := bs.sql.ExecContext(ctx, buildQuery,
			s.ID.String(), s.RunID.String(), s.ProjectID.String(), s.ProjectName, s.RepoURL, s.Branch, string(s.Status),
			s.Commit, s.Reason, s.WorkerID, s.HeartbeatAt, s.QueuedAt, s.StartedAt, s.FinishedAt,
		)
		if err != nil {
			return fmt.Errorf("insert build: %w", err)
		}
		for _, dep := range s.Deps {
			_, err := bs.sql.ExecContext(ctx, depQuery, s.ID.String(), dep.ProjectID.String(), dep.Name, dep.RepoURL, dep.Commit)
			if err != nil {
				return fmt.Errorf("insert build dependency: %w", err)
			}
		}
	}
	return nil
}

func (bs *transactionBuilds) NextLeasable(ctx context.Context) (*build.Build, error) {
	lockQuery := `SELECT pg_advisory_xact_lock(hashtext('build_lease'))`
	query := selectBuilds + nextLeasableFilter

	if _, err := bs.sql.ExecContext(ctx, lockQuery); err != nil {
		return nil, fmt.Errorf("lock build lease: %w", err)
	}
	b, err := scanBuild(bs.sql.QueryRowContext(ctx, query))
	if errors.Is(err, build.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("select next leasable build: %w", err)
	}
	return b, nil
}

func (bs *transactionBuilds) UpdateByID(ctx context.Context, id uuid.UUID, update build.Update) (*build.Build, error) {
	lockQuery := selectBuilds + ` WHERE b.id = $1 FOR UPDATE OF b`
	updateQuery := `UPDATE builds SET status = $1, commit = $2, reason = $3, worker_id = $4,
		heartbeat_at = $5, started_at = $6, finished_at = $7 WHERE id = $8`

	b, err := scanBuild(bs.sql.QueryRowContext(ctx, lockQuery, id.String()))
	if err != nil {
		if errors.Is(err, build.ErrNotFound) {
			return nil, err
		}
		return nil, fmt.Errorf("lock build for update: %w", err)
	}

	if err = update(b); err != nil {
		return nil, err
	}

	s := b.Snapshot()
	_, err = bs.sql.ExecContext(ctx, updateQuery,
		string(s.Status), s.Commit, s.Reason, s.WorkerID, s.HeartbeatAt, s.StartedAt, s.FinishedAt, s.ID.String(),
	)
	if err != nil {
		return nil, fmt.Errorf("update build: %w", err)
	}
	return b, nil
}

func (bs *transactionBuilds) QueuedInRun(ctx context.Context, runID uuid.UUID) ([]*build.Build, error) {
	query := selectBuilds + ` WHERE b.run_id = $1 AND b.status = 'queued' ORDER BY b.queued_at, b.id`

	builds, err := bs.queryBuilds(ctx, query, runID.String())
	if err != nil {
		return nil, fmt.Errorf("select queued builds in run: %w", err)
	}
	return builds, nil
}

func (bs *transactionBuilds) Running(ctx context.Context) ([]*build.Build, error) {
	query := selectBuilds + ` WHERE b.status = 'running' ORDER BY b.queued_at, b.id`

	builds, err := bs.queryBuilds(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("select running builds: %w", err)
	}
	return builds, nil
}

func (bs *transactionBuilds) HasActive(ctx context.Context, projectID uuid.UUID) (bool, error) {
	query := `SELECT EXISTS (SELECT 1 FROM builds WHERE project_id = $1 AND status IN ('queued', 'running'))`

	var active bool
	if err := bs.sql.QueryRowContext(ctx, query, projectID.String()).Scan(&active); err != nil {
		return false, fmt.Errorf("select active builds: %w", err)
	}
	return active, nil
}

func (bs *transactionBuilds) LastSuccessCommits(ctx context.Context) (map[uuid.UUID]string, error) {
	query := `SELECT DISTINCT ON (project_id) project_id, commit FROM builds WHERE status = 'success'
		ORDER BY project_id, finished_at DESC, id DESC`

	rows, err := bs.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("select last success commits: %w", err)
	}
	defer func() { _ = rows.Close() }()

	commits := make(map[uuid.UUID]string)
	for rows.Next() {
		var rawID, commit string
		if err := rows.Scan(&rawID, &commit); err != nil {
			return nil, fmt.Errorf("scan last success commit: %w", err)
		}
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, fmt.Errorf("restore project id: %w", err)
		}
		commits[id] = commit
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate last success commits: %w", err)
	}
	return commits, nil
}

func (bs *transactionBuilds) SaveStep(ctx context.Context, buildID uuid.UUID, s build.Step) error {
	query := `INSERT INTO build_steps (build_id, name, status, started_at, duration_ms) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (build_id, name) DO UPDATE SET status = EXCLUDED.status, started_at = EXCLUDED.started_at, duration_ms = EXCLUDED.duration_ms`

	var startedAt any
	if !s.StartedAt.IsZero() {
		startedAt = s.StartedAt
	}
	_, err := bs.sql.ExecContext(ctx, query, buildID.String(), s.Name, s.Status, startedAt, s.Duration.Milliseconds())
	if err != nil {
		return fmt.Errorf("upsert build step: %w", err)
	}
	return nil
}

type depRow struct {
	ProjectID uuid.UUID `json:"project_id"`
	Name      string    `json:"name"`
	RepoURL   string    `json:"repo_url"`
	Commit    string    `json:"commit"`
}

func scanBuild(row rowScanner) (*build.Build, error) {
	var (
		rawID, rawRunID, rawProjectID, projectName, repoURL, branch, status, commit, reason, workerID string
		heartbeatAt, startedAt, finishedAt                                                            sql.NullTime
		queuedAt                                                                                      time.Time
		rawDeps                                                                                       []byte
	)
	err := row.Scan(&rawID, &rawRunID, &rawProjectID, &projectName, &repoURL, &branch, &status, &commit, &reason,
		&workerID, &heartbeatAt, &queuedAt, &startedAt, &finishedAt, &rawDeps)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, build.ErrNotFound
		}
		return nil, err
	}

	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("restore build id: %w", err)
	}
	runID, err := uuid.Parse(rawRunID)
	if err != nil {
		return nil, fmt.Errorf("restore build run id: %w", err)
	}
	projectID, err := uuid.Parse(rawProjectID)
	if err != nil {
		return nil, fmt.Errorf("restore build project id: %w", err)
	}
	var deps []depRow
	if err := json.Unmarshal(rawDeps, &deps); err != nil {
		return nil, fmt.Errorf("restore build dependencies: %w", err)
	}
	refs := make([]build.DepRef, 0, len(deps))
	for _, d := range deps {
		refs = append(refs, build.DepRef{ProjectID: d.ProjectID, Name: d.Name, RepoURL: d.RepoURL, Commit: d.Commit})
	}

	return build.Restore(build.Snapshot{
		ID:          id,
		RunID:       runID,
		ProjectID:   projectID,
		ProjectName: projectName,
		RepoURL:     repoURL,
		Branch:      branch,
		Commit:      commit,
		Reason:      reason,
		WorkerID:    workerID,
		Status:      build.Status(status),
		Deps:        refs,
		QueuedAt:    queuedAt,
		StartedAt:   nullableTime(startedAt),
		FinishedAt:  nullableTime(finishedAt),
		HeartbeatAt: nullableTime(heartbeatAt),
	})
}

func nullableTime(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
