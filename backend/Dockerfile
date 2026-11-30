FROM golang:1.26.1-alpine AS build

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal

FROM build AS build-api
RUN CGO_ENABLED=0 go build -o /orchestrator ./cmd/api

FROM build AS build-preview
RUN CGO_ENABLED=0 go build -o /preview ./cmd/preview

FROM build AS build-docker-preview
RUN CGO_ENABLED=0 go build -o /docker-preview ./cmd/docker-preview

FROM docker/buildx-bin:0.39.0@sha256:aa2eb88bded47a9ea6f6eb88eb2db525ac55c3fa10b7e0d683035d5e4acc2050 AS preview-buildx

FROM docker:28.3.2-cli@sha256:a07d3db92e0ca51de11fd47c9b45257a7c3d64a5b6dae2393382a86a100f42a5 AS docker-preview
COPY --from=preview-buildx /buildx /usr/local/libexec/docker/cli-plugins/docker-buildx
COPY --from=build-docker-preview /docker-preview /docker-preview
ENTRYPOINT ["/docker-preview"]
CMD []

FROM alpine:3.21 AS preview
COPY --from=build-preview /preview /preview
USER 65532:65532
EXPOSE 8081
CMD ["/preview"]

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build-api /orchestrator /app/orchestrator
USER 65532:65532
EXPOSE 8080
CMD ["/app/orchestrator"]
