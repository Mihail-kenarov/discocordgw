**Overview**
- We use OWASP ZAP in Docker to assess the API Gateway for common web risks. ZAP runs as an ephemeral container per scan; no long‑lived ZAP service is deployed.
- External port is 8090 (mapped to gateway’s 8080). The scans target the gateway instance, not production.

**Scan Types**
- Baseline (passive): Crawls the site and performs passive checks only (no intrusive payloads). Good for every pipeline run.
- Full (active): Adds intrusive tests (injection, traversal, XSS probes). Use for disposable or staging environments and run manually.

**CI/CD Setup**
- Stage: `test_security` with two jobs:
  - `test_security_zap_baseline`: builds and runs the gateway container, launches ZAP baseline against it, and uploads `zap_report.html` and `zap_report.xml` artifacts. Non‑blocking by default.
  - `test_security_zap_full` (manual): builds and runs the gateway container, launches ZAP full (active) scan, and uploads `zap_full.html`.
- Target URL in CI: ZAP connects to the gateway by container name on a shared Docker network (port 8080 inside the network).
- Artifacts: HTML/XML report files are attached to the job for review and retention.

**Local Scans**
- Start the gateway locally on 8090 (if not already running):
  - `docker run -d --name discocord_gw -p 8090:8080 discocord_gw:latest`
- Run a baseline scan against the host‑mapped port (reports saved to the current directory):
  - `docker run --rm -t -v "${PWD}:/zap/wrk" ghcr.io/zaproxy/zaproxy:stable zap-baseline.py -t http://host.docker.internal:8090 -r zap_report.html -x zap_report.xml -m 5`
- Optional: Use the ZAP Automation Framework with the provided config:
  - `docker run --rm -t -v "${PWD}:/zap/wrk" ghcr.io/zaproxy/zaproxy:stable zap.sh -cmd -autorun /zap/wrk/zap.yaml`

**Activation (CI)**
- Baseline scan: Runs automatically with the `test_security` stage on branches configured by the pipeline.
- Full scan: Trigger the `test_security_zap_full` job manually from the pipeline UI when you want an active scan.

**Thresholds & Failing Builds**
- Current behavior: Baseline job is non‑blocking (does not fail the pipeline). Full scan is manual and also non‑blocking.
- To enforce failures:
  - Baseline helper: remove the `-I` flag or provide a rules config to fail on specific severities (e.g., High only).
  - Automation Framework: use `failOnError: true` with rule filters, or ZAP’s rules file to set per‑rule thresholds.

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

