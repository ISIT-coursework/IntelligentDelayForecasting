FROM golang:1.26 AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY gen gen
COPY internal internal
COPY migrations migrations
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILT_AT=unknown
RUN pkg=$(go list ./internal/platform/buildinfo) && CGO_ENABLED=0 go build -trimpath -tags timetzdata -ldflags "-s -w -X $pkg.Version=$VERSION -X $pkg.Commit=$COMMIT -X $pkg.BuiltAt=$BUILT_AT" -o /core ./cmd/core

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=builder /core /app/core
COPY configs/config.example.yaml configs/
ENTRYPOINT ["/app/core"]
CMD ["serve","--role","all"]
