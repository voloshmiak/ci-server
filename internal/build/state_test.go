package build

import (
	"errors"
	"testing"
)

func TestTransitions(t *testing.T) {
	type transition struct {
		name string
		call func(State) (State, error)
	}
	transitions := []transition{
		{"Start", State.Start},
		{"Succeed", State.Succeed},
		{"Fail", State.Fail},
		{"Skip", State.Skip},
	}
	allowed := map[Status]map[string]Status{
		StatusQueued:  {"Start": StatusRunning, "Skip": StatusSkipped},
		StatusRunning: {"Succeed": StatusSuccess, "Fail": StatusFailed},
	}
	statuses := []Status{StatusQueued, StatusRunning, StatusSuccess, StatusFailed, StatusSkipped}
	for _, from := range statuses {
		for _, tr := range transitions {
			t.Run(string(from)+"."+tr.name, func(t *testing.T) {
				state, err := ParseStatus(from)
				if err != nil {
					t.Fatal(err)
				}
				next, err := tr.call(state)
				want, ok := allowed[from][tr.name]
				if !ok {
					if !errors.Is(err, ErrInvalidTransition) {
						t.Fatalf("err = %v, want ErrInvalidTransition", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if next.Status() != want {
					t.Fatalf("status = %s, want %s", next.Status(), want)
				}
			})
		}
	}
}

func TestParseStatusRejectsUnknown(t *testing.T) {
	if _, err := ParseStatus("bogus"); err == nil {
		t.Fatal("expected error")
	}
}
