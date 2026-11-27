package welcome

import (
	"embed"
	"io/fs"
)

//go:embed testdata
var embedded embed.FS

var FS = mustSub(embedded, "testdata")

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
