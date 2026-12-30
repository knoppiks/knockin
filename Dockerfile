# The build runs on the platform of the builder and cross-compiles, so it needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY . .
# go.mod names the Go version, because Renovate fixes a vulnerability in Go only there. If
# this image has another version, the go command downloads the right one and verifies it.
RUN GOTOOLCHAIN=$(sed -n 's/^toolchain //p' go.mod) \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /knockin ./cmd/knockin && mkdir /data

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG VERSION=dev
ARG REVISION=""
ARG CREATED=""
LABEL org.opencontainers.image.title="knockin" \
      org.opencontainers.image.description="Forward-auth server that admits a household by its IP address" \
      org.opencontainers.image.source="https://github.com/knoppiks/knockin" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="$VERSION" \
      org.opencontainers.image.revision="$REVISION" \
      org.opencontainers.image.created="$CREATED"
COPY --from=build /knockin /knockin
COPY LICENSE /licenses/LICENSE
# A new volume takes over the owner of this directory.
COPY --from=build --chown=65532:65532 /data /data
EXPOSE 3000
ENTRYPOINT ["/knockin"]
