# Stage 1: Build static Go binary
FROM golang:1.23-bookworm AS builder

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/seed ./cmd/seed

# Stage 2: Minimal runtime with poppler-utils (pdftotext) and non-root user
FROM debian:bookworm-slim

RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates poppler-utils && \
    rm -rf /var/lib/apt/lists/* && \
    useradd --create-home --shell /bin/false appuser

WORKDIR /app
COPY --from=builder /out/server /app/server
COPY --from=builder /out/migrate /app/migrate
COPY --from=builder /out/seed /app/seed

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/server"]
