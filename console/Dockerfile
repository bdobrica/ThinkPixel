FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS build
ARG TARGETOS=linux
ARG TARGETARCH=arm64
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=web /web/dist ./internal/webassets/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -trimpath -ldflags="-s -w" \
    -o /out/thinkpixel-console ./cmd/thinkpixel-console

FROM gcr.io/distroless/static-debian13:nonroot
LABEL org.opencontainers.image.title="ThinkPixel Console" \
      org.opencontainers.image.description="Unified user-facing ThinkPixel Console (Go BFF + React SPA)" \
      org.opencontainers.image.source="https://github.com/bdobrica/ThinkPixel" \
      org.opencontainers.image.licenses="Apache-2.0"

COPY --from=build --chown=65532:65532 /out/thinkpixel-console /thinkpixel-console
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/thinkpixel-console"]
