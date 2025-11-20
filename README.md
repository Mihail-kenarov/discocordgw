**Overview**
- This repo provides an API Gateway for DiscoCord services. It now uses NGINX as the public-facing reverse proxy with basic rate limiting and CORS, forwarding to a Go-based gateway which fans out to backend services (Users, Guilds, Chat).

**Architecture**
- NGINX: Public entrypoint on `:8090`, handles CORS, rate limiting, request forwarding.
- Go Gateway (`main.go`): Reverse proxies to downstream services (`USER_SERVICE_URL`, `GUILD_SERVICE_URL`, `CHAT_SERVICE_URL`).
- Downstream Services: User Service (default `http://discocord_us:8081`), Guild Service (default `http://discocord_gs:8082`), and Chat Service (default `http://discocord_cs:8083`).

**Key Features**
- No authentication enforced yet; the gateway simply proxies requests downstream.
- Reverse proxy via NGINX (`nginx/nginx.conf`).
- Basic load balancing via container scaling of the Go gateway behind NGINX.
- Rate limiting: 20 requests/second per client IP (burst 40) in NGINX.
- CORS enforcement: only allows the frontend origin `https://stricken-emerie-presentively.ngrok-free.dev`.

**CORS Policy**
- Browser requests must originate from `https://stricken-emerie-presentively.ngrok-free.dev`.
- NGINX adds `Access-Control-Allow-*` headers only when the `Origin` matches.
- Requests with an `Origin` header that does not match are rejected with HTTP 403.
- Non-browser clients (without an `Origin` header) are allowed by default.

**Rate Limiting**
- NGINX `limit_req_zone $binary_remote_addr zone=api:10m rate=100r/s;`
- Applied globally with `burst=200 nodelay`.
- Adjust values in `nginx/nginx.conf` if needed.

**Load Balancing**
- NGINX forwards to the Go gateway service name `discocordgw` inside the docker network.
- Scale the gateway with Docker Compose to distribute traffic across multiple containers:
  - `docker compose up -d --build --scale gateway=2`
- NGINX uses Docker DNS to resolve the service IPs and will route to replicas over time.

**Files**
- `nginx/nginx.conf`: NGINX reverse proxy, CORS checks, and rate limiting.
- `docker-compose.yml`: Orchestrates NGINX + gateway, exposes `8090:80`.
- `Dockerfile`: Multi-stage build for a static gateway binary.
- `main.go`: Gin-based gateway that reverse proxies specific routes to services.

**Run Locally (Docker Compose)**
- Prereqs: Docker Desktop 4+, Docker Compose v2.
- Optional: set downstream service URLs via environment or `.env`:
  - `USER_SERVICE_URL=http://discocord_us:8081`
  - `GUILD_SERVICE_URL=http://discocord_gs:8082`
  - `CHAT_SERVICE_URL=http://discocord_cs:8083`
- Start:
  - `docker compose up -d --build`
  - Optionally scale the gateway: `docker compose up -d --build --scale gateway=2`
  - Gateway entrypoint: `http://localhost:8090/`
  - NGINX health: `http://localhost:8090/nginx/healthz`

**Deploy (PowerShell script)**
- `deploy.ps1` uses Docker Compose to start NGINX and the gateway on network `discocord_net` and maps `8090:80`.
- You can scale the gateway by editing the script or running `docker compose --scale gateway=N`.

**Design Notes**
- Why NGINX in front of Go?
  - Centralized rate limiting, CORS handling, and future WAF rules.
  - Easy horizontal scaling by adding more gateway containers.
- Why keep the Go reverse proxy?
  - Keeps existing service routing logic and compatibility.
  - NGINX focuses on edge concerns; Go maintains per-route service mapping.
- Future: If you prefer NGINX to route directly to `discocord_us` and `discocord_gs` (with NGINX upstream blocks per service), you can move the path routing into `nginx.conf` and simplify `main.go` to only provide health.

**Security**
- CORS strict to the ngrok FE origin.
- Propagates `X-Forwarded-*` headers for traceability.
- Consider adding TLS termination on NGINX for non-local deployments.

**Troubleshooting**
- 403 from browser: ensure the browser is calling from `https://stricken-emerie-presentively.ngrok-free.dev` and not from another origin.
- 429 responses: rate limit hit; raise limits in `nginx/nginx.conf` if appropriate.
- Upstream unreachable: check container names, network `discocord_net`, and that user/guild services are reachable from the gateway.
