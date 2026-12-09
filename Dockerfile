FROM --platform=$BUILDPLATFORM node:22-alpine AS web

WORKDIR /web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build

ARG TARGETOS=linux
ARG TARGETARCH

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN for cmd in api scheduler worker; do \
        CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/$cmd ./cmd/$cmd || exit 1; \
    done

FROM alpine:3.20 AS api

RUN apk add --no-cache ca-certificates \
    && adduser -D -u 10001 app \
    && mkdir -p /app/static \
    && chown app /app/static

COPY --from=build /out/api /usr/local/bin/api
COPY --from=web /web/dist /app/static

USER app
WORKDIR /app
EXPOSE 8080
CMD ["api"]

FROM alpine:3.20 AS scheduler

RUN apk add --no-cache ca-certificates git \
    && mkdir -p /repos

COPY --from=build /out/scheduler /usr/local/bin/scheduler

WORKDIR /app
EXPOSE 8080
CMD ["scheduler"]

FROM alpine:3.20 AS worker

RUN apk add --no-cache ca-certificates git

COPY --from=build /out/worker /usr/local/bin/worker

WORKDIR /app
CMD ["worker"]
