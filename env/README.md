# Reproducible Environment

This project is designed to run through Docker Compose.

Recommended toolchain:

- Docker with Compose support
- Backend build image: `golang:1.24-alpine`
- Frontend build/runtime image: `node:24-alpine`
- SQLite driver: `modernc.org/sqlite`
- Upload size defaults: `APP_MAX_UPLOAD_BYTES=20971520`, `APP_MAX_BATCH_FILES=100`

Local verification in this workspace used:

- Go `1.24.3` extracted to `env/go`
- Node.js `24.14.0` extracted to `env/node`

These directories are intentionally ignored by Git because they are large binary toolchains. To recreate them on Windows:

```powershell
Invoke-WebRequest https://go.dev/dl/go1.24.3.windows-amd64.zip -OutFile env\go.zip
Expand-Archive env\go.zip env -Force
Remove-Item env\go.zip

Invoke-WebRequest https://nodejs.org/dist/v24.14.0/node-v24.14.0-win-x64.zip -OutFile env\node.zip
Expand-Archive env\node.zip env -Force
Rename-Item env\node-v24.14.0-win-x64 node
Remove-Item env\node.zip
```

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
