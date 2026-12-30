# Multi-stage static build for LinkLab (amd64 / arm64)
FROM node:22-alpine AS web
WORKDIR /src/web
RUN corepack enable && corepack prepare pnpm@12 --activate
COPY web/package.json web/pnpm-lock.yaml* web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ .
RUN pnpm run build

FROM golang:1.24-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./internal/api/webdist
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/linklab ./cmd/linklab
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/linklab-agent ./cmd/linklab-agent

FROM alpine:3.21
RUN apk add --no-cache ca-certificates iproute2 nftables tzdata
COPY --from=go-build /out/linklab /usr/local/bin/linklab
COPY --from=go-build /out/linklab-agent /usr/local/bin/linklab-agent
EXPOSE 8420
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/linklab", "serve", "--data-dir", "/data"]
