package pipeline

import "context"

type sequence struct {
	name  string
	steps []Step
}

func Sequence(name string, steps ...Step) Step {
	return &sequence{name: name, steps: steps}
}

func (s *sequence) Name() string { return s.name }

func (s *sequence) Execute(ctx context.Context, env *Env) error {
	for _, step := range s.steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := step.Execute(ctx, env); err != nil {
			return err
		}
	}
	return nil
}
