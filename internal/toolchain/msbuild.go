package toolchain

import (
	"io/fs"
	"path"
	"slices"
)

var (
	solutionExts = []string{".sln", ".slnx"}
	projectExts  = []string{".csproj", ".fsproj", ".vbproj"}
)

func detectMSBuild(fsys fs.FS) (Toolchain, bool) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return Toolchain{}, false
	}
	solutions := filesWithExt(entries, solutionExts)
	projects := filesWithExt(entries, projectExts)

	var file string
	switch {
	case len(solutions) == 1:
		file = solutions[0]
	case len(solutions) == 0 && len(projects) == 1:
		file = projects[0]
	case len(solutions) == 0 && len(projects) == 0:
		return Toolchain{}, false
	}
	return Toolchain{
		Name:    "msbuild",
		Image:   "mcr.microsoft.com/dotnet/sdk:10.0",
		Compile: dotnetCommand("build", file),
		Test:    dotnetCommand("test", file),
	}, true
}

func filesWithExt(entries []fs.DirEntry, exts []string) []string {
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && slices.Contains(exts, path.Ext(e.Name())) {
			names = append(names, e.Name())
		}
	}
	return names
}

func dotnetCommand(verb, file string) []string {
	args := []string{"env", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1", "dotnet", verb}
	if file != "" {
		args = append(args, file)
	}
	return args
}
