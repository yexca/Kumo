# Image Host

Image Host is a lightweight self-hosted image hosting service for small teams.
It provides a web UI, upload APIs, local filesystem storage, SQLite metadata,
role-based access control, signed image links, hotlink protection, editable
block rules, audit logs, and English / Simplified Chinese UI text.

## Features

- Web upload for single files, multiple files, drag-and-drop, and folders.
- API upload with permanent bearer tokens.
- Public image URLs in the `/i/{id}` format.
- Private mode with authenticated access and expiring signed URLs.
- SQLite database with plain SQL migrations.
- Local filesystem storage with uploads mounted under `data/uploads`.
- Roles for Super Admin, Admin, Uploader, Read-only, and Disabled users.
- Admin pages for users, images, settings, allowed referer domains, block rules,
  logs, and audit records.
- Upload validation for image signatures, unsafe names, path traversal, SVG
  policy, and executable file detection.
- Editable default block rules for common crawler, scanner, SNS, and content
  review infrastructure.

Supported upload formats in this release are JPEG, PNG, GIF, WebP, and AVIF.
SVG upload is disabled. Sanitized SVG support is future work.

## Quick Start

Prerequisites:

- Docker with Docker Compose support.

Start the app:

```powershell
Copy-Item .env.example .env
docker compose up --build
```

Open:

```text
http://localhost:7651
```

The default first-run account from `.env.example` is:

```text
username: admin
password: change-me
```

Change `APP_INITIAL_ADMIN_PASSWORD` and `APP_SIGNING_SECRET` before deploying
outside local testing.

## Deployment

Docker Compose starts two services:

- `frontend`: serves the built Svelte UI, proxies `/api/*` and `/i/*`, and
  publishes host port `7651`.
- `backend`: runs the Go API on Docker-internal port `8080`.

Persistent storage:

| Host path or volume | Container path | Purpose |
| --- | --- | --- |
| `app_data` | `/app/data` | SQLite database at `/app/data/app.db` |
| `./data/uploads` | `/app/uploads` | Uploaded image files |
| `app_logs` | `/app/logs` | Daily app, auth, upload, audit, blocked, and optional access logs |
| `app_config` | `/app/config` | Runtime config directory |

Useful commands:

```powershell
docker compose up -d --build
docker compose logs -f
docker compose down
```

To publish a different external port, edit the `frontend` port mapping in
`docker-compose.yml`, for example `8088:7651`.

## Configuration

Copy `.env.example` to `.env` and adjust values before the first production
startup.

| Variable | Default | Description |
| --- | --- | --- |
| `APP_PUBLIC_BASE_URL` | `http://localhost:7651` | Base URL used in generated image and signed URLs |
| `APP_INITIAL_ADMIN_USERNAME` | `admin` | First Super Admin username, only used when no users exist |
| `APP_INITIAL_ADMIN_PASSWORD` | `change-me` | First Super Admin password, only used when no users exist |
| `APP_INITIAL_ADMIN_EMAIL` | empty | Optional first Super Admin email |
| `APP_SIGNING_SECRET` | `change-me-random-secret` | Secret used for API token hashes and signed URLs |
| `APP_DEFAULT_ACCESS_MODE` | `public` | Initial access mode: `public` or `private` |
| `APP_REGISTRATION_ENABLED` | `false` | Public registration flag |
| `APP_DEFAULT_LOCALE` | `en` | Fallback locale: `en` or `zh-CN` |
| `APP_MAX_UPLOAD_BYTES` | `20971520` | Maximum single uploaded file size |
| `APP_MAX_BATCH_FILES` | `100` | Maximum files per batch upload |

The bootstrap admin variables create the first Super Admin only when the
database has no users. They never overwrite an existing account.

Administrators can change these runtime settings in `/admin/settings`:

- Public base URL.
- Public or private image access mode.
- Registration flag.
- Anonymous image view rate limit and window.
- No-referer behavior for hotlink protection.
- Block response mode: `404`, `403`, or `301`.
- Redirect URL for `301` block responses.
- Access log toggle.
- Default locale.
- SVG upload policy.
- Disabled-by-default image processing options.

Global access mode and blocklist changes apply without restarting the app.

## First Run Checklist

1. Copy `.env.example` to `.env`.
2. Set a long random `APP_SIGNING_SECRET`.
3. Set a strong `APP_INITIAL_ADMIN_PASSWORD`.
4. Set `APP_PUBLIC_BASE_URL` to the final public URL.
5. Start with `docker compose up -d --build`.
6. Sign in and create named accounts for team members.
7. Review `/admin/settings`, allowed domains, and block rules.

## Roles

| Role | Capabilities |
| --- | --- |
| Super Admin | Full access, including Super Admin account management |
| Admin | Manage users except Super Admins, all images, settings, allowlists, blocklists, logs, and audit records |
| Uploader | Upload, view own images, delete own images, and manage own API tokens |
| Read-only | Sign in and view visible images |
| Disabled | Cannot sign in; API tokens are rejected |

The final active Super Admin cannot be demoted or disabled.

## Image Access

Public mode allows anonymous access to image URLs unless a request is blocked by
block rules, referer policy, or rate limits.

Private mode requires one of:

- A valid logged-in session.
- A valid bearer API token.
- A valid signed URL generated for the image.

Signed URLs have the form:

```text
/i/{id}?expires={unix_timestamp}&sig={signature}
```

Block rules still apply to signed URLs.

## Upload Safety

Uploads are validated before storage:

- File signatures are checked instead of trusting extensions.
- Executable formats and script-like content are rejected.
- Unsafe filenames and path traversal attempts are rejected.
- Stored filenames use `{sanitized_original_base}_{uuid}.{extension}`.
- Folder upload relative paths are recorded as metadata; they are not exposed in
  public image URLs.
- SVG is rejected in this release.

## API

All API responses use JSON:

```json
{
  "data": {},
  "request_id": "req_..."
}
```

Errors use:

```json
{
  "error": {
    "code": "forbidden",
    "message": "Permission denied."
  },
  "request_id": "req_..."
}
```

### Authentication

Web sessions use cookies and CSRF protection. Bearer token requests do not need
the CSRF header.

Create a token from the UI under Tokens, or call:

```powershell
$body = @{ name = "automation" } | ConvertTo-Json
Invoke-RestMethod http://localhost:7651/api/v1/tokens `
  -Method Post `
  -ContentType "application/json" `
  -Body $body `
  -Headers @{ Authorization = "Bearer <existing-token>" }
```

The token value is returned only once.

### Upload With Bearer Token

Single file:

```powershell
curl.exe -H "Authorization: Bearer <token>" `
  -F "file=@C:\path\image.png" `
  http://localhost:7651/api/v1/upload
```

Batch upload:

```powershell
curl.exe -H "Authorization: Bearer <token>" `
  -F "files=@C:\path\one.jpg" `
  -F "relative_path=album/one.jpg" `
  -F "files=@C:\path\two.png" `
  -F "relative_path=album/two.png" `
  http://localhost:7651/api/v1/upload/batch
```

### Main Endpoints

```text
GET    /api/v1/health
POST   /api/v1/auth/login
POST   /api/v1/auth/logout
GET    /api/v1/me
POST   /api/v1/upload
POST   /api/v1/upload/batch
GET    /api/v1/images
GET    /api/v1/images/{id}
DELETE /api/v1/images/{id}
POST   /api/v1/images/{id}/signed-url
GET    /api/v1/tokens
POST   /api/v1/tokens
DELETE /api/v1/tokens/{id}
GET    /api/v1/admin/users
POST   /api/v1/admin/users
PATCH  /api/v1/admin/users/{id}
POST   /api/v1/admin/users/{id}/reset-password
GET    /api/v1/admin/images
DELETE /api/v1/admin/images/{id}
GET    /api/v1/admin/settings
PATCH  /api/v1/admin/settings
GET    /api/v1/admin/allowed-domains
POST   /api/v1/admin/allowed-domains
PATCH  /api/v1/admin/allowed-domains/{id}
DELETE /api/v1/admin/allowed-domains/{id}
GET    /api/v1/admin/block-rules
POST   /api/v1/admin/block-rules
PATCH  /api/v1/admin/block-rules/{id}
DELETE /api/v1/admin/block-rules/{id}
GET    /api/v1/admin/logs
GET    /api/v1/admin/audit-logs
GET    /i/{id}
HEAD   /i/{id}
```

## Backup And Restore

Back up these persistent locations:

- `app_data`
- `data/uploads`
- `app_logs`
- `app_config`

For a simple cold backup, stop the stack first:

```powershell
docker compose down
```

Then archive the Docker volume data and local upload directory using your
normal server backup tooling. The most important files are the SQLite database
under `/app/data/app.db` and the upload tree under `data/uploads`.

## Updating

1. Back up the volumes.
2. Pull or copy the new release.
3. Review `.env.example` for new variables.
4. Run:

```powershell
docker compose up -d --build
```

Database migrations run automatically on backend startup.

## Local Verification

This repository includes a reproducible environment note in `env/README.md`.
Docker is the recommended runtime, but the workspace can also use local Go and
Node toolchains stored under `env/`.

Backend tests:

```powershell
cd backend
..\env\go\bin\go.exe test ./...
```

Frontend production build:

```powershell
cd frontend
$env:PATH = "$PWD\..\env\node;$env:PATH"
npm.cmd run build
```

Docker build:

```powershell
docker compose build
```

## Current Limits

- Single-node deployment only.
- SQLite and local filesystem storage only.
- Public registration is off by default.
- API tokens are permanent until deleted.
- SVG upload is disabled.
- Successful image access logging is disabled by default.
- S3/R2/MinIO storage, backup tooling, two-factor auth, and scheduled blocklist
  updates are not included in this release.
