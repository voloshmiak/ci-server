package postgres

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type transactionLogs struct{ sql sqlExecutor }

func (ls *transactionLogs) Append(ctx context.Context, buildID uuid.UUID, c build.LogChunk) error {
	ensureQuery := `INSERT INTO build_log_sizes (build_id, bytes) VALUES ($1, 0) ON CONFLICT (build_id) DO NOTHING`
	lockQuery := `SELECT bytes FROM build_log_sizes WHERE build_id = $1 FOR UPDATE`
	insertQuery := `INSERT INTO build_logs (build_id, seq, text) VALUES ($1, $2, $3) ON CONFLICT (build_id, seq) DO NOTHING`
	sizeQuery := `UPDATE build_log_sizes SET bytes = $1 WHERE build_id = $2`
	notifyQuery := `SELECT pg_notify('` + buildLogsChannel + `', $1)`

	id := buildID.String()
	if _, err := ls.sql.ExecContext(ctx, ensureQuery, id); err != nil {
		return fmt.Errorf("create log size: %w", err)
	}
	var stored int64
	if err := ls.sql.QueryRowContext(ctx, lockQuery, id).Scan(&stored); err != nil {
		return fmt.Errorf("lock log size: %w", err)
	}
	if stored >= build.MaxLogBytes {
		return nil
	}

	text := sanitizeLogText(c.Text)
	size := int64(len(text))
	contentBudget := int64(build.MaxLogBytes-len(build.TruncatedMarker)) - stored
	if size > contentBudget {
		text = truncateWithMarker(text, int(max(contentBudget, 0)))
		size = build.MaxLogBytes - stored
	}
	res, err := ls.sql.ExecContext(ctx, insertQuery, id, c.Seq, text)
	if err != nil {
		return fmt.Errorf("insert log chunk: %w", err)
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("count inserted log chunks: %w", err)
	}
	if inserted == 0 {
		return nil
	}
	if _, err := ls.sql.ExecContext(ctx, sizeQuery, stored+size, id); err != nil {
		return fmt.Errorf("update log size: %w", err)
	}
	if _, err := ls.sql.ExecContext(ctx, notifyQuery, id); err != nil {
		return fmt.Errorf("notify build logs: %w", err)
	}
	return nil
}

func sanitizeLogText(text string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "�")
}

func truncateWithMarker(text string, keep int) string {
	for keep > 0 && !utf8.RuneStart(text[keep]) {
		keep--
	}
	return text[:keep] + build.TruncatedMarker
}
