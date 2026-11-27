package welcome_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/voloshmiak/ci-server/examples/welcome"
)

func TestWelcomeLayout(t *testing.T) {
	for _, name := range []string{"core", "api", "web", "app", "broken-demo"} {
		if _, err := fs.Stat(welcome.FS, name+"/go.mod.txt"); err != nil {
			t.Errorf("%s: go.mod.txt missing: %v", name, err)
		}
	}
	mod, err := fs.ReadFile(welcome.FS, "app/go.mod.txt")
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if !strings.Contains(string(mod), "/deps/core") {
		t.Errorf("app/go.mod.txt = %q, want it to contain /deps/core", mod)
	}
}
