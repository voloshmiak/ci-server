package project

import (
	"net/url"
	"strings"
)

var ErrMalformedRepoURL = NewValidationError("must be an http or https URL")

type RepoURL struct {
	value string
}

func NewRepoURL(s string) (RepoURL, error) {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || !isWebScheme(u.Scheme) || strings.HasPrefix(s, "-") {
		return RepoURL{}, ErrMalformedRepoURL
	}
	return RepoURL{value: s}, nil
}

func NewLocalRepoURL(absPath string) RepoURL {
	slashed := strings.ReplaceAll(absPath, `\`, "/")
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	u := url.URL{Scheme: "file", Path: slashed}
	return RepoURL{value: u.String()}
}

func RestoreRepoURL(s string) RepoURL { return RepoURL{value: s} }

func (r RepoURL) String() string { return r.value }

func isWebScheme(scheme string) bool {
	return scheme == "http" || scheme == "https"
}
