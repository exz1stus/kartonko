FROM golang:1.26.0 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o main ./cmd
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o worker ./cmd/worker

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y ca-certificates curl && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=builder /app/main .
COPY --from=builder /app/worker .

ENV GIN_MODE=release
CMD ["./main"]
