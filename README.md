# URL Shortener Service

High-performance URL shortener built with Go, PostgreSQL, Redis, and Docker.

##  Features

- Custom Base62 short code generation
- PostgreSQL storage with connection pooling (pgxpool)
- Redis caching for fast redirects
- Redis-based rate limiting (per IP)
- Graceful shutdown handling
- Clean layered architecture

---

##  Architecture

```
Client  
↓  
Go HTTP API  
↓  
Redis (Cache + Rate Limit)  
↓  
PostgreSQL (Persistent Storage)
```

---

##  Tech Stack

- Go
- Environment-based configuration with local defaults
- Unit tests for service, handler, and Base62 generation
---

## 🔧 Setup

### 1. Start Infrastructure

```bash
docker compose up -d
```

### 2.  Create Database Table

```bash
docker exec -it shortener-db psql -U postgres -d shortener
```

```sql
CREATE TABLE urls (
    id SERIAL PRIMARY KEY,
    short_code VARCHAR(10) UNIQUE NOT NULL,
    original_url TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

### 3. Run Application

```bash
Server runs on the address in `SERVER_ADDR`.
```

Server runs on: `http://localhost:8080`

  "short_url": "http://your-host:8080/abc123"


The returned host matches the incoming request host, so it works behind proxies and in non-local environments.
##  API Endpoints


##  Testing

Run the full test suite with:

```bash
go test ./...
```
POST /shorten
```

**Request:**
```json
{
  "url": "https://example.com"
}
```

**Response:**
```json
{
  "short_url": "http://localhost:8080/abc123"
}
```

### Redirect

```
GET /{short_code}
```

Redirects to original URL.

---

##  Rate Limiting

- 10 requests per minute per IP
- Implemented using Redis `INCR` + `EXPIRE`

---

##  Performance

- Concurrent request handling using Go HTTP server
- Redis cache reduces DB load
- PostgreSQL connection pooling via pgxpool

---

##  Graceful Shutdown

- Handles `SIGINT`/`SIGTERM`
- Closes DB pool and Redis safely
- Allows in-flight requests to complete

---

##  Future Improvements

- URL expiration support
- Click analytics
- Authentication
- Distributed ID generation