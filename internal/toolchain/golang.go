package toolchain

import "io/fs"

func detectGo(fsys fs.FS) (Toolchain, bool) {
	if !fileExists(fsys, "go.mod") {
		return Toolchain{}, false
	}
	return Toolchain{
		Name:    "go",
		Image:   "golang:1.27-alpine",
		Compile: []string{"go", "build", "./..."},
		Test:    []string{"go", "test", "./..."},
	}, true
}
