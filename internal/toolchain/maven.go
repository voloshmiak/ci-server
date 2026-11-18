package toolchain

import "io/fs"

func detectMaven(fsys fs.FS) (Toolchain, bool) {
	if !fileExists(fsys, "pom.xml") {
		return Toolchain{}, false
	}
	return Toolchain{
		Name:    "maven",
		Image:   "maven:3.9-eclipse-temurin-21",
		Compile: []string{"mvn", "-B", "compile"},
		Test:    []string{"mvn", "-B", "test"},
	}, true
}
