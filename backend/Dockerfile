# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Install build dependencies (gcc and musl-dev needed for CGO/SQLite)
RUN apk add --no-cache git gcc musl-dev

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=1 GOOS=linux go build -o server ./cmd/server/main.go

# Production stage
FROM alpine:3.23

# Install runtime dependencies
# mariadb-connector-c fournit le plugin caching_sha2_password, indispensable
# pour s'authentifier sur MySQL 8 avec le client MariaDB d'Alpine.
RUN apk add --no-cache \
    mysql-client \
    mariadb-connector-c \
    postgresql-client \
    ca-certificates \
    tzdata \
    wget

WORKDIR /app

# Copy the binary from builder
COPY --from=builder /app/server .

# Create directories
RUN mkdir -p /app/backups /app/data

# Expose port
EXPOSE 8081

# Environnement et version injectés par la pipeline CI/CD :
#   push sur main -> APP_ENV=development, APP_VERSION=dev-<sha>
#   tag vX.Y.Z    -> APP_ENV=production,  APP_VERSION=X.Y.Z
ARG APP_ENV=development
ARG APP_VERSION=local
ENV APP_ENV=${APP_ENV}
ENV APP_VERSION=${APP_VERSION}

# Set environment variables
ENV PORT=8081
ENV DB_PATH=/app/data/safebase.db
ENV BACKUP_DIR=/app/backups

# Run the server
CMD ["./server"]
