# URL Shortener Service

[![CI](https://github.com/jarifMohammed/url-shortner-with-go/actions/workflows/ci.yml/badge.svg)](https://github.com/jarifMohammed/url-shortner-with-go/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)

High-performance URL shortener built with Go, PostgreSQL, Redis, and Docker.

## Features

- Cryptographically secure Base62 short code generation (`crypto/rand`)
- Collision-safe persistence with retry on PostgreSQL unique violation (`23505`)
- Redis cache-aside layer for low-latency redirects (10m TTL)
- Per-IP fixed-window rate limiting in Redis (10 req/min, fail-closed `503` on backend failure)
- Strict URL validation allowing only `http`/`https` schemes (prevents `javascript:` open-redirect payloads)
- Graceful shutdown handling (`SIGINT`/`SIGTERM`) with connection pool cleanup
- Layered architecture (`handler` → `service` → `repository`) with testable interfaces

---

## Architecture

```text
Client
  ↓ POST /shorten  |  GET /{short_code}
Go HTTP API (RateLimit middleware + CacheClient interface)
  ↓
Redis (redirect cache + per-IP rate limit counter)
  ↓ cache miss
PostgreSQL (pgxpool persistent storage)
```

---

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://postgres:pass@localhost:5432/shortener` | PostgreSQL connection URI |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `SERVER_ADDR` | `:8080` | HTTP listen address |

---

## Setup

### 1. Start Infrastructure

```bash
docker compose up -d
```

### 2. Create Database Table

```bash
docker exec -it shortener-db psql -U postgres -d shortener
```

```sql
CREATE TABLE IF NOT EXISTS urls (
    id           SERIAL PRIMARY KEY,
    short_code   VARCHAR(10) UNIQUE NOT NULL,
    original_url TEXT NOT NULL,
    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

### 3. Run Application

```bash
go run ./cmd
```

Server listens on `SERVER_ADDR` (default `http://localhost:8080`). Returned short URLs match the incoming request host and TLS state so the service works cleanly behind reverse proxies.

---

## API Endpoints

### Create Short URL

```http
POST /shorten
Content-Type: application/json

{"url": "https://example.com"}
```

Response:

```json
{
  "short_url": "http://localhost:8080/abc123"
}
```

### Redirect

```http
GET /{short_code}
```

Returns `302 Found` with the original URL (`404` if not found, `429` if rate-limited).

---

## Testing & CI

GitHub Actions (`.github/workflows/ci.yml`) runs `gofmt`, `go vet`, `go test -race` with coverage, and `go build` on every push and pull request.

```bash
gofmt -l .
go vet ./...
go test -race -cover ./...
go build ./...
```

---

## Demo & Walkthrough

> **Walkthrough Video:** _Add your 60-second Loom / YouTube walkthrough URL here once recorded._

```bash
# Create a short link
curl -X POST http://localhost:8080/shorten \
  -H "Content-Type: application/json" \
  -d '{"url":"https://example.com"}'

# Follow redirect header
curl -i http://localhost:8080/<short_code>
```

---

## License

Licensed under the [MIT License](./LICENSE).
