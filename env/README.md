# Reproducible Environment

This project is designed to run through Docker Compose.

Recommended toolchain:

- Docker with Compose support
- Backend build image: `golang:1.24-alpine`
- Frontend build/runtime image: `node:24-alpine`
- SQLite driver: `modernc.org/sqlite`
- Upload size defaults: `APP_MAX_UPLOAD_BYTES=20971520`, `APP_MAX_BATCH_FILES=100`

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
