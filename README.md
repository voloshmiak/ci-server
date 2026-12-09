# Flocci

Flocci is a small continuous integration server written in Go.

## Quick start

```sh
git clone https://github.com/voloshmiak/ci-server.git
cd ci-server
docker compose up
```

Open http://localhost:8080. Docker with Compose is the only requirement.

Compose pulls prebuilt `api`, `scheduler` and `worker` images for `linux/amd64` and `linux/arm64` from `ghcr.io/voloshmiak/ci-server`. They are published from `main` by the `images` workflow. To run local changes, build the images from source:

```sh
docker compose up --build
```

Set `CI_PORT` to publish the web interface on another port:

```sh
CI_PORT=9090 docker compose up
```

## Running without Compose

Copy `.env.example` to `.env`, start PostgreSQL, build the interface with `npm run build` in `web` and start the services from the repository root:

```sh
go run ./cmd/scheduler
go run ./cmd/api
go run ./cmd/worker
```

The api and the scheduler listen on `HTTP_PORT`, so locally they need different values. The example file gives the api `8080` and expects the scheduler at `SCHEDULER_URL=http://localhost:8081`, so start the scheduler with `HTTP_PORT=8081`.

## Services

- `cmd/api` serves the web interface, the public REST API and the server-sent event streams.
- `cmd/scheduler` owns the queue, polls repositories every 60 seconds, leases builds to workers and expires lost workers.
- `cmd/worker` has no database access. It leases a build from the scheduler, clones the repository, runs every step in a fresh container through the Docker API and streams the log back.

Scale the workers with:

```sh
docker compose up --scale worker=3
```

## Security

Flocci is meant for local use with trusted code only.

- The worker mounts `/var/run/docker.sock`, which gives it full control of the Docker host. Build containers do not get the socket and run with CPU and memory limits, but they execute whatever the registered repository contains. Do not register repositories you do not trust.
- The web interface and the API have no authentication. Compose publishes them on all interfaces, so do not expose `CI_PORT` to an untrusted network.
