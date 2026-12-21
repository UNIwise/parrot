############################
# STEP 1 build base
############################
FROM golang:1.27.5-alpine3.24 AS build-base
# git is needed to fetch private UNIwise modules
RUN apk add --no-cache build-base=0.5-r4 git=2.54.1-r0 ca-certificates=20261020-r0
WORKDIR /build

# GOPRIVATE is a module path pattern, not a secret (hadolint DL3064 matches the name).
# hadolint ignore=DL3064
ENV GOPRIVATE=github.com/UNIwise/*

COPY go.mod go.sum ./
# The token exists only in this RUN's environment; it is never written to a layer.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=secret,id=go_modules_token \
    if [ -s /run/secrets/go_modules_token ]; then \
      token="$(cat /run/secrets/go_modules_token)" && \
      export GIT_CONFIG_COUNT=1 \
             GIT_CONFIG_KEY_0="url.https://x-access-token:${token}@github.com/UNIwise/.insteadOf" \
             GIT_CONFIG_VALUE_0="https://github.com/UNIwise/"; \
    fi && \
    go mod download

############################
# STEP 2 image base
############################
FROM alpine:3.24 AS image-base
WORKDIR /app
COPY --from=build-base /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
ENTRYPOINT ["/app/parrot", "serve"]

############################
# STEP 3 build executable
############################
FROM build-base AS builder
COPY . .
# The cache mount can be empty even when the layer above is reused (a pruned or
# fresh builder), so the build gets the token too.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=secret,id=go_modules_token \
    if [ -s /run/secrets/go_modules_token ]; then \
      token="$(cat /run/secrets/go_modules_token)" && \
      export GIT_CONFIG_COUNT=1 \
             GIT_CONFIG_KEY_0="url.https://x-access-token:${token}@github.com/UNIwise/.insteadOf" \
             GIT_CONFIG_VALUE_0="https://github.com/UNIwise/"; \
    fi && \
    CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -o /build/bin/parrot main.go

############################
# STEP 4 Finalize image
############################
FROM image-base
COPY LICENSE .
COPY --from=builder /build/bin/parrot parrot
