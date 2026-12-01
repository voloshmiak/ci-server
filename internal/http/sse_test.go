package http

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type fakeEventSource struct {
	mu     sync.Mutex
	chans  map[string]chan string
	closed map[string]bool
	ready  chan string
}

func newFakeEventSource() *fakeEventSource {
	return &fakeEventSource{chans: map[string]chan string{}, closed: map[string]bool{}, ready: make(chan string, 8)}
}

func (f *fakeEventSource) Subscribe(channel string) (<-chan string, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan string, 16)
	f.chans[channel] = ch
	f.ready <- channel
	return ch, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.closed[channel] = true
	}
}

func (f *fakeEventSource) send(channel, payload string) {
	f.mu.Lock()
	ch := f.chans[channel]
	f.mu.Unlock()
	ch <- payload
}

func (f *fakeEventSource) unsubscribed(channel string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed[channel]
}

type sseEvent struct {
	ID   string
	Name string
	Data string
	Ping bool
}

type sseClient struct {
	resp *http.Response
	sc   *bufio.Scanner
}

func openSSE(t *testing.T, h http.Handler, path string, header http.Header) (*sseClient, context.CancelFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = resp.Body.Close() })
	return &sseClient{resp: resp, sc: bufio.NewScanner(resp.Body)}, cancel
}

func (c *sseClient) next(t *testing.T) sseEvent {
	t.Helper()
	var ev sseEvent
	seen := false
	for c.sc.Scan() {
		line := c.sc.Text()
		switch {
		case line == "":
			if seen {
				return ev
			}
		case strings.HasPrefix(line, ":"):
			ev.Ping, seen = true, true
		case strings.HasPrefix(line, "id: "):
			ev.ID, seen = strings.TrimPrefix(line, "id: "), true
		case strings.HasPrefix(line, "event: "):
			ev.Name, seen = strings.TrimPrefix(line, "event: "), true
		case strings.HasPrefix(line, "data: "):
			ev.Data, seen = strings.TrimPrefix(line, "data: "), true
		}
	}
	t.Fatalf("stream ended before an event: %v", c.sc.Err())
	return ev
}

func waitSubscribed(t *testing.T, src *fakeEventSource, channel string) {
	t.Helper()
	select {
	case got := <-src.ready:
		if got != channel {
			t.Fatalf("subscribed to %q, want %q", got, channel)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not subscribe")
	}
}

func TestBuildEventsStreamsBuildAndReset(t *testing.T) {
	src := newFakeEventSource()
	buildID, projectID := uuid.New(), uuid.New()
	uc := executeFunc[uuid.UUID, usecase.BuildView](func(_ context.Context, id uuid.UUID) (usecase.BuildView, error) {
		if id != buildID {
			return usecase.BuildView{}, build.ErrNotFound
		}
		return usecase.BuildView{ID: buildID, ProjectID: projectID, Status: build.StatusRunning}, nil
	})
	client, cancel := openSSE(t, NewBuildEvents(src, uc), "/events", nil)
	waitSubscribed(t, src, "build_events")

	if got := client.resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
	}
	if got := client.resp.Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}

	src.send("build_events", uuid.New().String())
	src.send("build_events", "not-a-uuid")
	src.send("build_events", buildID.String())
	want := sseEvent{Name: "build", Data: `{"buildId":"` + buildID.String() + `","projectId":"` + projectID.String() + `","status":"running"}`}
	if diff := cmp.Diff(want, client.next(t)); diff != "" {
		t.Errorf("build event mismatch (-want +got):\n%s", diff)
	}

	src.send("build_events", "")
	if diff := cmp.Diff(sseEvent{Name: "reset", Data: "{}"}, client.next(t)); diff != "" {
		t.Errorf("reset event mismatch (-want +got):\n%s", diff)
	}

	cancel()
	deadline := time.Now().Add(2 * time.Second)
	for !src.unsubscribed("build_events") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !src.unsubscribed("build_events") {
		t.Error("handler did not unsubscribe after client disconnect")
	}
}

func TestBuildEventsSendsPing(t *testing.T) {
	src := newFakeEventSource()
	h := NewBuildEvents(src, executeFunc[uuid.UUID, usecase.BuildView](func(context.Context, uuid.UUID) (usecase.BuildView, error) {
		return usecase.BuildView{}, nil
	}))
	h.pingInterval = 10 * time.Millisecond
	client, _ := openSSE(t, h, "/events", nil)
	if ev := client.next(t); !ev.Ping {
		t.Errorf("event = %+v, want ping comment", ev)
	}
}

type logSource struct {
	mu     sync.Mutex
	chunks []build.LogChunk
}

func (l *logSource) Execute(_ context.Context, q usecase.LogQuery) ([]build.LogChunk, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []build.LogChunk
	for _, c := range l.chunks {
		if c.Seq > q.AfterSeq {
			out = append(out, c)
		}
	}
	return out, nil
}

func (l *logSource) add(c build.LogChunk) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.chunks = append(l.chunks, c)
}

func logStreamMux(src eventSource, logs logReader) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /builds/{id}/logs/stream", NewLogStream(src, logs))
	return mux
}

func TestLogStreamResumesAfterLastEventID(t *testing.T) {
	src := newFakeEventSource()
	logs := &logSource{chunks: []build.LogChunk{{Seq: 1, Text: "a"}, {Seq: 3, Text: "c"}, {Seq: 4, Text: "d"}, {Seq: 5, Text: "e"}}}
	id := uuid.New()
	client, _ := openSSE(t, logStreamMux(src, logs), "/builds/"+id.String()+"/logs/stream", http.Header{"Last-Event-Id": {"3"}})
	waitSubscribed(t, src, "build_logs")

	want := []sseEvent{
		{ID: "4", Name: "log", Data: `{"seq":4,"text":"d"}`},
		{ID: "5", Name: "log", Data: `{"seq":5,"text":"e"}`},
	}
	for _, w := range want {
		if diff := cmp.Diff(w, client.next(t)); diff != "" {
			t.Errorf("log event mismatch (-want +got):\n%s", diff)
		}
	}

	logs.add(build.LogChunk{Seq: 6, Text: "f"})
	src.send("build_logs", uuid.New().String())
	src.send("build_logs", id.String())
	if diff := cmp.Diff(sseEvent{ID: "6", Name: "log", Data: `{"seq":6,"text":"f"}`}, client.next(t)); diff != "" {
		t.Errorf("live log event mismatch (-want +got):\n%s", diff)
	}

	logs.add(build.LogChunk{Seq: 7, Text: "g"})
	src.send("build_logs", "")
	if diff := cmp.Diff(sseEvent{ID: "7", Name: "log", Data: `{"seq":7,"text":"g"}`}, client.next(t)); diff != "" {
		t.Errorf("refresh log event mismatch (-want +got):\n%s", diff)
	}
}

func TestLogStreamRecoversMissedNotificationOnPing(t *testing.T) {
	src := newFakeEventSource()
	logs := &logSource{}
	stream := NewLogStream(src, logs)
	stream.pingInterval = 20 * time.Millisecond
	mux := http.NewServeMux()
	mux.Handle("GET /builds/{id}/logs/stream", stream)
	client, _ := openSSE(t, mux, "/builds/"+uuid.New().String()+"/logs/stream", nil)
	waitSubscribed(t, src, "build_logs")

	logs.add(build.LogChunk{Seq: 1, Text: "a"})
	for {
		ev := client.next(t)
		if ev.Ping {
			continue
		}
		if diff := cmp.Diff(sseEvent{ID: "1", Name: "log", Data: `{"seq":1,"text":"a"}`}, ev); diff != "" {
			t.Errorf("log event mismatch (-want +got):\n%s", diff)
		}
		return
	}
}

func TestLogStreamStartsFromZeroWithoutLastEventID(t *testing.T) {
	src := newFakeEventSource()
	logs := &logSource{chunks: []build.LogChunk{{Seq: 1, Text: "a"}}}
	client, _ := openSSE(t, logStreamMux(src, logs), "/builds/"+uuid.New().String()+"/logs/stream", nil)
	if diff := cmp.Diff(sseEvent{ID: "1", Name: "log", Data: `{"seq":1,"text":"a"}`}, client.next(t)); diff != "" {
		t.Errorf("log event mismatch (-want +got):\n%s", diff)
	}
}

func TestLogStreamErrors(t *testing.T) {
	id := uuid.New()
	tests := []publicCase{
		{name: "invalid id", pathID: "nope", wantStatus: http.StatusBadRequest, wantBody: `{"error":"invalid build id"}`},
		{name: "not found", pathID: id.String(), ucErr: build.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"build not found"}`},
		{name: "unexpected error", pathID: id.String(), ucErr: errPrivate, wantStatus: http.StatusInternalServerError, wantBody: wantInternalBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := executeFunc[usecase.LogQuery, []build.LogChunk](func(context.Context, usecase.LogQuery) ([]build.LogChunk, error) {
				return nil, tt.ucErr
			})
			tt.method, tt.target = http.MethodGet, "/builds/"+tt.pathID+"/logs/stream"
			checkCase(t, NewLogStream(newFakeEventSource(), uc), tt)
		})
	}
}
