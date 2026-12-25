# syntax=docker/dockerfile:1.7

# -----------------------------------------------------------------------------
# Stage 1 — frontend
# -----------------------------------------------------------------------------
# $BUILDPLATFORM: the output is the same for every target, so never emulate it.
FROM --platform=$BUILDPLATFORM node:24-alpine AS frontend
WORKDIR /app/frontend

# Install deps first so the layer caches when only source changes.
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci

COPY frontend/ ./
RUN npm run build
# After this stage: /app/frontend/dist contains index.html + hashed assets.

# -----------------------------------------------------------------------------
# Stage 2 — backend (embeds the frontend dist via //go:embed)
# -----------------------------------------------------------------------------
# The latest Go, not go.mod's minimum, for its standard library security fixes.
FROM --platform=$BUILDPLATFORM golang:1-alpine AS backend
WORKDIR /app

# Module cache first.
COPY go.mod go.sum ./
RUN go mod download

# Source. Copy frontend/dist from the previous stage so //go:embed has files
# to bundle.
COPY main.go frontend.go ./
COPY internal/ ./internal/
COPY migrations/ ./migrations/
COPY --from=frontend /app/frontend/dist ./frontend/dist

# CGO off → fully static binary, cross-compiled for the target. Trim symbol
# tables for size. VERSION is passed in because .dockerignore excludes .git.
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags="-s -w -X main.version=$VERSION" -o /out/pb-wiki .

# -----------------------------------------------------------------------------
# Stage 3 — runtime
# -----------------------------------------------------------------------------
FROM alpine:3
RUN apk add --no-cache ca-certificates tini \
    && adduser -D -u 1000 pbwiki
WORKDIR /home/pbwiki

# PocketBase keeps pb_data beside the binary, so the binary has to be here for
# the data to land in the volume. The folder is made first because a new volume
# takes its owner from the image.
COPY --from=backend /out/pb-wiki ./pb-wiki
RUN mkdir pb_data && chown pbwiki:pbwiki pb_data
USER pbwiki

EXPOSE 8090
VOLUME ["/home/pbwiki/pb_data"]

# tini reaps zombies and forwards signals so Ctrl-C cleanly stops PocketBase.
ENTRYPOINT ["/sbin/tini", "--", "/home/pbwiki/pb-wiki"]
CMD ["serve", "--http", "0.0.0.0:8090"]
