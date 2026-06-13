# Image Host

Lightweight self-hosted image hosting service. Phase 1 contains the project foundation:

- Go backend with SQLite migrations.
- Initial Super Admin bootstrap from environment variables.
- Cookie-based login, logout, and current-user API.
- Svelte + Vite frontend with a minimal login flow.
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

Phase 1 endpoints:

- `GET /api/v1/health`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `GET /api/v1/me`
