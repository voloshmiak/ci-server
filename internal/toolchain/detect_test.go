package toolchain

import (
	"errors"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
)

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		fsys fstest.MapFS
		want Toolchain
		err  error
	}{
		{
			name: "go",
			fsys: fstest.MapFS{"go.mod": {}},
			want: Toolchain{Name: "go", Image: "golang:1.27-alpine", Compile: []string{"go", "build", "./..."}, Test: []string{"go", "test", "./..."}},
		},
		{
			name: "maven",
			fsys: fstest.MapFS{"pom.xml": {}},
			want: Toolchain{Name: "maven", Image: "maven:3.9-eclipse-temurin-21", Compile: []string{"mvn", "-B", "compile"}, Test: []string{"mvn", "-B", "test"}},
		},
		{name: "empty", fsys: fstest.MapFS{}, err: ErrNotFound},
		{name: "ambiguous", fsys: fstest.MapFS{"go.mod": {}, "pom.xml": {}}, err: ErrAmbiguous},
		{name: "nested", fsys: fstest.MapFS{"sub/go.mod": {}}, err: ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Detect(tt.fsys)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Fatal(diff)
			}
		})
	}
}

func TestErrNotFoundMessage(t *testing.T) {
	if got := ErrNotFound.Error(); got != "no go.mod or pom.xml in repository root" {
		t.Fatalf("message = %q", got)
	}
}
