# Reproducible Environment

This project is designed to run through Docker Compose.

Recommended toolchain:

- Docker with Compose support
- Backend build image: `golang:1.24-alpine`
- Frontend build/runtime image: `node:24-alpine`
- SQLite driver: `modernc.org/sqlite`

Local first-run flow:

```powershell
Copy-Item .env.example .env
docker compose up --build
```

The frontend is exposed at:

```text
http://localhost:7651
```

Default persisted container paths:

- `/app/data/app.db`
- `/app/uploads`
- `/app/logs`
- `/app/config`
