package project_test

import (
	"errors"
	"testing"

	"github.com/voloshmiak/ci-server/internal/project"
)

func TestNewBranch(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "empty defaults to main", in: "", want: "main"},
		{name: "slash", in: "feature/x", want: "feature/x"},
		{name: "leading dash", in: "-x", wantErr: true},
		{name: "space", in: "a b", wantErr: true},
		{name: "double dot", in: "a..b", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := project.NewBranch(tt.in)
			if tt.wantErr {
				if !errors.Is(err, project.ErrMalformedBranch) || !errors.Is(err, project.ErrValidation) {
					t.Fatalf("NewBranch(%q) error = %v", tt.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewBranch(%q) unexpected error: %v", tt.in, err)
			}
			if got.String() != tt.want {
				t.Errorf("String() = %q, want %q", got.String(), tt.want)
			}
		})
	}
}
