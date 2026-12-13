FROM golang:1.27-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS builder

WORKDIR /app

# Only need the module file and source — all assets are embedded via go:embed
COPY go.mod ./
COPY . .

RUN CGO_ENABLED=0 GOARCH=amd64 GOOS=linux go build -o /portfolio ./cmd/server/

FROM gcr.io/distroless/base:nonroot@sha256:90ec1ffea069bc956aefca8e868eaf22db7126950e25fc63913c07a5c518ec75

COPY --from=builder /portfolio /portfolio

EXPOSE 8080

ENTRYPOINT ["/portfolio"]
