FROM docker.io/library/golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api api
COPY design design
COPY internal internal
FROM build AS control-build
COPY cmd/paradise-api cmd/paradise-api
COPY cmd/paradise-controller cmd/paradise-controller
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -o /out/ ./cmd/paradise-api ./cmd/paradise-controller
FROM build AS runtime-build
COPY cmd/paradise-reference-runtime cmd/paradise-reference-runtime
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -o /out/paradise-reference-runtime ./cmd/paradise-reference-runtime

FROM scratch AS runtime-host
COPY --from=runtime-build /out/paradise-reference-runtime /paradise-reference-runtime
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 10001:10001
ENTRYPOINT ["/paradise-reference-runtime"]

FROM scratch AS control-plane
COPY --from=control-build /out/ /
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 10001:10001
