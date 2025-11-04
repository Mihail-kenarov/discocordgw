**Overview**
- We use OWASP ZAP in Docker to assess the API Gateway for common web risks. ZAP runs as an ephemeral container per scan; no long‑lived ZAP service is deployed.
- External port is 8090 (mapped to gateway’s 8080). The scans target the gateway instance, not production.

**Scan Types**
- Full (active): Adds intrusive tests (injection, traversal, XSS probes). Runs in CI and can be run locally. Use against disposable/staging environments.

**CI/CD Setup**
- Stage: `test_security` with one job:
  - `test_security_zap_full`: builds and runs the gateway container, launches ZAP full (active) scan, and uploads `zap_full.html`.
- Target URL in CI: ZAP connects to the gateway by container name on a shared Docker network (port 8080 inside the network).
- Artifacts: HTML/XML report files are attached to the job for review and retention.

**Local Scans**
- Start the gateway locally on 8090 (if not already running):
  - `docker run -d --name discocord_gw -p 8090:8080 discocord_gw:latest`
- Run a full (active) scan and save the HTML report locally:
  - `docker run --rm -t -v "${PWD}:/zap/wrk" ghcr.io/zaproxy/zaproxy:stable zap-full-scan.py -t http://host.docker.internal:8090 -r /zap/wrk/zap_full.html -m 5`

**Activation (CI)**
- Full scan: Runs automatically during the `test_security` stage on branches configured by the pipeline.

**Thresholds & Failing Builds**
- Current behavior: Full scan job is non-blocking (`allow_failure: true`).
- To enforce failures, we can adjust the job or pass a rules config to fail on specific severities (e.g., High only).

**Authentication & Coverage**
- The gateway currently has no authentication flow integrated; scans run unauthenticated. When auth is introduced (e.g., Clerk), we can configure ZAP contexts, auth scripts, and include tokens or login steps to expand coverage.
- You can seed additional URLs (e.g., `/users`, `/guilds`) via a file or the automation config to help crawling proxied routes.

**Interpreting Results**
- Review `zap_report.html` for a human‑readable summary and `zap_report.xml` for machine‑readable data.
- Typical gateway findings include missing security headers and caching headers; these can be addressed via middleware or via the edge proxy (e.g., NGINX) if present.

**Cautions With Active Scans**
- Active scans send potentially disruptive payloads through the proxy to downstream services. Only run against test/staging environments or disposable stacks.

**Troubleshooting**
- Can’t reach target: Ensure the gateway container is running and listening on 8090 (host) or 8080 (inside Docker network).
- No URLs found: Provide a short list of seed URLs or raise spider `maxDuration` in `zap.yaml`.
- Host vs. container addressing:
  - Local host mapping: `http://host.docker.internal:8090`
  - In CI Docker network: `http://<gateway-container-name>:8080`
