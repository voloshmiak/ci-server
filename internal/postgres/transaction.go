package postgres

import (
	"context"
	"database/sql"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type TransactionProvider struct{ db *Database }

func NewTransactionProvider(db *Database) *TransactionProvider {
	return &TransactionProvider{db: db}
}

func (p *TransactionProvider) Transact(ctx context.Context, fn func(usecase.Adapters) error) error {
	return p.db.runInTx(ctx, func(_ *sql.Tx) error {
		return fn(usecase.Adapters{})
	})
}
