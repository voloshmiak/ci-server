package usecase

import "strconv"

type Field int

const (
	FieldName Field = iota + 1
	FieldRepoURL
	FieldBranch
	FieldDependsOn
)

func (f Field) String() string {
	switch f {
	case FieldName:
		return "Name"
	case FieldRepoURL:
		return "RepoURL"
	case FieldBranch:
		return "Branch"
	case FieldDependsOn:
		return "DependsOn"
	}
	return "Field(" + strconv.Itoa(int(f)) + ")"
}

type FieldError struct {
	Field Field
	Err   error
}

func (e *FieldError) Error() string { return e.Field.String() + ": " + e.Err.Error() }

func (e *FieldError) Unwrap() error { return e.Err }
