package broken

import "testing"

func TestBroken(t *testing.T) {
	t.Fatal("this test is broken on purpose: it shows how a failed build looks")
}
