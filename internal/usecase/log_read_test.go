package usecase_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestReadLogReturnsChunksAfterSeq(t *testing.T) {
	tx := newFakeTx()
	b := newBuild(t, tx.addProject(t, "core", nil))
	reader := &fakeReader{
		builds: []*build.Build{b},
		logs: map[uuid.UUID][]build.LogChunk{b.ID(): {
			{Seq: 1, Text: "one"}, {Seq: 2, Text: "two"}, {Seq: 3, Text: "three"},
		}},
	}
	got, err := usecase.NewReadLog(reader).Execute(t.Context(), usecase.LogQuery{BuildID: b.ID(), AfterSeq: 1})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	want := []build.LogChunk{{Seq: 2, Text: "two"}, {Seq: 3, Text: "three"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("chunks mismatch (-want +got):\n%s", diff)
	}
}

func TestReadLogUnknownBuild(t *testing.T) {
	_, err := usecase.NewReadLog(&fakeReader{}).Execute(t.Context(), usecase.LogQuery{BuildID: uuid.NewV7()})
	if !errors.Is(err, build.ErrNotFound) {
		t.Errorf("Execute() error = %v, want %v", err, build.ErrNotFound)
	}
}
