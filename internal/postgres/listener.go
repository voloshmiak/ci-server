package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/voloshmiak/ci-server/internal/lifecycle"
)

var _ lifecycle.Runner = (*Listener)(nil)

const (
	reconnectDelay          = time.Second
	subscriberBuffer        = 16
	listenerApplicationName = "ci-server-listener"
	refreshSignal           = ""
)

type Listener struct {
	dsn    string
	logger *slog.Logger

	mu          sync.Mutex
	nextID      int
	subscribers map[string]map[int]chan string
}

func NewListener(dsn string, logger *slog.Logger) *Listener {
	return &Listener{dsn: dsn, logger: logger, subscribers: make(map[string]map[int]chan string)}
}

func (l *Listener) Subscribe(channel string) (<-chan string, func()) {
	events := make(chan string, subscriberBuffer)

	l.mu.Lock()
	defer l.mu.Unlock()
	id := l.nextID
	l.nextID++
	if l.subscribers[channel] == nil {
		l.subscribers[channel] = make(map[int]chan string)
	}
	l.subscribers[channel][id] = events

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			delete(l.subscribers[channel], id)
			close(events)
		})
	}
	return events, unsubscribe
}

func (l *Listener) Run(ctx context.Context) error {
	reconnected := false
	for {
		err := l.listen(ctx, reconnected)
		if ctx.Err() != nil {
			return nil
		}
		l.logger.Error("build notification listener stopped", "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(reconnectDelay):
		}
		reconnected = true
	}
}

func (l *Listener) listen(ctx context.Context, signalRefresh bool) error {
	config, err := pgx.ParseConfig(l.dsn)
	if err != nil {
		return fmt.Errorf("parse dsn: %w", err)
	}
	config.RuntimeParams["application_name"] = listenerApplicationName
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := conn.Close(closeCtx); err != nil {
			l.logger.Error("close listener connection", "err", err)
		}
	}()

	for _, channel := range []string{buildEventsChannel, buildLogsChannel} {
		if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
			return fmt.Errorf("listen %s: %w", channel, err)
		}
	}
	if signalRefresh {
		l.dispatchAll(refreshSignal)
	}

	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("wait for notification: %w", err)
		}
		l.dispatch(n.Channel, n.Payload)
	}
}

func (l *Listener) dispatch(channel, payload string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, events := range l.subscribers[channel] {
		select {
		case events <- payload:
		default:
		}
	}
}

func (l *Listener) dispatchAll(payload string) {
	l.mu.Lock()
	channels := make([]string, 0, len(l.subscribers))
	for channel := range l.subscribers {
		channels = append(channels, channel)
	}
	l.mu.Unlock()
	for _, channel := range channels {
		l.dispatch(channel, payload)
	}
}
