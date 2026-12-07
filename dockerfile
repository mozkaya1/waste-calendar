FROM golang:1.23-alpine AS builder

WORKDIR /src

# Copy go files and donwload modules ...
COPY go.mod go.sum* ./
RUN if [ -f go.mod ]; then go mod download; fi

# Copy source - template 
COPY main.go handlers.go waste.go ./
COPY templates/ ./templates/

# Initialize go.mod automatically if you haven't run `go mod init` yet
RUN if [ ! -f go.mod ]; then go mod init github.com/mozkaya1/waste-calendar.git; fi

# Build a static Linux binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/musti-waste .

# --- Alpine OS ---
FROM alpine:3.20

# tzdata is required so time.LoadLocation("Europe/Amsterdam") 
# ca-certificates is required for HTTPS requests to wasteprod2api.ximmio.com
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/musti-waste /app/musti-waste

USER appuser
ENV LISTEN_ADDR=:8080
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/health || exit 1

ENTRYPOINT ["/app/musti-waste"]
