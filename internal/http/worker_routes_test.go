package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
)

func buildReportCases(successStatus int) []controllerTestCase {
	return []controllerTestCase{
		{name: "success", wantStatus: successStatus},
		{name: "lease lost", ucErr: build.ErrLeaseLost, wantStatus: http.StatusConflict, wantBody: `{"error":"build lease lost"}`},
		{name: "wrapped lease lost", ucErr: errors.Join(errors.New("ctx"), build.ErrLeaseLost), wantStatus: http.StatusConflict, wantBody: `{"error":"build lease lost"}`},
		{name: "build not found", ucErr: build.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"build not found"}`},
		{name: "unexpected error", ucErr: errors.New("private database details"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"internal server error"}`},
	}
}

func newBuildRequest(t *testing.T, id, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/v1/builds/"+id, strings.NewReader(body))
	req.SetPathValue("id", id)
	return req
}

func assertBadRequest(t *testing.T, h http.Handler, id, body, wantBody string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, newBuildRequest(t, id, body))
	if diff := cmp.Diff(jsonResponse(t, http.StatusBadRequest, wantBody), responseOf(t, rec)); diff != "" {
		t.Errorf("response mismatch (-want +got):\n%s", diff)
	}
}

func TestBuildRoutesRejectBadInput(t *testing.T) {
	good := uuid.New().String()
	handlers := map[string]http.Handler{
		"heartbeat": NewHeartbeat(heartbeaterFunc(nil)),
		"logs":      NewAppendLog(logAppenderFunc(nil)),
		"steps":     NewReportStep(stepReporterFunc(nil)),
		"finish":    NewFinishBuild(buildFinisherFunc(nil)),
	}
	for name, h := range handlers {
		t.Run(name+" invalid id", func(t *testing.T) {
			assertBadRequest(t, h, "nope", `{"workerId":"w1"}`, `{"error":"invalid build id"}`)
		})
		t.Run(name+" malformed body", func(t *testing.T) {
			assertBadRequest(t, h, good, `{`, `{"error":"invalid request body"}`)
		})
		t.Run(name+" empty worker id", func(t *testing.T) {
			assertBadRequest(t, h, good, `{"workerId":""}`, `{"error":"workerId must not be empty"}`)
		})
	}
}
