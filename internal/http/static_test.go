package http

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func staticServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<html>spa</html>")
	writeFile(t, filepath.Join(dir, "assets", "app.js"), "console.log(1)")
	srv := New(Options{Port: "0", Static: NewStatic(dir)})
	srv.Register(NewHealth())
	return srv
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSPAFallback(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
	}{
		{name: "root", path: "/", wantStatus: http.StatusOK, wantBody: "spa"},
		{name: "asset", path: "/assets/app.js", wantStatus: http.StatusOK, wantBody: "console.log(1)"},
		{name: "client route", path: "/projects/5", wantStatus: http.StatusOK, wantBody: "spa"},
		{name: "unknown api path", path: "/api/unknown", wantStatus: http.StatusNotFound, wantBody: `{"error":"not found"}`},
		{name: "known api path", path: "/api/health", wantStatus: http.StatusOK},
	}
	srv := staticServer(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.srv.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestStaticRejectsNonGet(t *testing.T) {
	srv := staticServer(t)
	rec := httptest.NewRecorder()
	srv.srv.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/projects/5", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("got (%d, Allow %q), want 405 with Allow GET, HEAD", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestSPAFallbackMissingIndex(t *testing.T) {
	srv := New(Options{Port: "0", Static: NewStatic(t.TempDir())})
	rec := httptest.NewRecorder()
	srv.srv.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/anything", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestAPIDocsServeSpecAndPage(t *testing.T) {
	srv := New(Options{Port: "0"})
	srv.Register(NewAPIOpenAPI(`{"swagger":"2.0"}`), NewAPIDocs())
	tests := []struct{ path, contentType, wantBody string }{
		{"/api/openapi.json", "application/json", `{"swagger":"2.0"}`},
		{"/api/docs", "text/html; charset=utf-8", "/api/openapi.json"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.srv.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != tt.contentType || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("got (%d, %q, %q), want 200 %q containing %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), tt.contentType, tt.wantBody)
			}
		})
	}
}
