FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY --from=toyonix . .
COPY upstream-services.patch /tmp/upstream-services.patch
RUN git apply --recount /tmp/upstream-services.patch
COPY upstream_client.go internal/npm/upstream_service.go
COPY upstream_sync.go upstream_sync_test.go internal/sync/
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -o /npm-sync ./cmd/npm-sync

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /npm-sync /usr/local/bin/npm-sync
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/npm-sync"]
