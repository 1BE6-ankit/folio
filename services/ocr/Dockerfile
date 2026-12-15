# syntax=docker/dockerfile:1.7
# Production image for folio-ocr: static binary on distroless, non-root (uid 65532).
ARG GO_VERSION=1.27

# Compile on the build machine's own arch and cross-compile to the target
# (pure Go, CGO off): `--platform linux/amd64` on an Apple-silicon Mac builds
# GKE-ready images natively instead of under emulation.
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
ENV CGO_ENABLED=0 GOWORK=off GOFLAGS=-trimpath
COPY go.mod go.sum* ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -tags nodynamic -ldflags="-s -w" -o /out/folio-ocr ./cmd/ocr
# distroless/static has no dynamic loader: fail the build if anything (e.g.
# purego, pulled in by gen2brain/webp without -tags nodynamic) makes the
# binary dynamically linked, instead of failing at container start.
RUN if grep -q "/lib/ld-" /out/folio-ocr; then echo "/out/folio-ocr is dynamically linked" >&2; exit 1; fi

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/folio-ocr /folio-ocr
USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/folio-ocr"]
