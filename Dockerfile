# syntax=docker/dockerfile:1

# ---- Build stage ----------------------------------------------------------
FROM golang:1.26-alpine AS build

WORKDIR /src

# Cache module downloads separately from source.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Build the static binary. CGO is off so the result has no libc dependency
# and can run on scratch. Templates are embedded via go:embed, so nothing
# else from the tree is needed at runtime.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /out/lumic ./cmd/server

# ---- Runtime stage (scratch) ---------------------------------------------
FROM scratch

# CA certificates so HTTPS calls to OpenAI/Anthropic/Gemini work.
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

# Minimal /etc/passwd so the container runs as an unprivileged user.
COPY --from=build /etc/passwd /etc/passwd

COPY --from=build /out/lumic /lumic

# Default config baked in; override by mounting your own or setting LUMIC_CONFIG.
COPY config.json /config.json
ENV LUMIC_CONFIG=/config.json

USER nobody
EXPOSE 8080

# No shell/curl on scratch, so the binary probes itself via its `health`
# subcommand (GET /healthz against the port from its own config).
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/lumic", "health"]

ENTRYPOINT ["/lumic"]
