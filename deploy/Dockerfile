FROM docker.io/library/golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api api
COPY design design
COPY internal internal
COPY cmd/paradise-api cmd/paradise-api
COPY cmd/paradise-controller cmd/paradise-controller
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -o /out/ ./cmd/paradise-api ./cmd/paradise-controller
FROM scratch
COPY --from=build /out/ /
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 10001:10001
