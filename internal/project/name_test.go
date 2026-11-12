package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/voloshmiak/ci-server/internal/project"
)

func TestNewName(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr error
	}{
		{name: "simple", in: "core"},
		{name: "dots and dashes", in: "my-app.1"},
		{name: "max length", in: strings.Repeat("a", 63)},
		{name: "empty", in: "", wantErr: project.ErrEmptyName},
		{name: "path traversal", in: "../x", wantErr: project.ErrMalformedName},
		{name: "space and capital", in: "A B", wantErr: project.ErrMalformedName},
		{name: "too long", in: strings.Repeat("a", 64), wantErr: project.ErrMalformedName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := project.NewName(tt.in)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) || !errors.Is(err, project.ErrValidation) {
					t.Fatalf("NewName(%q) error = %v, want %v", tt.in, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewName(%q) unexpected error: %v", tt.in, err)
			}
			if got.String() != tt.in {
				t.Errorf("NewName(%q).String() = %q", tt.in, got.String())
			}
		})
	}
}
