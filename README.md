# Image Host

Lightweight self-hosted image hosting service for small teams.

- Go backend with SQLite migrations and local filesystem storage.
- Svelte + Vite frontend with English and Simplified Chinese UI text.
- Cookie login, bearer API tokens, signed image URLs, RBAC, audit logs, block rules, allowed domains, and runtime settings.
- Docker Compose deployment exposing only the frontend on host port `7651`.

## Start

```powershell
Copy-Item .env.example .env
docker compose up --build
```

Then open:

```text
http://localhost:7651
```

With the example environment, the initial account is:

```text
username: admin
password: change-me
```

Change these values before deploying beyond local testing.

## Docker Deployment

Compose starts two services:

- `frontend`: serves the built UI, proxies `/api/*` and `/i/*`, and exposes `7651:7651`.
- `backend`: listens on Docker-internal port `8080` and is not published to the host.

Persistent volumes:

- `app_data`: SQLite database at `/app/data/app.db`.
- `app_uploads`: uploaded files at `/app/uploads`.
- `app_logs`: daily app, auth, upload, audit, blocked, and optional access logs at `/app/logs`.
- `app_config`: runtime config directory at `/app/config`.

Bootstrap behavior:

- `APP_INITIAL_ADMIN_USERNAME` and `APP_INITIAL_ADMIN_PASSWORD` create the first Super Admin only when the database has no users.
- Bootstrap credentials never overwrite an existing user.
- Change the initial password and `APP_SIGNING_SECRET` before production use.

Runtime settings:

- Public base URL, access mode, registration, anonymous rate limits, no-referer behavior, block response mode, redirect URL, access logging, default locale, SVG policy, and image-processing defaults are managed in `/admin/settings`.
- Global access mode and blocklist changes apply without restarting.
- SVG upload is disabled in this release. Enabling sanitized SVG support is future work.
- Successful image access logging is disabled by default; blocked requests and audit events are still logged.

## Environment

`.env.example` documents the variables consumed by `docker-compose.yml`:

- `APP_PUBLIC_BASE_URL`: base URL used in generated links.
- `APP_SIGNING_SECRET`: secret used for token hashing and signed URLs.
- `APP_DEFAULT_ACCESS_MODE`: `public` or `private`.
- `APP_REGISTRATION_ENABLED`: public registration flag, default `false`.
- `APP_DEFAULT_LOCALE`: `en` or `zh-CN`.
- `APP_MAX_UPLOAD_BYTES` and `APP_MAX_BATCH_FILES`: upload safety limits.

## API

Current endpoints:

- `GET /api/v1/health`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `GET /api/v1/me`
- `POST /api/v1/upload`
- `POST /api/v1/upload/batch`
- `POST /api/v1/tokens`
- `GET /api/v1/tokens`
- `DELETE /api/v1/tokens/{id}`
- `GET /api/v1/images`
- `GET /api/v1/images/{id}`
- `DELETE /api/v1/images/{id}`
- `POST /api/v1/images/{id}/signed-url`
- `GET /api/v1/admin/users`
- `POST /api/v1/admin/users`
- `PATCH /api/v1/admin/users/{id}`
- `POST /api/v1/admin/users/{id}/reset-password`
- `GET /api/v1/admin/images`
- `DELETE /api/v1/admin/images/{id}`
- `GET /api/v1/admin/settings`
- `PATCH /api/v1/admin/settings`
- `GET /api/v1/admin/allowed-domains`
- `POST /api/v1/admin/allowed-domains`
- `PATCH /api/v1/admin/allowed-domains/{id}`
- `DELETE /api/v1/admin/allowed-domains/{id}`
- `GET /api/v1/admin/block-rules`
- `POST /api/v1/admin/block-rules`
- `PATCH /api/v1/admin/block-rules/{id}`
- `DELETE /api/v1/admin/block-rules/{id}`
- `GET /api/v1/admin/logs`
- `GET /api/v1/admin/audit-logs`
- `GET /i/{id}`
- `HEAD /i/{id}`
