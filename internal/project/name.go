package project

import "regexp"

const namePattern = `^[a-z0-9][a-z0-9._-]{0,62}$`

var nameRegexp = regexp.MustCompile(namePattern)

var (
	ErrEmptyName     = NewValidationError("must not be empty")
	ErrMalformedName = NewValidationError("must match " + namePattern)
)

type Name struct {
	value string
}

func NewName(s string) (Name, error) {
	if s == "" {
		return Name{}, ErrEmptyName
	}
	if !nameRegexp.MatchString(s) {
		return Name{}, ErrMalformedName
	}
	return Name{value: s}, nil
}

func RestoreName(s string) Name { return Name{value: s} }

func (n Name) String() string { return n.value }
