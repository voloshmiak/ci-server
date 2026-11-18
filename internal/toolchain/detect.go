package toolchain

import (
	"errors"
	"io/fs"
)

var (
	ErrNotFound  = errors.New("no go.mod or pom.xml in repository root")
	ErrAmbiguous = errors.New("both go.mod and pom.xml in repository root")
)

type Toolchain struct {
	Name    string
	Image   string
	Compile []string
	Test    []string
}

type detector func(fsys fs.FS) (Toolchain, bool)

var detectors = []detector{detectGo, detectMaven}

func Detect(fsys fs.FS) (Toolchain, error) {
	var found []Toolchain
	for _, detect := range detectors {
		if tc, ok := detect(fsys); ok {
			found = append(found, tc)
		}
	}
	switch len(found) {
	case 0:
		return Toolchain{}, ErrNotFound
	case 1:
		return found[0], nil
	default:
		return Toolchain{}, ErrAmbiguous
	}
}

func fileExists(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && !info.IsDir()
}
