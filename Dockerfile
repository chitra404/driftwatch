
# syntax=docker/dockerfile:1

# Stage 1: Build the DriftWatch binary
FROM golang:1.27-alpine AS build

ARG VERSION=v1

WORKDIR /src

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X github.com/chitra404/driftwatch/internal/cli.version=${VERSION}" \
    -o /out/driftwatch ./cmd/driftwatch

# Stage 2: Terraform
FROM docker.io/hashicorp/terraform:1.17.3 AS terraform

# Stage 3: Conftest
FROM docker.io/openpolicyagent/conftest:v0.71.1 AS conftest

# Stage 4: Runtime image
FROM alpine:3.24

RUN apk add --no-cache ca-certificates \
    && addgroup -S appuser \
    && adduser -S -G appuser -u 10001 appuser \
    && mkdir -p /work /tmp/driftwatch \
    && chown -R appuser:appuser /work /tmp/driftwatch \
    && chmod 1777 /tmp

COPY --from=terraform /bin/terraform /usr/local/bin/terraform
COPY --from=conftest /conftest /usr/local/bin/conftest
COPY --from=build /out/driftwatch /usr/local/bin/driftwatch

COPY --chown=appuser:appuser policy /opt/driftwatch/policy

ENV HOME=/tmp \
    DRIFTWATCH_POLICY_DIR=/opt/driftwatch/policy

LABEL org.opencontainers.image.title="DriftWatch" \
      org.opencontainers.image.description="Terraform drift and compliance checker (read-only plan + OPA/Conftest policy)" \
      org.opencontainers.image.source="https://github.com/chitra404/driftwatch" \
      org.opencontainers.image.licenses="NOASSERTION"

USER 10001:10001

WORKDIR /work

ENTRYPOINT ["driftwatch"]
CMD ["help"]

