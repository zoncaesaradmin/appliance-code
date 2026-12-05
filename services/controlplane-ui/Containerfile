# syntax=docker/dockerfile:1
#
# Built only on the Linux build server/CI, inside the shared dev
# container (see docs/dev-container.md) — never on a developer laptop.

# Build/tooling stages use BUILDPLATFORM (host-native node/go). Final runtime
# uses TARGETPLATFORM from buildah --arch. Cross-arch packaging must not RUN
# foreign-arch node/go under qemu (hangs on go build).
ARG UI_NODE_IMAGE=docker.io/library/node:22-alpine
ARG UI_GO_IMAGE=docker.io/library/golang:1.26
ARG UI_RUNTIME_IMAGE=alpine:3.24.1
ARG UI_WEB_DEPS_IMAGE=docker.io/library/node:22-alpine
# 0 = npm ci (online); 1 = copy node_modules from UI_WEB_DEPS_IMAGE (/deps)
ARG USE_PREBAKED_NPM=0
ARG RUNTIME_PREBAKED=0
# buildah does not auto-inject BuildKit platform ARGs; packaging passes these.
ARG BUILDPLATFORM

# Fixed stage names (not deps-${USE_PREBAKED_NPM}): buildah does not treat
# ARG-expanded FROM targets as prior stages and tries to pull "deps-0" as an
# image short-name instead.
FROM --platform=$BUILDPLATFORM ${UI_NODE_IMAGE} AS deps-online
RUN mkdir -p /deps/node_modules

FROM --platform=$BUILDPLATFORM ${UI_WEB_DEPS_IMAGE} AS deps-offline
# Online builds still instantiate this stage with the stock node image; ensure
# /deps exists so COPY --from=deps-offline always succeeds. Offline builds use
# a prebaked image that already has /deps/node_modules.
RUN mkdir -p /deps/node_modules

# Frontend build stage: compiles the React/Vite SPA into dist/.
FROM --platform=$BUILDPLATFORM ${UI_NODE_IMAGE} AS web-build
ARG USE_PREBAKED_NPM
WORKDIR /src
COPY package.json package-lock.json ./
COPY tsconfig.json index.html app.html geo.html provider.html ./
COPY scripts ./scripts
COPY src ./src
# Vite copies public/ into the static bundle. Keep the offline brand assets,
# manifest, and service worker in the production image as well as local builds.
COPY public ./public
COPY --from=deps-online /deps/node_modules /prebaked-online/node_modules
COPY --from=deps-offline /deps/node_modules /prebaked-offline/node_modules
RUN set -eux; \
    if [ "${USE_PREBAKED_NPM}" = "1" ]; then \
      cp -a /prebaked-offline/node_modules ./node_modules; \
    else \
      npm ci; \
    fi
RUN npm run build

# Build stage: compiles a fully static binary with the same
# version/commit/build-time ldflags as `make build`. Builds from the
# vendored module tree (-mod=vendor), so this step needs no network
# access at all.
FROM --platform=$BUILDPLATFORM ${UI_GO_IMAGE} AS build
WORKDIR /src
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
ARG TARGETARCH
RUN test -n "${TARGETARCH}" || (echo "TARGETARCH is required (pass --arch from TARGET_ARCH); no default" >&2; exit 1)
RUN GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -mod=vendor \
    -ldflags "-X appliance-code/services/controlplane-ui/internal/version.Version=${VERSION} \
              -X appliance-code/services/controlplane-ui/internal/version.Commit=${COMMIT} \
              -X appliance-code/services/controlplane-ui/internal/version.BuildTime=${BUILD_TIME}" \
    -o /out/appliance-ui ./cmd/appliance-ui

# Final stage: small Alpine runtime with the static Go binary,
# compiled SPA bundle, CA bundle, tzdata, and entrypoint.
FROM ${UI_RUNTIME_IMAGE}
ARG RUNTIME_PREBAKED
RUN set -eux; \
    if [ "${RUNTIME_PREBAKED}" != "1" ]; then \
      apk add --no-cache bash ca-certificates tzdata; \
    fi; \
    addgroup -S -g 10002 appliance-ui; \
    adduser -S -D -H -u 10002 -G appliance-ui appliance-ui
COPY --from=build /out/appliance-ui /appliance-ui
COPY --from=web-build /src/bin/dist /opt/appliance-ui/dist
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 0755 /usr/local/bin/entrypoint.sh
USER 10002:10002
ENV APPLIANCE_UI_STATIC_DIR=/opt/appliance-ui/dist
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
