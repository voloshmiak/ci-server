package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

const defaultPingInterval = 25 * time.Second

type eventSource interface {
	Subscribe(channel string) (<-chan string, func())
}

type eventStream struct {
	rw http.ResponseWriter
	rc *http.ResponseController
}

func openEventStream(rw http.ResponseWriter) (*eventStream, error) {
	header := rw.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	rw.WriteHeader(http.StatusOK)
	stream := &eventStream{rw: rw, rc: http.NewResponseController(rw)}
	return stream, stream.rc.Flush()
}

func (s *eventStream) send(name, id string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	if id != "" {
		if _, err = fmt.Fprintf(s.rw, "id: %s\n", id); err != nil {
			return err
		}
	}
	if _, err = fmt.Fprintf(s.rw, "event: %s\ndata: %s\n\n", name, payload); err != nil {
		return err
	}
	return s.rc.Flush()
}

func (s *eventStream) ping() error {
	if _, err := fmt.Fprint(s.rw, ": ping\n\n"); err != nil {
		return err
	}
	return s.rc.Flush()
}

func lastEventSeq(r *http.Request) int {
	seq, err := strconv.Atoi(r.Header.Get("Last-Event-ID"))
	if err != nil || seq < 0 {
		return 0
	}
	return seq
}
