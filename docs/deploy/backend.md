# Running the API in production

This page applies to any host; the host itself is still open (SPRINT_PLAN OQ5). `backend/Dockerfile` builds two distroless, non-root images from the repository root: `--target api` (the server) and `--target migrate` (a one-shot job). [frontend-headers.md](frontend-headers.md) covers the dashboard.

## Every deploy

1. Run the migrate image with `up` against the production database, as a release step or pre-deploy job. The API never migrates on its own.
2. Start the API image.
3. Route traffic only once `GET /readyz` returns 200. It checks the database and returns 503 while the instance drains.

Use `GET /healthz` for liveness: it never touches the database. On `SIGTERM` the API stops accepting work, reports not-ready, and finishes in-flight requests for up to `SHUTDOWN_TIMEOUT` (10 s), so set the host's stop grace period above that.

## Environment

The API refuses to start with an invalid setting and lists every problem at once.

| Variable | Production value |
|---|---|
| `APP_ENV` | `production`: requires the https URLs and CORS origin below |
| `DATABASE_URL` | From the host's secret store, with `sslmode=require` or stricter |
| `JWT_SECRET` | From the secret store: at least 32 random bytes (`openssl rand -base64 48`). Rotating it signs everyone out |
| `PUBLIC_URL` | The API's https URL, e.g. `https://api.example.com` (GitHub redirects back to it) |
| `FRONTEND_URL` | The dashboard's https URL, e.g. `https://app.example.com` |
| `CORS_ALLOWED_ORIGINS` | The dashboard's exact origin |
| `TRUSTED_PROXIES` | The load balancer's addresses or CIDRs (see below) |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` | Optional; both or neither. The OAuth app's callback is `$PUBLIC_URL/v1/auth/github/callback` |
| `RATE_LIMIT_IP_PER_MIN`, `RATE_LIMIT_AUTH_PER_MIN`, `RATE_LIMIT_API_KEY_PER_MIN` | Defaults 120, 10, and 30 |
| `LOG_LEVEL` | `info` |

Secrets come only from the host's secret store, never from files in the image or the repository.

## Behind a load balancer

Terminate TLS at the load balancer and forward plain HTTP to port 8080 over the private network.

Set `TRUSTED_PROXIES` to the load balancer's addresses. Without it, every request appears to come from the load balancer, so all users share one rate-limit bucket and the logs show one address. Never set it to a range that clients can connect from directly: the API would then believe whatever `X-Forwarded-For` they send.

Rate limits are kept in memory per instance. With several instances, each one allows the full rate, so add a limit at the load balancer or keep to one instance until that matters.

## Capacity

- Each instance opens at most 20 database connections, and each query is cut off after 10 s.
- At most 4 password hashes run at once (64 MiB each), so 512 MiB of memory leaves headroom for one instance.
- Request bodies are capped at 1 MiB. A report holds at most 2000 findings.
