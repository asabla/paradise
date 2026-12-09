FROM golang:1.24-alpine AS build
WORKDIR /src
COPY main.go capabilities.json ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /reference-agent main.go

FROM scratch
COPY --from=build /reference-agent /reference-agent
USER 10001:10001
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/reference-agent"]
