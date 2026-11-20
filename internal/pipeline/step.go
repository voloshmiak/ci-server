package pipeline

import "context"

type Step interface {
	Name() string
	Execute(ctx context.Context, env *Env) error
}
