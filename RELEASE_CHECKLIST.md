# Release Checklist

Use this checklist before shipping a Docker deployment.

## Automated Checks

- Backend tests: `..\env\go\bin\go.exe test ./...` from `backend/`.
- Frontend production build: `..\env\node\npm.cmd run build` from `frontend/` with `env/node` on `PATH`.
- Docker build smoke test: `docker compose up --build`.

## Manual Regression

- Fresh volumes create the initial Super Admin from `.env`.
- Bootstrap does not overwrite users after the first account exists.
- Login, logout, and expired session flows are safe.
- Uploader can upload one file, multiple files, and folder selections.
- SVG upload is rejected with `svg_disabled`.
- Executable files renamed as images are rejected.
- Public mode allows anonymous image access unless blocked by rules.
- Private mode rejects anonymous access and accepts valid owner sessions or signed URLs.
- Allowed domains, no-referer behavior, and anonymous rate limits apply in the documented order.
- Block rules take priority and write blocked logs.
- Admin user, image, token, allowed-domain, block-rule, settings, log, and audit views work.
- Settings save writes audit logs and updates runtime access behavior without a restart.
- Docker volumes retain database, uploads, logs, and config after restart.

## Phase 6 Acceptance Record

- Backend test suite passed on 2026-06-14.
- Frontend production build passed on 2026-06-14.
- Local browser smoke check loaded the production login page on 2026-06-14.
- SVG remains disabled for this release; sanitized SVG support is future work.
- Successful access logging remains disabled by default.
