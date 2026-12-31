# syntax=docker/dockerfile:1
# Copyright (c) 2027 Keymaster Team
# Keymaster - SSH key management system
# This source code is licensed under the MIT license found in the LICENSE file.

# The Keymaster server: see "In a container" in DOCUMENTATION.md, and
# contrib/docker for a compose file.

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .

FROM source AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev COMMIT= DATE=
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    set -e; \
    tags=$(go run ./tools/buildtags server); \
    vars=github.com/toeirei/keymaster/v2/buildvars; \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -tags "$tags" \
      -ldflags "-s -w -X $vars.Version=$VERSION -X $vars.Commit=$COMMIT -X $vars.Date=$DATE" -o /out/keymaster .; \
    mkdir /out/data

# the licences of what is in the binary have to come with it
FROM source AS licenses
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    export GOFLAGS="-tags=$(go run ./tools/buildtags server)"; bash scripts/gen_notice.sh --save /licenses

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/keymaster /usr/local/bin/keymaster
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=licenses /src/LICENSE /src/NOTICE.md /usr/share/doc/keymaster/
COPY --from=licenses /licenses /usr/share/doc/keymaster/third_party_licenses
# database and configuration; the log goes to the container's output
ENV XDG_CONFIG_HOME=/data KEYMASTER_LOGGING_PATH=
WORKDIR /data
VOLUME /data
EXPOSE 8443
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s CMD ["keymaster", "server", "status", "--check"]
ENTRYPOINT ["keymaster"]
CMD ["serve", "-vv"]
