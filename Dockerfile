# Build stage
FROM golang:1.27-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -o pyarena .

# Runtime stage
FROM alpine:3.20
WORKDIR /app

COPY --from=builder /app/pyarena .
COPY templates ./templates
COPY static ./static

RUN mkdir -p /app/data
ENV PORT=8080
ENV PYARENA_DB=/app/data/pyarena_db.json

EXPOSE 8080
CMD ["./pyarena"]
