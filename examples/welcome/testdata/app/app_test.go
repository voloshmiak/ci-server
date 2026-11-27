package app

import (
	"strings"
	"testing"
)

func TestBanner(t *testing.T) {
	got := Banner()
	for _, part := range []string{"api", "web", "app"} {
		if !strings.Contains(got, part) {
			t.Errorf("Banner() = %q, want it to mention %q", got, part)
		}
	}
}
