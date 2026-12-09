package toolchain

import "io/fs"

const (
	antVersion = "1.10.15"
	antHome    = "/opt/apache-ant-" + antVersion
	antURL     = "https://archive.apache.org/dist/ant/binaries/apache-ant-" + antVersion + "-bin.tar.gz"
)

func detectAnt(fsys fs.FS) (Toolchain, bool) {
	if !fileExists(fsys, "build.xml") {
		return Toolchain{}, false
	}
	return Toolchain{
		Name:    "ant",
		Image:   "eclipse-temurin:21-jdk-alpine",
		Compile: antCommand("compile"),
		Test:    antCommand("test"),
	}, true
}

func antCommand(target string) []string {
	script := "set -eo pipefail; " +
		"[ -x " + antHome + "/bin/ant ] || wget -qO- " + antURL + " | tar -xz -C /opt; " +
		"exec " + antHome + "/bin/ant -noinput " + target
	return []string{"sh", "-c", script}
}
