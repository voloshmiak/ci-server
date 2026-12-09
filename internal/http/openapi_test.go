package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAPIServesSpecAndDocs(t *testing.T) {
	srv := New(Options{Port: "0"})
	srv.Register(NewSchedulerOpenAPI(`{"swagger":"2.0"}`), NewSchedulerDocs())
	tests := []struct {
		path        string
		contentType string
		wantBody    string
	}{
		{path: "/api/scheduler/openapi.json", contentType: "application/json", wantBody: `{"swagger":"2.0"}`},
		{path: "/api/scheduler/docs", contentType: "text/html; charset=utf-8", wantBody: "/api/scheduler/openapi.json"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.srv.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))
			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if got := rec.Header().Get("Content-Type"); got != tt.contentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestDocsPagesPinScalarVersion(t *testing.T) {
	pages := map[string][]byte{
		"scheduler": NewSchedulerDocs().page,
		"api":       NewAPIDocs().page,
	}
	for name, page := range pages {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(string(page), "/npm/@scalar/api-reference@1.87.1") {
				t.Errorf("page = %q, want the Scalar script pinned to an explicit version", page)
			}
		})
	}
}
