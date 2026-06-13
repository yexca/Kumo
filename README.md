# Image Host

Lightweight self-hosted image hosting service. Phase 2 contains the upload and image serving workflow:

- Go backend with SQLite migrations.
- Initial Super Admin bootstrap from environment variables.
- Cookie-based login, logout, and current-user API.
- Image upload, batch upload, local filesystem storage, and public `/i/{id}` serving.
- Svelte + Vite frontend with upload results and an image library.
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
- `GET /api/v1/images`
- `GET /api/v1/images/{id}`
- `GET /i/{id}`
- `HEAD /i/{id}`
