package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestValidationMessage(t *testing.T) {
	fields := wireFields{usecase.FieldRepoURL: "repoUrl"}
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "mapped field",
			err:  &usecase.FieldError{Field: usecase.FieldRepoURL, Err: errors.New("must not be empty")},
			want: "repoUrl: must not be empty",
		},
		{
			name: "unmapped field",
			err:  &usecase.FieldError{Field: usecase.FieldName, Err: errors.New("must not be empty")},
			want: "Name: must not be empty",
		},
		{
			name: "no field",
			err:  errors.New("must differ"),
			want: "must differ",
		},
		{
			name: "wrapped",
			err:  errors.Join(errors.New("ctx"), &usecase.FieldError{Field: usecase.FieldRepoURL, Err: errors.New("must not be empty")}),
			want: "repoUrl: must not be empty",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validationMessage(tt.err, fields); got != tt.want {
				t.Errorf("validationMessage(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}

func TestWriteInvalidBody(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "body too large",
			err:        &http.MaxBytesError{Limit: maxBodySize},
			wantStatus: http.StatusRequestEntityTooLarge,
			wantBody:   `{"error":"request body too large"}` + "\n",
		},
		{
			name:       "other error",
			err:        errors.New("unexpected EOF"),
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"invalid request body"}` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)

			writeInvalidBody(rec, req, tt.err)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if diff := cmp.Diff(tt.wantBody, rec.Body.String()); diff != "" {
				t.Errorf("body mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

type controllerTestCase struct {
	name       string
	ucErr      error
	wantStatus int
	wantBody   string
}

type response struct {
	Status      int
	ContentType string
	Body        any
}

func responseOf(t *testing.T, rec *httptest.ResponseRecorder) response {
	t.Helper()
	return response{
		Status:      rec.Code,
		ContentType: rec.Header().Get("Content-Type"),
		Body:        decodeJSON(t, rec.Body.String()),
	}
}

func jsonResponse(t *testing.T, status int, body string) response {
	t.Helper()
	if body == "" {
		return response{Status: status}
	}
	return response{Status: status, ContentType: "application/json", Body: decodeJSON(t, body)}
}

func decodeJSON(t *testing.T, s string) any {
	t.Helper()
	if s == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("json.Unmarshal(%q) error: %v", s, err)
	}
	return v
}
