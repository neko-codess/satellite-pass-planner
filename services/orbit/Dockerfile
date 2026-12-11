# Orbit service: a static Go binary on a distroless base (no shell, non-root).
# Build from the repository root:  docker build -f services/orbit/Dockerfile .
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/orbit ./services/orbit/cmd/orbit

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/orbit /orbit
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/orbit"]
