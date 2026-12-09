package http

import (
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

const buildEventsChannel = "build_events"

type BuildEvents struct {
	src          eventSource
	builds       buildFetcher
	pingInterval time.Duration
}

func NewBuildEvents(src eventSource, builds buildFetcher) *BuildEvents {
	return &BuildEvents{src: src, builds: builds, pingInterval: defaultPingInterval}
}

type buildEventData struct {
	BuildID   uuid.UUID `json:"buildId" swaggertype:"string" format:"uuid"`
	ProjectID uuid.UUID `json:"projectId" swaggertype:"string" format:"uuid"`
	Status    string    `json:"status"`
}

// @Summary     Stream build events
// @Tags        Events
// @Produce     text/event-stream
// @Success     200  {string}  string  "Server-sent events: build, reset"
// @Router      /events [get]
func (b *BuildEvents) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	notifications, unsubscribe := b.src.Subscribe(buildEventsChannel)
	defer unsubscribe()

	stream, err := openEventStream(rw)
	if err != nil {
		logRequestError(r, "open event stream", err)
		return
	}
	keepAlive := time.NewTicker(b.pingInterval)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			err = stream.ping()
		case payload, ok := <-notifications:
			if !ok {
				return
			}
			err = b.forward(r, stream, payload)
		}
		if err != nil {
			return
		}
	}
}

func (b *BuildEvents) Route() Route {
	return Route{Pattern: "GET /events", Handler: b}
}

func (b *BuildEvents) forward(r *http.Request, stream *eventStream, payload string) error {
	if payload == "" {
		return stream.send("reset", "", struct{}{})
	}
	id, err := uuid.Parse(payload)
	if err != nil {
		return nil
	}
	view, err := b.builds.Execute(r.Context(), id)
	if err != nil {
		if !errors.Is(err, build.ErrNotFound) && r.Context().Err() == nil {
			logRequestError(r, "load build for event", err)
		}
		return nil
	}
	return stream.send("build", "", buildEventData{BuildID: view.ID, ProjectID: view.ProjectID, Status: string(view.Status)})
}
