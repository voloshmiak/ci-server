package http

import (
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const buildLogsChannel = "build_logs"

type LogStream struct {
	src          eventSource
	logs         logReader
	pingInterval time.Duration
}

func NewLogStream(src eventSource, logs logReader) *LogStream {
	return &LogStream{src: src, logs: logs, pingInterval: defaultPingInterval}
}

// @Summary     Stream build log
// @Tags        Events
// @Produce     text/event-stream
// @Param       id             path      string  true   "Build ID"
// @Param       Last-Event-ID  header    int     false  "Last received log seq"
// @Success     200            {string}  string  "Server-sent events: log"
// @Failure     400            {object}  errorResponse
// @Failure     404            {object}  errorResponse
// @Failure     500            {object}  errorResponse
// @Router      /builds/{id}/logs/stream [get]
func (l *LogStream) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, err := buildIDFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidBuildID)
		return
	}
	notifications, unsubscribe := l.src.Subscribe(buildLogsChannel)
	defer unsubscribe()

	lastSeq := lastEventSeq(r)
	chunks, err := l.logs.Execute(r.Context(), usecase.LogQuery{BuildID: id, AfterSeq: lastSeq})
	if err != nil {
		writeDomainError(rw, r, err, msgBuildNotFound)
		return
	}
	stream, err := openEventStream(rw)
	if err != nil {
		logRequestError(r, "open event stream", err)
		return
	}
	if lastSeq, err = sendChunks(stream, chunks, lastSeq); err != nil {
		return
	}
	keepAlive := time.NewTicker(l.pingInterval)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			if err = stream.ping(); err == nil {
				lastSeq, err = l.forward(r, stream, id, lastSeq)
			}
		case payload, ok := <-notifications:
			if !ok {
				return
			}
			if payload != "" && payload != id.String() {
				continue
			}
			lastSeq, err = l.forward(r, stream, id, lastSeq)
		}
		if err != nil {
			return
		}
	}
}

func sendChunks(stream *eventStream, chunks []build.LogChunk, lastSeq int) (int, error) {
	for _, c := range chunks {
		data := logChunkResponse{Seq: c.Seq, Text: c.Text}
		if err := stream.send("log", strconv.Itoa(c.Seq), data); err != nil {
			return lastSeq, err
		}
		lastSeq = c.Seq
	}
	return lastSeq, nil
}

func (l *LogStream) Route() Route {
	return Route{Pattern: "GET /builds/{id}/logs/stream", Handler: l}
}

func (l *LogStream) forward(r *http.Request, stream *eventStream, id uuid.UUID, lastSeq int) (int, error) {
	chunks, err := l.logs.Execute(r.Context(), usecase.LogQuery{BuildID: id, AfterSeq: lastSeq})
	if err != nil {
		if r.Context().Err() == nil {
			logRequestError(r, "read log for stream", err)
		}
		return lastSeq, err
	}
	return sendChunks(stream, chunks, lastSeq)
}
