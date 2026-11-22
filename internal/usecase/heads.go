package usecase

import "context"

type Heads interface {
	Head(ctx context.Context, repoURL, branch string) (string, error)
}
