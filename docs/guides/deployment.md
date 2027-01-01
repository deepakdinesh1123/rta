# Self-Hosting & Deployment

Sutra ships as two minimal, hardened container images (`backend/Dockerfile` and `dashboard/Dockerfile`):

- **`rta-backend`**: Non-root `USER rta` on `debian:bookworm-slim` with all 5 DuckDB extensions (`httpfs`, `ducklake`, `json`, `sqlite`, `postgres`) pre-installed at build time — boots in under a second even in air-gapped environments.
- **`rta-dashboard`**: Static React SPA served by unprivileged Nginx (`nginxinc/nginx-unprivileged:1.27-alpine`).

---

## Local / Single-Node (SQLite + SeaweedFS)

The default `docker-compose.yml` runs the entire stack locally with persistent Docker volumes (`backend_data` and `seaweed_data`):

```bash
docker compose up -d
```

- SeaweedFS is bound to `127.0.0.1` only with authenticated admin credentials (no anonymous read/list access).
- A one-shot `seaweedfs-init` container creates the `rta-telemetry` bucket automatically before `backend` starts.

---

## Production (PostgreSQL + AWS S3 / MinIO)

For multi-node or production deployments, point `rta-backend` at PostgreSQL and a private S3 bucket:

```bash
ENV=production
HOST=0.0.0.0
PORT=8080

# PostgreSQL catalog (DuckLake metadata + service catalog)
DB_DRIVER=postgres
DB_DSN=postgres://rta:STRONG_PASSWORD@postgres.internal:5432/rta?sslmode=require

# Private S3 bucket
S3_ENDPOINT=https://s3.us-east-1.amazonaws.com
S3_BUCKET=my-private-rta-telemetry
S3_REGION=us-east-1
S3_FORCE_PATH_STYLE=false
AWS_ACCESS_KEY_ID=...
AWS_SECRET_ACCESS_KEY=...

# Restrict CORS to your dashboard origin
CORS_ALLOWED_ORIGINS=https://rta.example.com
```

### Security Checklist

- **Keep S3 strictly private**: Do not enable public bucket access or public CORS on your telemetry bucket. Only `rta-backend` talks to S3.
- **Lock down `CORS_ALLOWED_ORIGINS`**: Set it to your exact dashboard origin(s) instead of `*`.
- **Place behind a reverse proxy / VPN / auth proxy**: Enterprise OIDC/SSO and API key auth are planned for Phase 10; for the `v0.0.1` alpha, keep Sutra behind your internal network or an authenticating reverse proxy (e.g., Cloudflare Access, Tailscale, oauth2-proxy).
- **Use `/api/v1/health` and `/api/v1/ready`** for liveness and readiness probes in Kubernetes or Nomad.
