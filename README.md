# DiscoCord — API Gateway

The single entry point for the **DiscoCord** backend. Every request from the web client hits this gateway first: it terminates at NGINX for edge concerns (rate limiting, CORS), then a **Go (Gin)** service verifies the caller's identity and reverse-proxies the request to the right microservice. It also runs the **WebRTC signaling server** that powers in-browser voice channels.

## Architecture

```
        Browser (discocord)
              │  HTTP + WebSocket
              ▼
   ┌─────────────────────────┐
   │ NGINX (edge, :8090)      │  CORS · rate limiting · TLS termination
   └───────────┬─────────────┘
               ▼
   ┌─────────────────────────┐
   │ Go Gateway (Gin, :8080)  │  Clerk JWT auth · reverse proxy · voice signaling · Prometheus
   └───────────┬─────────────┘
     ┌─────────┼──────────────┐
     ▼         ▼              ▼
 User svc   Guild svc     Chat svc
 (:8081)    (:8082)       (:8083, discocordcs)
```

## What it does

- **Authentication** — verifies **Clerk** session JWTs on every request via middleware, rejecting unauthenticated calls before they ever reach a backend service. Health and metrics endpoints are exempt.
- **Reverse proxy / routing** — fans requests out to the User, Guild, and Chat services based on the route, using configurable service URLs.
- **Voice signaling** — a **WebSocket + WebRTC** signaling server (`signaling.go`) manages voice rooms: it tracks participants per channel and relays `offer` / `answer` / `ice-candidate` messages so peers can establish direct audio connections.
- **Edge protection** — NGINX enforces CORS (only the trusted front-end origin) and per-IP rate limiting.
- **Observability** — exposes Prometheus metrics (`/metrics`) via `go-gin-prometheus`.
- **Scalability** — horizontal scaling behind NGINX; Kubernetes manifests include a Horizontal Pod Autoscaler.

## Tech stack

| Concern | Choice |
|---------|--------|
| Language | Go |
| HTTP framework | Gin |
| Edge proxy | NGINX |
| Auth | Clerk (`clerk-sdk-go`, JWT verification) |
| Real-time | Gorilla WebSocket (WebRTC signaling) |
| Metrics | Prometheus |
| Orchestration | Docker, Docker Compose, Kubernetes (Deployment, HPA, Ingress) |
| Messaging infra | RabbitMQ (deployed alongside services) |
| Load testing | k6 (guild creation, message post/get, HPA stress) |
| Security testing | OWASP ZAP baseline & full scans |
| CI/CD | GitLab CI, SonarQube |

## Running locally

```bash
docker compose up -d --build
# Entry point: http://localhost:8090/
# NGINX health: http://localhost:8090/nginx/healthz
```

### Configuration

Downstream services are set by environment variable (defaults shown):

```bash
USER_SERVICE_URL=http://discocord_us:8081
GUILD_SERVICE_URL=http://discocord_gs:8082
CHAT_SERVICE_URL=http://discocord_cs:8083
```

Plus a Clerk secret key for JWT verification. See `docs/SETUP.md` for the full walkthrough and `DEPLOYMENT.md` / `k8s/` for Kubernetes.

### Scale the gateway

```bash
docker compose up -d --build --scale gateway=2
```

## Load & security testing

- `load_testing/` — k6 scripts covering guild creation, message send/read (JSON and multipart), guild listing, and an HPA stress test. Run with `run_k6.ps1` (local) or `run_k8s_k6.ps1` (against a cluster).
- `zap.yaml` / `docs/SECURITY-TESTING.md` — OWASP ZAP scan configuration and results.

## Key files

- `main.go` — Gin gateway: auth middleware, reverse-proxy routing, Prometheus.
- `signaling.go` — WebSocket/WebRTC voice signaling server.
- `nginx/nginx.conf` — edge reverse proxy, CORS, rate limiting.
- `k8s/` — Kubernetes manifests (Deployment, HPA, Ingress, RabbitMQ).

---

*Part of the DiscoCord project: [web client](https://github.com/Mihail-kenarov/discocord) · [API gateway](https://github.com/Mihail-kenarov/discocordgw) · [chat service](https://github.com/Mihail-kenarov/discocordcs) · [user service](https://github.com/Mihail-kenarov/discocordus).*
