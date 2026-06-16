# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 \
    GOOS="${TARGETOS:-linux}" \
    GOARCH="${TARGETARCH:-$(go env GOARCH)}" \
    go build -trimpath -ldflags="-s -w" \
    -o /out/openai-tems-sso-oidc ./cmd/server

FROM alpine:3.22

LABEL org.opencontainers.image.source="https://github.com/otso2200/oai-Team-SSO-OIDC" \
      org.opencontainers.image.description="Minimal OpenID Connect Provider for OpenAI Business Custom OIDC SSO"

RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app \
    && mkdir -p /app/secrets /app/data \
    && chown -R app:app /app

WORKDIR /app
ENV PORT=8080

COPY --from=builder --chown=app:app /out/openai-tems-sso-oidc /usr/local/bin/openai-tems-sso-oidc

USER app
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT:-8080}/healthz" | grep -q '"status":"ok"'

ENTRYPOINT ["openai-tems-sso-oidc"]
