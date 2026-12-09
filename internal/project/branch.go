package project

import "strings"

const defaultBranch = "main"

var ErrMalformedBranch = NewValidationError("must not contain spaces or '..' or start with '-'")

type Branch struct {
	value string
}

func NewBranch(s string) (Branch, error) {
	if s == "" {
		return Branch{value: defaultBranch}, nil
	}
	if strings.HasPrefix(s, "-") || strings.Contains(s, "..") || strings.ContainsAny(s, " \t\r\n") {
		return Branch{}, ErrMalformedBranch
	}
	return Branch{value: s}, nil
}

func RestoreBranch(s string) Branch { return Branch{value: s} }

func (b Branch) String() string { return b.value }
