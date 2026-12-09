package project_test

import (
	"errors"
	"testing"

	"github.com/voloshmiak/ci-server/internal/project"
)

func TestNewRepoURL(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{name: "https", in: "https://github.com/a/b.git"},
		{name: "http", in: "http://host/x"},
		{name: "file", in: "file:///etc", wantErr: true},
		{name: "ssh", in: "ssh://x", wantErr: true},
		{name: "option injection", in: "-upload-pack=x", wantErr: true},
		{name: "empty", in: "", wantErr: true},
		{name: "empty host", in: "https://", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := project.NewRepoURL(tt.in)
			if tt.wantErr {
				if !errors.Is(err, project.ErrMalformedRepoURL) || !errors.Is(err, project.ErrValidation) {
					t.Fatalf("NewRepoURL(%q) error = %v", tt.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewRepoURL(%q) unexpected error: %v", tt.in, err)
			}
			if got.String() != tt.in {
				t.Errorf("String() = %q, want %q", got.String(), tt.in)
			}
		})
	}
}

func TestNewLocalRepoURL(t *testing.T) {
	got := project.NewLocalRepoURL("/srv/examples/core")
	if got.String() != "file:///srv/examples/core" {
		t.Errorf("String() = %q", got.String())
	}
}

func TestNewLocalRepoURLNormalizesPaths(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "/srv/repos/core", want: "file:///srv/repos/core"},
		{in: `C:\x`, want: "file:///C:/x"},
		{in: "C:/x", want: "file:///C:/x"},
	}
	for _, tt := range tests {
		if got := project.NewLocalRepoURL(tt.in).String(); got != tt.want {
			t.Errorf("NewLocalRepoURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
