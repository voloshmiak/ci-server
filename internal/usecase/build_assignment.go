package usecase

import (
	"uuid"

	"github.com/voloshmiak/ci-server/internal/pipeline"
)

type Assignment struct {
	BuildID uuid.UUID
	Project pipeline.Source
	Deps    []pipeline.Source
}
