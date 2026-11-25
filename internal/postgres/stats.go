package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/stats"
)

type StatsTree struct{ pool *sql.DB }

func NewStatsTree(db *Database) *StatsTree { return &StatsTree{pool: db.pool} }

func (s *StatsTree) Tree(ctx context.Context) ([]*stats.Product, []*stats.Project, error) {
	tx, err := s.pool.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, nil, fmt.Errorf("begin stats tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	products, productByID, err := statsProducts(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	standalone, projectByID, err := statsProjects(ctx, tx, productByID)
	if err != nil {
		return nil, nil, err
	}
	if err = attachStatsBuilds(ctx, tx, projectByID); err != nil {
		return nil, nil, err
	}
	return products, standalone, nil
}

func statsProducts(ctx context.Context, tx *sql.Tx) ([]*stats.Product, map[uuid.UUID]*stats.Product, error) {
	query := `SELECT id, name FROM products ORDER BY name`

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("select stats products: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var products []*stats.Product
	byID := make(map[uuid.UUID]*stats.Product)
	for rows.Next() {
		var rawID, name string
		if err := rows.Scan(&rawID, &name); err != nil {
			return nil, nil, fmt.Errorf("scan stats product: %w", err)
		}
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, nil, fmt.Errorf("restore product id: %w", err)
		}
		p := &stats.Product{ID: id, Name: name}
		products = append(products, p)
		byID[id] = p
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate stats products: %w", err)
	}
	return products, byID, nil
}

func statsProjects(ctx context.Context, tx *sql.Tx, productByID map[uuid.UUID]*stats.Product) ([]*stats.Project, map[uuid.UUID]*stats.Project, error) {
	query := `SELECT id, name, product_id FROM projects ORDER BY name`

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("select stats projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var standalone []*stats.Project
	byID := make(map[uuid.UUID]*stats.Project)
	for rows.Next() {
		var rawID, name string
		var rawProductID sql.NullString
		if err := rows.Scan(&rawID, &name, &rawProductID); err != nil {
			return nil, nil, fmt.Errorf("scan stats project: %w", err)
		}
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, nil, fmt.Errorf("restore project id: %w", err)
		}
		p := &stats.Project{ID: id, Name: name}
		byID[id] = p
		if !rawProductID.Valid {
			standalone = append(standalone, p)
			continue
		}
		productID, err := uuid.Parse(rawProductID.String)
		if err != nil {
			return nil, nil, fmt.Errorf("restore project product id: %w", err)
		}
		if product, ok := productByID[productID]; ok {
			product.Projects = append(product.Projects, p)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate stats projects: %w", err)
	}
	return standalone, byID, nil
}

func attachStatsBuilds(ctx context.Context, tx *sql.Tx, projectByID map[uuid.UUID]*stats.Project) error {
	query := `SELECT project_id, status, COALESCE(EXTRACT(EPOCH FROM (finished_at - started_at)) * 1000, 0)::BIGINT
		FROM builds ORDER BY queued_at DESC, id DESC`

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("select stats builds: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var rawProjectID, status string
		var durationMS int64
		if err := rows.Scan(&rawProjectID, &status, &durationMS); err != nil {
			return fmt.Errorf("scan stats build: %w", err)
		}
		projectID, err := uuid.Parse(rawProjectID)
		if err != nil {
			return fmt.Errorf("restore build project id: %w", err)
		}
		p, ok := projectByID[projectID]
		if !ok {
			continue
		}
		p.Builds = append(p.Builds, &stats.Build{Status: build.Status(status), Duration: time.Duration(durationMS) * time.Millisecond})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate stats builds: %w", err)
	}
	return nil
}
