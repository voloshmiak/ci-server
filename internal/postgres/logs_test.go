package postgres

import (
	"strings"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func appendLog(t *testing.T, db *Database, id uuid.UUID, chunks ...build.LogChunk) {
	t.Helper()
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		for _, c := range chunks {
			if err := a.Logs.Append(t.Context(), id, c); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Append() error: %v", err)
	}
}

func TestAppendLogIsIdempotentAndCapped(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	b := newTestBuild(run, p["core"])
	addRunWith(t, db, run, b)
	filler := strings.Repeat("a", build.MaxLogBytes-100)

	appendLog(t, db, b.ID(),
		build.LogChunk{Seq: 1, Text: "hello\n"},
		build.LogChunk{Seq: 1, Text: "hello\n"},
		build.LogChunk{Seq: 2, Text: filler},
		build.LogChunk{Seq: 3, Text: strings.Repeat("b", 1000)},
		build.LogChunk{Seq: 4, Text: "dropped\n"},
	)

	got, err := NewBuilds(db).Logs(t.Context(), b.ID(), 0)
	if err != nil {
		t.Fatalf("Logs() error: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("Logs() returned %d chunks, want 3 (seq 4 dropped)", len(got))
	}
	if got[0].Text != "hello\n" {
		t.Errorf("seq 1 text = %q, want a single hello", got[0].Text)
	}
	total := 0
	for _, c := range got {
		total += len(c.Text)
	}
	if total > build.MaxLogBytes {
		t.Errorf("stored %d bytes, want at most %d", total, build.MaxLogBytes)
	}
	if !strings.HasSuffix(got[2].Text, build.TruncatedMarker) {
		t.Errorf("last chunk does not end with the truncation marker: %q", got[2].Text[max(0, len(got[2].Text)-40):])
	}
}

func TestLogsAfterSeq(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	b := newTestBuild(run, p["core"])
	addRunWith(t, db, run, b)
	appendLog(t, db, b.ID(), build.LogChunk{Seq: 1, Text: "a"}, build.LogChunk{Seq: 2, Text: "b"}, build.LogChunk{Seq: 3, Text: "c"})

	got, err := NewBuilds(db).Logs(t.Context(), b.ID(), 1)
	if err != nil {
		t.Fatalf("Logs() error: %v", err)
	}

	want := []build.LogChunk{{Seq: 2, Text: "b"}, {Seq: 3, Text: "c"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Logs() mismatch (-want +got):\n%s", diff)
	}
}

func storedLogText(t *testing.T, db *Database, id uuid.UUID) []build.LogChunk {
	t.Helper()
	got, err := NewBuilds(db).Logs(t.Context(), id, 0)
	if err != nil {
		t.Fatalf("Logs() error: %v", err)
	}
	return got
}

func totalLogBytes(chunks []build.LogChunk) int {
	total := 0
	for _, c := range chunks {
		total += len(c.Text)
	}
	return total
}

func TestAppendLogSanitizesInvalidText(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	b := addSingleBuild(t, db, p["core"])

	appendLog(t, db, b.ID(), build.LogChunk{Seq: 1, Text: "a\x00b\xff"})

	want := []build.LogChunk{{Seq: 1, Text: "ab�"}}
	if diff := cmp.Diff(want, storedLogText(t, db, b.ID())); diff != "" {
		t.Errorf("Logs() mismatch (-want +got):\n%s", diff)
	}
}

func TestAppendLogEmitsMarkerOnceAfterExactFill(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	b := addSingleBuild(t, db, p["core"])

	appendLog(t, db, b.ID(),
		build.LogChunk{Seq: 1, Text: strings.Repeat("a", build.MaxLogBytes-len(build.TruncatedMarker))},
		build.LogChunk{Seq: 2, Text: "more\n"},
		build.LogChunk{Seq: 3, Text: "dropped\n"},
	)

	got := storedLogText(t, db, b.ID())
	if len(got) != 2 || got[1].Text != build.TruncatedMarker {
		t.Fatalf("chunks = %d, want 2 with the marker as the second", len(got))
	}
	if total := totalLogBytes(got); total != build.MaxLogBytes {
		t.Errorf("stored %d bytes, want %d", total, build.MaxLogBytes)
	}
}

func TestAppendLogNeverExceedsLimitWhenOverflowing(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	b := addSingleBuild(t, db, p["core"])

	appendLog(t, db, b.ID(),
		build.LogChunk{Seq: 1, Text: strings.Repeat("a", build.MaxLogBytes-len(build.TruncatedMarker)-10)},
		build.LogChunk{Seq: 2, Text: strings.Repeat("b", 100)},
	)

	got := storedLogText(t, db, b.ID())
	if total := totalLogBytes(got); total != build.MaxLogBytes {
		t.Errorf("stored %d bytes, want exactly %d", total, build.MaxLogBytes)
	}
	if !strings.HasSuffix(got[1].Text, build.TruncatedMarker) || strings.Count(got[1].Text, "b") != 10 {
		t.Errorf("second chunk = %q, want ten b and the marker", got[1].Text)
	}
}
