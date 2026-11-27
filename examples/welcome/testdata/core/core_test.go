package core

import "testing"

func TestGreeting(t *testing.T) {
	if got := Greeting("  CI "); got != "Hello, CI!" {
		t.Errorf("Greeting() = %q", got)
	}
}

func TestSum(t *testing.T) {
	if got := Sum(1, 2, 3); got != 6 {
		t.Errorf("Sum() = %d, want 6", got)
	}
}
