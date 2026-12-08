# Building the server with itself

Flocci can build its own repository. The repository has a `go.mod` in its root, so the Go toolchain is detected and the build runs `go build ./...` and `go test ./...` inside a `golang:1.27-alpine` container. Neither command needs Docker, PostgreSQL, network access to a git server or the `web/dist` directory: database tests are skipped without `TEST_POSTGRES_DSN`, Docker tests are skipped without `TEST_DOCKER=1`, and the git tests are skipped when `git` is missing from the image.

## From GitHub

Once the repository is published, run the end-to-end check with its URL:

```sh
SELF_REPO_URL=https://github.com/voloshmiak/ci-server.git bash scripts/e2e.sh
```

`SELF_REPO_BRANCH` selects the branch and defaults to `main`.

## From a local clone

The API accepts only `http` and `https` repository URLs, so a local checkout is served over plain HTTP with git's dumb protocol:

```sh
tmp=$(mktemp -d)
git clone --bare . "$tmp/ci-server.git"
git -C "$tmp/ci-server.git" update-server-info
(cd "$tmp" && python -m http.server 8765 --bind 0.0.0.0) &
SELF_REPO_URL=http://host.docker.internal:8765/ci-server.git \
SELF_REPO_BRANCH=implementation \
bash scripts/e2e.sh
```

Containers reach the host as `host.docker.internal`. Stop the Python server afterwards.

## What the script does

After the usual checks (welcome products, restart, `CI_PORT`), `scripts/e2e.sh` creates a project named `ci-server` through `POST /api/projects`, triggers a run, waits for it to reach `success` and prints the tail of the build log. The wait is bounded by `E2E_TIMEOUT` seconds (default 180). On failure the log tail is printed and the script exits non-zero.

A typical run downloads Go modules inside the container, so the first self-build takes about two minutes.
