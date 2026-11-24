package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/project"
)

type Products struct{ sql sqlExecutor }

func NewProducts(db *Database) *Products { return &Products{sql: db.pool} }

const selectProducts = `SELECT id, name, created_at FROM products`

func (ps *Products) ByID(ctx context.Context, id uuid.UUID) (*project.Product, error) {
	query := selectProducts + ` WHERE id = $1`

	p, err := scanProduct(ps.sql.QueryRowContext(ctx, query, id.String()))
	if err != nil && !errors.Is(err, project.ErrNotFound) {
		return nil, fmt.Errorf("select product by id: %w", err)
	}
	return p, err
}

func (ps *Products) ByName(ctx context.Context, name project.Name) (*project.Product, error) {
	query := selectProducts + ` WHERE name = $1`

	p, err := scanProduct(ps.sql.QueryRowContext(ctx, query, name.String()))
	if err != nil && !errors.Is(err, project.ErrNotFound) {
		return nil, fmt.Errorf("select product by name: %w", err)
	}
	return p, err
}

func (ps *Products) AllProducts(ctx context.Context) ([]*project.Product, error) {
	query := selectProducts + ` ORDER BY name`

	rows, err := ps.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("select products: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var products []*project.Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return products, nil
}

func (ps *Products) Add(ctx context.Context, p *project.Product) error {
	query := `INSERT INTO products (id, name, created_at) VALUES ($1, $2, $3)`

	_, err := ps.sql.ExecContext(ctx, query, p.ID().String(), p.Name().String(), p.CreatedAt())
	if err != nil {
		if isConstraintViolation(err, uniqueViolation, productNameConstraint) {
			return project.ErrNameTaken
		}
		return fmt.Errorf("insert product: %w", err)
	}
	return nil
}

func scanProduct(row rowScanner) (*project.Product, error) {
	var (
		rawID, name string
		createdAt   time.Time
	)
	if err := row.Scan(&rawID, &name, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, project.ErrNotFound
		}
		return nil, err
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("restore product id: %w", err)
	}
	return project.RestoreProduct(project.ProductSnapshot{
		ID:        id,
		Name:      project.RestoreName(name),
		CreatedAt: createdAt,
	}), nil
}
