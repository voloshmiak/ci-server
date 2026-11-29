package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

type slowController struct{ timeout time.Duration }

func (c slowController) Route() Route {
	return Route{
		Pattern: "GET /slow",
		Timeout: c.timeout,
		Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(time.Minute):
				rw.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		}),
	}
}

func TestRegisterAppliesRouteTimeout(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		want    int
	}{
		{name: "timeout elapses", timeout: 10 * time.Second, want: http.StatusServiceUnavailable},
		{name: "no timeout", timeout: 0, want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				srv := New(Options{Port: "0"})
				srv.Register(slowController{timeout: tt.timeout})
				rec := httptest.NewRecorder()
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/slow", nil)

				srv.srv.Handler.ServeHTTP(rec, req)

				if rec.Code != tt.want {
					t.Errorf("status = %d, want %d", rec.Code, tt.want)
				}
			})
		})
	}
}

func TestServerSetsReadHeaderTimeout(t *testing.T) {
	srv := New(Options{Port: "0"})
	if srv.srv.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", srv.srv.ReadHeaderTimeout)
	}
}
