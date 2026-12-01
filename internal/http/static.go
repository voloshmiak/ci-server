package http

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

const indexFile = "index.html"

type Static struct {
	files fs.FS
	serve http.Handler
}

func NewStatic(dir string) *Static {
	files := os.DirFS(dir)
	return &Static{files: files, serve: http.FileServerFS(files)}
}

func (s *Static) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		rw.Header().Set("Allow", "GET, HEAD")
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name != "" && s.isFile(name) {
		s.serve.ServeHTTP(rw, r)
		return
	}
	if !s.isFile(indexFile) {
		http.NotFound(rw, r)
		return
	}
	fallback := r.Clone(r.Context())
	fallback.URL.Path = "/"
	s.serve.ServeHTTP(rw, fallback)
}

func (s *Static) isFile(name string) bool {
	info, err := fs.Stat(s.files, name)
	return err == nil && !info.IsDir()
}
