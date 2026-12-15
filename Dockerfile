# syntax=docker/dockerfile:1

FROM golang:1.23-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go test ./... \
    && go vet ./... \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rune .

FROM alpine:3.22

ARG VCS_REF=unknown

LABEL org.opencontainers.image.title="Rune" \
    org.opencontainers.image.description="Simultaneous-action hidden-role survival game" \
    org.opencontainers.image.source="https://git.skrittle.net/rebel_alliance/rune" \
    org.opencontainers.image.revision="$VCS_REF"

RUN addgroup -S rune && adduser -S -G rune -u 10001 rune

WORKDIR /app

COPY --from=build --chown=rune:rune /out/rune /usr/local/bin/rune
COPY --from=build --chown=rune:rune /src/static /app/static

USER rune

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/rune"]
CMD ["-address", "http://0.0.0.0", "-port", "8080"]
