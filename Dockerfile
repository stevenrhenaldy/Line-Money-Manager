# Stage 1: Build Svelte + Tailwind/daisyUI LIFF SPA
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /app/frontend

COPY frontend/package*.json ./
RUN npm ci

COPY frontend/ ./
# Shown in Settings > General. CI passes the release tag.
ARG APP_VERSION=dev
RUN VITE_APP_VERSION="$APP_VERSION" npm run build

# Stage 2: Build Go server & CLI binaries
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend-builder
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /app/backend

RUN apk add --no-cache git ca-certificates tzdata

COPY backend/go.mod backend/go.sum* ./
RUN go mod download && go mod verify

COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-s -w" -o /out/server ./cmd/server
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-s -w" -o /out/cli ./cmd/cli

# Stage 3: Minimal production runtime
FROM alpine:3.25
WORKDIR /app

# zbarimg opens receipt photos through ImageMagick, whose JPEG and WebP readers are separate
# packages. Without them those photos cannot be read and no QR code is found.
# apk upgrade brings security fixes newer than the base image.
RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates tzdata font-droid font-droid-nonlatin \
        zbar imagemagick imagemagick-jpeg imagemagick-webp \
    && addgroup -S -g 10001 appgroup \
    && adduser -S -u 10001 -G appgroup appuser \
    && install -d -m 700 -o appuser -g appgroup /data/photos
# The user has a fixed ID so photos in the volume stay readable after the image is rebuilt.
# The folder is there for the volume to take its owner from; PHOTO_DIR switches photos on.

COPY --from=backend-builder /out/server /app/server
COPY --from=backend-builder /out/cli /app/cli
COPY --from=backend-builder /app/backend/assets /app/assets
COPY --from=frontend-builder /app/frontend/dist /app/public

ENV STATIC_DIR=/app/public \
    APP_ENV=production \
    APP_PORT=8080

USER appuser
EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 CMD wget -qO- http://127.0.0.1:8080/health || exit 1

CMD ["/app/server"]
