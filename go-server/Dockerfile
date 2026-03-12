# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder

WORKDIR /build

# Download modules first (cache layer)
COPY go.mod go.sum* ./
RUN go mod download

# Copy source and build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o fedlearn-server ./main.go

# ── Runtime stage ──────────────────────────────────────────────────────────────
FROM alpine:3.19

WORKDIR /app

# Add CA certificates for HTTPS calls
RUN apk --no-cache add ca-certificates

COPY --from=builder /build/fedlearn-server .
COPY --from=builder /build/frontend ./frontend

EXPOSE 6969

CMD ["./fedlearn-server"]