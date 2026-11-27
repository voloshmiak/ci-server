package web

import (
	"testing"
	"time"

	"example/core"
)

func TestMessage(t *testing.T) {
	time.Sleep(2 * time.Second)
	if got, want := Message(), core.Greeting("web"); got != want {
		t.Errorf("Message() = %q, want %q", got, want)
	}
	if got := core.Sum(2, 3); got != 5 {
		t.Errorf("core.Sum() = %d, want 5", got)
	}
}
