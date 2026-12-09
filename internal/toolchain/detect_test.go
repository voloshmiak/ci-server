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
		{
			name: "ant",
			fsys: fstest.MapFS{"build.xml": {}},
			want: Toolchain{Name: "ant", Image: "eclipse-temurin:21-jdk-alpine", Compile: antCommand("compile"), Test: antCommand("test")},
		},
		{
			name: "msbuild solution",
			fsys: fstest.MapFS{"App.sln": {}, "App.csproj": {}},
			want: msbuild("App.sln"),
		},
		{
			name: "msbuild xml solution",
			fsys: fstest.MapFS{"App.slnx": {}},
			want: msbuild("App.slnx"),
		},
		{
			name: "msbuild project",
			fsys: fstest.MapFS{"Lib.fsproj": {}, "README.md": {}},
			want: msbuild("Lib.fsproj"),
		},
		{
			name: "msbuild several projects",
			fsys: fstest.MapFS{"A.csproj": {}, "B.csproj": {}},
			want: msbuild(""),
		},
		{name: "msbuild directory", fsys: fstest.MapFS{"App.csproj/x": {}}, err: ErrNotFound},
		{name: "empty", fsys: fstest.MapFS{}, err: ErrNotFound},
		{name: "ambiguous", fsys: fstest.MapFS{"go.mod": {}, "pom.xml": {}}, err: ErrAmbiguous},
		{name: "ambiguous java", fsys: fstest.MapFS{"build.xml": {}, "pom.xml": {}}, err: ErrAmbiguous},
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

func msbuild(file string) Toolchain {
	command := func(verb string) []string {
		args := []string{"env", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1", "dotnet", verb}
		if file != "" {
			args = append(args, file)
		}
		return args
	}
	return Toolchain{Name: "msbuild", Image: "mcr.microsoft.com/dotnet/sdk:10.0", Compile: command("build"), Test: command("test")}
}

func TestErrNotFoundMessage(t *testing.T) {
	if got := ErrNotFound.Error(); got != "no go.mod, pom.xml, build.xml or MSBuild project in repository root" {
		t.Fatalf("message = %q", got)
	}
}
