**Purpose**
- This guide explains how the gateway stack is set up and how to run, configure, and operate it locally and in CI/CD.

**Components**
- NGINX (edge): Reverse proxy, CORS enforcement, rate limiting. Config: `nginx/nginx.conf`
- Go Gateway: Route-aware reverse proxy to backend services. Entry: `main.go`
- Docker Compose: Orchestrates NGINX + Go gateway. File: `docker-compose.yml`
- Deployment Script: PowerShell wrapper using Compose. Script: `deploy.ps1`

**Prerequisites**
- Docker Desktop (Compose v2)
- PowerShell 7+ (for `deploy.ps1`), or use raw `docker compose` commands
- Optional: `.env` file for service URLs

**Ports**
- External: `8090` → NGINX `:80` (see `docker-compose.yml:29`)
- Internal: Go gateway listens on `:8080` inside the Docker network

**Quick Start**
- Build and start the stack:
  - `docker compose up -d --build`
  - Entrypoint: `http://localhost:8090/`
  - NGINX health: `http://localhost:8090/nginx/healthz`

**Environment Variables**
- `USER_SERVICE_URL` (default `http://discocord_us:8081`) - see `docker-compose.yml:16`
- `GUILD_SERVICE_URL` (default `http://discocord_gs:8082`) - see `docker-compose.yml:17`
- `CHAT_SERVICE_URL` (default `http://discocord_cs:8083`) - see `docker-compose.yml:18`
- Set via `.env` (repo root) or inline: `USER_SERVICE_URL=http://host:port GUILD_SERVICE_URL=http://host:port CHAT_SERVICE_URL=http://host:port docker compose up -d`

**CORS and Origin Enforcement (NGINX)**
- Allowed frontend origin is strictly enforced:
  - `nginx/nginx.conf:37` — set `if ($http_origin = "https://stricken-emerie-presentively.ngrok-free.dev") { ... }`
  - `nginx/nginx.conf:40` — `Access-Control-Allow-Origin` reflects matching origin
  - `nginx/nginx.conf:46-47` — non-matching `Origin` → HTTP 403
- To allow a different FE origin, change the URL at `nginx/nginx.conf:37`.
- Preflight requests are handled at `nginx/nginx.conf:49-52` with a 204 response.

**Rate Limiting (NGINX)**
- Defined per client IP in a shared memory zone:
  - `nginx/nginx.conf:22` — `limit_req_zone $binary_remote_addr zone=api:10m rate=100r/s;`
- Applied globally for requests with a burst allowance:
  - `nginx/nginx.conf:55` — `limit_req zone=api burst=200 nodelay;`
- Tuning:
  - For stricter limits, lower `rate` and/or `burst`.
  - For more permissive limits, raise `rate` and/or `burst`.

**Load Balancing and Scaling**
- Scale the Go gateway behind NGINX:
  - `docker compose up -d --build --scale gateway=2`
- NGINX proxies to the gateway service name resolved by Docker DNS:
  - `nginx/nginx.conf:68` — `proxy_pass http://$gw_host:8080;`
  - `nginx/nginx.conf:29` — maps `$gw_host` to `discocordgw` (Compose service hostname)

**Building the Gateway Image**
- Multi-stage build compiles the Go binary inside the container:
  - See `Dockerfile:1` — builder stage (golang), runtime stage (alpine)

**Deployment Script (PowerShell)**
- Uses Compose to build and run the stack, with optional scaling:
  - Script: `deploy.ps1:1`
  - Network: ensures `discocord_net` exists
  - Start/scale: `docker compose up -d --build --scale gateway=$SCALE_GATEWAY`

**Logs and Troubleshooting**
- NGINX access/error logs (inside container): `/var/log/nginx/` (see `nginx/nginx.conf:10-11`)
- Common issues:
  - 403 from browser: request origin must be `https://stricken-emerie-presentively.ngrok-free.dev` (or update `nginx/nginx.conf:37`).
  - 429 responses: rate limit hit; raise values in `nginx/nginx.conf:22` and `nginx/nginx.conf:55`.
  - Upstream errors (502/504): check gateway health and downstream service URLs; verify Compose network (`discocord_net`).

**Extending**
- Add new routes in the Go gateway (`main.go`) or move route logic into NGINX with dedicated `location` blocks.
- Add TLS termination by placing certs in the NGINX container and enabling `listen 443 ssl;` with proper `ssl_certificate` settings.

**Security Testing (ZAP)**
- CI: A dedicated `test_security` stage runs an OWASP ZAP baseline (passive) scan against the gateway container and uploads `zap_report.html`/`zap_report.xml` as artifacts. See `.gitlab-ci.yml:test_security_zap_baseline`.
- Optional full scan: Manual job `test_security_zap_full` performs an intrusive active scan and publishes `zap_full.html`.
- Local baseline scan (requires the gateway on `http://localhost:8090`):
  - `docker run -d --name discocord_gw -p 8090:8080 discocord_gw:latest`
  - `docker run --rm -t -v "${PWD}:/zap/wrk" ghcr.io/zaproxy/zaproxy:stable zap-baseline.py -t http://host.docker.internal:8090 -r zap_report.html -x zap_report.xml -m 5`
- Thresholds: By default the CI baseline is non-blocking (does not fail the pipeline). To enforce failures, remove `-I` and/or introduce a rules config to fail on Medium/High alerts only.
