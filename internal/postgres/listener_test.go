package postgres

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const listenerTimeout = 10 * time.Second

func startListener(t *testing.T) *Listener {
	t.Helper()
	l := NewListener(os.Getenv("TEST_POSTGRES_DSN"), slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run() error: %v", err)
			}
		case <-time.After(listenerTimeout):
			t.Error("Run() did not stop after cancel")
		}
	})
	return l
}

func publishUntilReceived(t *testing.T, db *Database, events <-chan string, publish func(context.Context, usecase.Adapters) error) string {
	t.Helper()
	deadline := time.After(listenerTimeout)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
			return publish(t.Context(), a)
		})
		if err != nil {
			t.Fatalf("publish: %v", err)
		}
		select {
		case payload := <-events:
			return payload
		case <-deadline:
			t.Fatal("no notification received")
		case <-ticker.C:
		}
	}
}

func TestListenerReceivesNotify(t *testing.T) {
	db := testDB(t)
	l := startListener(t)
	events, cancel := l.Subscribe(buildEventsChannel)
	defer cancel()
	id := uuid.NewV7()
	event := build.StatusChanged{EventMeta: build.EventMeta{ID: uuid.NewV7(), AggregateID: id, OccurredAt: time.Now()}, Status: build.StatusQueued}

	got := publishUntilReceived(t, db, events, func(ctx context.Context, a usecase.Adapters) error {
		return a.Events.Publish(ctx, event)
	})

	if got != id.String() {
		t.Errorf("payload = %q, want %q", got, id.String())
	}
}

func TestListenerReceivesLogNotify(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	b := addSingleBuild(t, db, p["core"])
	l := startListener(t)
	logs, cancel := l.Subscribe(buildLogsChannel)
	defer cancel()
	seq := 0

	got := publishUntilReceived(t, db, logs, func(ctx context.Context, a usecase.Adapters) error {
		seq++
		return a.Logs.Append(ctx, b.ID(), build.LogChunk{Seq: seq, Text: "line\n"})
	})

	if got != b.ID().String() {
		t.Errorf("payload = %q, want %q", got, b.ID().String())
	}
}

func TestListenerSignalsRefreshAfterReconnect(t *testing.T) {
	db := testDB(t)
	l := startListener(t)
	events, cancel := l.Subscribe(buildEventsChannel)
	defer cancel()
	waitForListenerConnection(t, db)

	terminateListenerConnection(t, db)

	select {
	case payload := <-events:
		if payload != "" {
			t.Errorf("payload = %q, want empty refresh signal", payload)
		}
	case <-time.After(listenerTimeout):
		t.Fatal("no refresh signal after reconnect")
	}
}

func TestListenerUnsubscribeStopsDelivery(t *testing.T) {
	l := NewListener("", slog.New(slog.DiscardHandler))
	events, cancel := l.Subscribe(buildEventsChannel)

	cancel()
	l.dispatch(buildEventsChannel, "x")

	if payload, ok := <-events; ok {
		t.Errorf("received %q after unsubscribe, want closed channel", payload)
	}
}

func TestListenerDropsWhenSubscriberIsSlow(t *testing.T) {
	l := NewListener("", slog.New(slog.DiscardHandler))
	events, cancel := l.Subscribe(buildEventsChannel)
	defer cancel()

	for range subscriberBuffer * 2 {
		l.dispatch(buildEventsChannel, "x")
	}

	if got := len(events); got != subscriberBuffer {
		t.Errorf("buffered %d notifications, want %d", got, subscriberBuffer)
	}
}

func listenerBackendQuery(db *Database, query string) (int, error) {
	var count int
	err := db.pool.QueryRowContext(context.Background(), query).Scan(&count)
	return count, err
}

func waitForListenerConnection(t *testing.T, db *Database) {
	t.Helper()
	query := `SELECT count(*) FROM pg_stat_activity WHERE application_name = '` + listenerApplicationName + `'`
	deadline := time.Now().Add(listenerTimeout)
	for time.Now().Before(deadline) {
		count, err := listenerBackendQuery(db, query)
		if err != nil {
			t.Fatalf("count listener connections: %v", err)
		}
		if count > 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("listener did not connect")
}

func terminateListenerConnection(t *testing.T, db *Database) {
	t.Helper()
	query := `SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE application_name = '` + listenerApplicationName + `'`
	count, err := listenerBackendQuery(db, query)
	if err != nil {
		t.Fatalf("terminate listener connection: %v", err)
	}
	if count == 0 {
		t.Fatal("no listener connection to terminate")
	}
}
