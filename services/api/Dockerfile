# syntax=docker/dockerfile:1.7
# Production image for folio-api: static binary on distroless, non-root (uid 65532).
ARG GO_VERSION=1.27

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOWORK=off GOFLAGS=-trimpath
COPY go.mod go.sum* ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/folio-api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/folio-api /folio-api
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/folio-api"]
