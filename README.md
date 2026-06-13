# Image Host

Lightweight self-hosted image hosting service. Phase 3 contains upload, image serving, admin management, RBAC, API tokens, and audit queries:

- Go backend with SQLite migrations.
- Initial Super Admin bootstrap from environment variables.
- Cookie-based login, logout, bearer API tokens, and current-user API.
- Permission-based RBAC with Super Admin protection rules.
- Image upload, batch upload, local filesystem storage, public `/i/{id}` serving, and soft delete.
- Admin user management, admin image management, token management, and audit log query APIs.
- Svelte + Vite frontend with upload results, image library, token page, and admin pages.
- Docker Compose deployment exposing the frontend on port `7651`.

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
- `GET /api/v1/admin/users`
- `POST /api/v1/admin/users`
- `PATCH /api/v1/admin/users/{id}`
- `POST /api/v1/admin/users/{id}/reset-password`
- `GET /api/v1/admin/images`
- `DELETE /api/v1/admin/images/{id}`
- `GET /api/v1/admin/audit-logs`
- `GET /i/{id}`
- `HEAD /i/{id}`
