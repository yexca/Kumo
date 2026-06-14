# Kumo Detailed Design

## 1. Overview

This document describes the detailed design for a lightweight self-hosted image hosting service for a small team. It is based on the requirements in `dev_documents/requirements/image-host-requirements.md` and the confirmed implementation decisions:

- The system uses a separated frontend and backend.
- The system is deployed with Docker Compose.
- The frontend is exposed on host port `7651`.
- The backend uses the lightest practical Go stack.
- The frontend uses a lightweight framework.
- SQLite is the primary database.
- Uploaded files are stored on the local filesystem by default.
- Public image URLs use `/i/{id}` and do not expose storage paths.
- Private image access supports both authenticated access and signed URLs.
- SVG upload is disabled by default and can be enabled by administrators.
- Default blocklist data is shipped both as seed data and editable configuration.
- Successful image access logs are not written to SQLite. Daily log files are stored under the logs directory.
- The initial Super Admin account is created from environment variables during first startup only.
- API tokens are permanent unless manually deleted.

## 2. Goals

- Provide a small, easy-to-deploy image hosting service.
- Keep runtime dependencies minimal.
- Support multi-user account management and RBAC.
- Support web and API uploads, including batch and folder-style uploads.
- Support public and private global access modes.
- Support hotlink protection, blocklists, and anonymous rate limiting.
- Keep storage modular so future object storage backends can be added.
- Provide English and Simplified Chinese UI strings.

## 3. Non-Goals For Version 1

- Distributed deployment.
- Built-in backup and restore.
- S3, R2, or MinIO storage implementation.
- Public self-registration enabled by default.
- Advanced virus scanning.
- Per-image or per-user access mode override.
- ASN and reverse DNS block matching unless added later.
- Persisting successful image view logs in SQLite.

## 4. High-Level Architecture

```text
Browser
  |
  | HTTP :7651
  v
Frontend container
  |
  | Docker internal network, API proxy or direct API call
  v
Backend container
  |
  +-- SQLite database volume: /app/data/app.db
  +-- Upload volume:          /app/uploads
  +-- Log volume:             /app/logs
  +-- Config volume:          /app/config
```

### 4.1 Components

| Component | Technology | Responsibility |
| --- | --- | --- |
| Frontend | Svelte + Vite | Web UI, upload workflow, admin dashboard, i18n |
| Backend | Go standard library HTTP router | Auth, API, RBAC, upload validation, storage, image serving |
| Database | SQLite | Metadata, users, tokens, settings, audit records |
| Storage | Local filesystem | Original image files |
| Reverse proxy | Frontend dev or production server proxy | Routes frontend API calls to backend on Docker network |
| Logs | Daily files | Application, audit export, blocked request, access summary |

### 4.2 Technology Decisions

#### Backend

Use Go with the standard library HTTP router introduced in modern Go versions. This keeps dependencies low while still supporting route patterns and method-specific handlers. Middleware is implemented as small `http.Handler` wrappers.

Database access uses `database/sql` with a SQLite driver. SQL migrations are plain SQL files. This is lighter than an ORM and keeps database behavior explicit.

Recommended packages:

- `modernc.org/sqlite` or `github.com/mattn/go-sqlite3` for SQLite.
- `golang.org/x/crypto/argon2` for password hashing.
- `github.com/google/uuid` for UUID generation.
- A small SVG sanitizer library or an internal strict sanitizer when SVG is enabled.

#### Frontend

Use Svelte + Vite. It is lightweight, supports component-based UI, and builds to static assets that can be served by a small container. The UI calls backend APIs through an internal proxy route.

Production frontend container:

- Listens on host port `7651`.
- Serves static frontend assets.
- Proxies `/api/*`, `/i/*`, and authenticated image access routes to the backend container.

#### Docker Networking

Only the frontend is exposed to the host by default:

- Host: `7651 -> frontend:7651`
- Frontend container talks to backend container using Docker DNS, for example `http://backend:8080`.
- Backend may expose `8080` only inside the Compose network.

## 5. Deployment Design

### 5.1 Docker Compose Services

```text
services:
  frontend:
    build: ./frontend
    ports:
      - "7651:7651"
    environment:
      BACKEND_URL: http://backend:8080
    depends_on:
      - backend

  backend:
    build: ./backend
    environment:
      APP_DB_PATH: /app/data/app.db
      APP_UPLOAD_PATH: /app/uploads
      APP_LOG_PATH: /app/logs
      APP_CONFIG_PATH: /app/config
    volumes:
      - app_data:/app/data
      - app_uploads:/app/uploads
      - app_logs:/app/logs
      - app_config:/app/config
```

### 5.2 Runtime Paths

| Path | Purpose |
| --- | --- |
| `/app/data/app.db` | SQLite database |
| `/app/uploads` | Uploaded image files |
| `/app/logs` | Daily log files |
| `/app/config` | Editable runtime configuration and default blocklist override |

### 5.3 Configuration

The backend loads configuration in this order:

1. Built-in defaults.
2. Optional config file from `/app/config/config.yaml`.
3. Environment variables.
4. Database settings for administrator-managed runtime settings.

Environment variables are used for deployment-level settings and bootstrap secrets. Database settings are used for values changed from the admin dashboard.

Required environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `APP_HTTP_ADDR` | `:8080` | Backend listen address |
| `APP_PUBLIC_BASE_URL` | `http://localhost:7651` | Public URL used when generating links |
| `APP_DB_PATH` | `/app/data/app.db` | SQLite database path |
| `APP_UPLOAD_PATH` | `/app/uploads` | Local upload root |
| `APP_LOG_PATH` | `/app/logs` | Daily log file directory |
| `APP_CONFIG_PATH` | `/app/config` | Config directory |
| `APP_DEFAULT_ACCESS_MODE` | `public` | `public` or `private` |
| `APP_REGISTRATION_ENABLED` | `false` | Public registration flag |
| `APP_DEFAULT_LOCALE` | `en` | Fallback locale |
| `APP_INITIAL_ADMIN_USERNAME` | empty | Initial Super Admin username |
| `APP_INITIAL_ADMIN_PASSWORD` | empty | Initial Super Admin password |
| `APP_INITIAL_ADMIN_EMAIL` | empty | Initial Super Admin email |
| `APP_SIGNING_SECRET` | generated warning if empty | Secret for signed image URLs |

Administrator-managed settings stored in the database:

- Public base URL.
- Global access mode.
- Registration enabled.
- Anonymous rate limits.
- Allowed referer domains.
- No-referer behavior.
- Block response mode.
- Redirect URL for `301` block behavior.
- Image processing defaults.
- SVG upload policy.

## 6. Backend Module Design

```text
backend/
  cmd/server/
  internal/auth/
  internal/bootstrap/
  internal/config/
  internal/db/
  internal/httpapi/
  internal/i18n/
  internal/logging/
  internal/middleware/
  internal/rbac/
  internal/ratelimit/
  internal/security/
  internal/storage/
  internal/upload/
  internal/images/
  internal/settings/
  internal/blocklist/
  internal/audit/
  migrations/
  seeds/
```

### 6.1 `cmd/server`

Starts the backend application:

1. Load configuration.
2. Open SQLite.
3. Run migrations.
4. Seed default settings and blocklist data if needed.
5. Create initial Super Admin if no users exist and bootstrap environment variables are present.
6. Build storage backend.
7. Build HTTP router and middleware chain.
8. Start HTTP server.

### 6.2 `config`

Owns environment and config file parsing. It must not read admin-managed settings directly from HTTP handlers. Runtime settings are accessed through the `settings` service.

### 6.3 `db`

Owns database connection, migration execution, transaction helpers, and common query utilities. SQLite must be configured for single-node web use:

```sql
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
```

### 6.4 `auth`

Responsibilities:

- Login and logout.
- Password hashing and verification.
- Session creation and validation.
- API token hashing and verification.
- Signed URL creation and verification.

Sessions are cookie-based and stored in SQLite. API tokens are bearer tokens and are hashed at rest. Signed URLs use HMAC with an expiry timestamp.

### 6.5 `rbac`

Provides role and permission checks. Handlers must depend on explicit permission checks instead of checking role names directly.

### 6.6 `upload`

Responsibilities:

- Streaming multipart upload parsing.
- File validation before permanent storage.
- Folder metadata handling.
- Filename sanitization.
- UUID-based stored filename generation.
- Batch transaction coordination.
- Optional image metadata extraction.

### 6.7 `storage`

Defines the storage interface:

```go
type Backend interface {
    Save(ctx context.Context, object Object, r io.Reader) (StoredObject, error)
    Open(ctx context.Context, path string) (io.ReadCloser, ObjectInfo, error)
    Delete(ctx context.Context, path string) error
}
```

Version 1 implements `localfs`. Business logic stores and reads through the interface, not through direct filesystem calls.

### 6.8 `images`

Owns image metadata, URL generation, listing, filtering, deletion, and image serving authorization.

### 6.9 `blocklist`

Owns block rules, default seed loading, admin CRUD, matching logic, and blocked request logging.

### 6.10 `ratelimit`

Version 1 uses an in-memory rate limiter keyed by source IP. It is sufficient for single-node deployment. Limits are configured in database settings.

### 6.11 `logging`

Writes daily log files under `/app/logs`.

Recommended files:

```text
logs/
  app-2026-06-14.log
  auth-2026-06-14.log
  upload-2026-06-14.log
  blocked-2026-06-14.log
  audit-2026-06-14.log
  access-2026-06-14.log
```

Audit records are stored in SQLite for dashboard query. A daily audit log file is also written for operational visibility.

Successful image view logs are not stored in SQLite. They may be written to `access-YYYY-MM-DD.log` depending on configuration.

## 7. Frontend Design

### 7.1 Frontend Structure

```text
frontend/
  src/
    api/
    components/
    i18n/
    layouts/
    routes/
    stores/
    styles/
```

### 7.2 Main Views

- Login.
- Optional registration page, hidden when registration is disabled.
- Upload workspace.
- Library page.
- Upload result panel.
- API token management.
- Admin overview.
- Admin user management.
- Admin image management.
- Admin settings.
- Admin allowed domains.
- Admin blocklist rules.
- Admin logs and audit events.

### 7.3 UI Authentication Behavior

The frontend checks `/api/v1/me` on load:

- If authenticated, load user profile and permissions.
- If unauthenticated, show login for protected routes.
- Public image serving through `/i/{id}` does not require frontend routing.

The authenticated shell shows the current username as a dropdown trigger. The dropdown contains the display name, username, role, and logout action. Theme and language controls remain separate header controls.

The desktop sidebar supports an expanded state and a collapsed icon-only state. The collapsed state is stored in browser local storage and restored on later visits. Mobile keeps the compact bottom navigation behavior.

### 7.4 Upload Workspace And Library Behavior

The authenticated default entry should be the upload workspace, not the full image library.

Upload workspace:

- Left side contains upload controls, selected files, progress, and per-file upload results.
- Right side shows recent uploads only.
- Immediately after an upload, the recent uploads panel shows exactly the successful images from that upload operation.
- On a fresh page open, the recent uploads panel may show the latest visible images, but it must use a bounded limit. The recommended default is 24 images.
- The recent uploads panel is optimized for copying links and quickly checking the last upload. It is not the full browsing surface.

Library page:

- Library is a separate top-level UI route.
- Library shows all images visible to the current user, subject to pagination or bounded API limits.
- Library first groups visible images by upload time bucket. The supported bucket scales are `day` and `month`; the default is `day`.
- Time buckets are ordered descending by bucket start time.
- Inside each time bucket, folder uploads are shown first, then individually uploaded or non-folder batch images are shown as the bucket's loose image collection.
- Folder uploads are displayed as one collapsed row per folder upload batch. The row shows the folder display name and image count and provides an expand button.
- Folder upload rows are not merged across batches, even when the original folder names match.
- The folder display name is the sanitized uploaded root folder name followed by an underscore and a timestamp accurate to seconds, for example `Screenshots_20260614153000`.
- Images inside each folder upload default to filename ascending, because folder browsing favors predictable file order.
- Each folder row can independently switch its expanded image ordering between filename ascending and newest first.
- A page-level folder sort control may override all visible folder rows for the current page session. This override is frontend state only and is not persisted to the database; a fresh page open returns to folder default sorting.
- Loose images in a time bucket are sorted newest first by default.
- Folder upload rows display the preview thumbnail strip on the left. The image count appears before the folder display name in the folder summary.

### 7.4.1 Admin UI Refinements

Admin image management uses the same icon action style as the Library image cards for copy URL, open image, create signed URL, and delete.

The Admin Settings tab groups concrete setting fields into smaller sections:

- Basic settings: public base URL, default locale, and registration.
- Access controls: global access mode, anonymous rate limit, rate window, and no-referer behavior.
- Blocking settings: block response mode, redirect URL, and SVG policy.
- Processing and logs: disabled image processing defaults and access log toggle.

### 7.5 Internationalization

All user-facing text is externalized:

```text
src/i18n/en.json
src/i18n/zh-CN.json
```

Language selection order:

1. Logged-in user preference.
2. Browser `Accept-Language`.
3. `APP_DEFAULT_LOCALE`.
4. English fallback.

The backend also returns localized validation messages where practical, using `Accept-Language` or the authenticated user's preference.

## 8. Authentication And Authorization

### 8.1 Account Model

Roles:

- `super_admin`
- `admin`
- `uploader`
- `readonly`
- `disabled`

User status:

- `active`
- `disabled`

Disabled users cannot log in. Their API tokens are rejected. Existing images remain until deleted by an administrator or by storage maintenance policy.

### 8.2 Bootstrap Super Admin

On startup:

1. Run migrations.
2. Count existing users.
3. If zero users exist and `APP_INITIAL_ADMIN_USERNAME` and `APP_INITIAL_ADMIN_PASSWORD` are set, create a Super Admin.
4. If users already exist, ignore bootstrap credentials.
5. If zero users exist and bootstrap credentials are missing, log a clear startup warning.

The bootstrap process must never overwrite an existing account.

### 8.3 Sessions

Session cookies:

- `HttpOnly`.
- `SameSite=Lax`.
- `Secure` when public base URL uses HTTPS.
- Random session ID stored hashed in SQLite.
- Expiration configurable, default 7 days.

### 8.4 API Tokens

API tokens:

- Belong to a user.
- Inherit the user's permissions.
- Are permanent until deleted.
- Are shown only once at creation.
- Are stored as hashes in SQLite.
- Are rejected when the owning user is disabled.

### 8.5 Signed URLs

Signed URLs are supported for private mode and optional controlled sharing.

Format:

```text
/i/{id}?expires={unix_timestamp}&sig={hmac}
```

Signature input:

```text
GET
/i/{id}
expires={unix_timestamp}
```

Rules:

- `expires` is required.
- Expired URLs return `404` or `403` according to the selected privacy failure behavior.
- HMAC uses `APP_SIGNING_SECRET`.
- Signed URLs do not bypass blocklist rules.
- Signed URLs do bypass login requirements for the target image while valid.

## 9. RBAC Permission Matrix

| Capability | Super Admin | Admin | Uploader | Read-only | Disabled |
| --- | --- | --- | --- | --- | --- |
| Log in | Yes | Yes | Yes | Yes | No |
| Upload images | Yes | Yes | Yes | No | No |
| View own images | Yes | Yes | Yes | Yes | No |
| Delete own images | Yes | Yes | Yes | No | No |
| Manage all images | Yes | Yes | No | No | No |
| Create users | Yes | Yes | No | No | No |
| Manage Super Admin users | Yes | No | No | No | No |
| Manage settings | Yes | Yes | No | No | No |
| Manage blocklists | Yes | Yes | No | No | No |
| Manage allowed domains | Yes | Yes | No | No | No |
| Manage API tokens for self | Yes | Yes | Yes | Optional read-only token view only | No |
| View logs and audit events | Yes | Yes | No | No | No |

Protection rule:

- The final Super Admin account cannot be disabled, deleted, or demoted.
- Admins cannot modify Super Admin accounts.

## 10. Database Design

### 10.1 Migration Strategy

Migrations are plain SQL files:

```text
migrations/
  0001_init.sql
  0002_seed_settings.sql
  0003_seed_block_rules.sql
```

A `schema_migrations` table tracks applied migrations.

### 10.2 Tables

#### `users`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `username` | TEXT UNIQUE NOT NULL | Login name |
| `display_name` | TEXT NOT NULL | Display name |
| `email` | TEXT NULL | Optional |
| `password_hash` | TEXT NOT NULL | Argon2id encoded hash |
| `role` | TEXT NOT NULL | Role enum |
| `status` | TEXT NOT NULL | `active` or `disabled` |
| `locale` | TEXT NULL | User language preference |
| `created_at` | TEXT NOT NULL | ISO timestamp |
| `updated_at` | TEXT NOT NULL | ISO timestamp |
| `last_login_at` | TEXT NULL | ISO timestamp |

Indexes:

- `idx_users_role`
- `idx_users_status`

#### `sessions`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `user_id` | TEXT NOT NULL | FK users |
| `session_hash` | TEXT UNIQUE NOT NULL | Hashed session token |
| `created_at` | TEXT NOT NULL | ISO timestamp |
| `expires_at` | TEXT NOT NULL | ISO timestamp |
| `last_seen_at` | TEXT NULL | ISO timestamp |
| `user_agent` | TEXT NULL | Last known user agent |
| `ip_address` | TEXT NULL | Last known IP |

#### `api_tokens`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `user_id` | TEXT NOT NULL | FK users |
| `name` | TEXT NOT NULL | User label |
| `token_hash` | TEXT UNIQUE NOT NULL | Hashed token |
| `created_at` | TEXT NOT NULL | ISO timestamp |
| `last_used_at` | TEXT NULL | ISO timestamp |
| `revoked_at` | TEXT NULL | Soft delete |

No expiry column is required in version 1.

#### `images`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `uploader_user_id` | TEXT NOT NULL | FK users |
| `original_filename` | TEXT NOT NULL | User supplied name |
| `stored_filename` | TEXT NOT NULL | Sanitized base + UUID + extension |
| `storage_backend` | TEXT NOT NULL | `localfs` |
| `storage_path` | TEXT NOT NULL | Internal path under upload root |
| `url_path` | TEXT NOT NULL | `/i/{id}` |
| `mime_type` | TEXT NOT NULL | Validated MIME |
| `extension` | TEXT NOT NULL | Normalized extension |
| `file_size` | INTEGER NOT NULL | Bytes |
| `width` | INTEGER NULL | Optional |
| `height` | INTEGER NULL | Optional |
| `sha256` | TEXT NULL | Optional file hash |
| `created_at` | TEXT NOT NULL | ISO timestamp |
| `updated_at` | TEXT NOT NULL | ISO timestamp |
| `deleted_at` | TEXT NULL | Soft delete |

Indexes:

- `idx_images_uploader_created`
- `idx_images_created`
- `idx_images_mime_type`
- `idx_images_deleted`

#### `upload_batches`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `uploader_user_id` | TEXT NOT NULL | FK users |
| `source` | TEXT NOT NULL | `web` or `api` |
| `upload_kind` | TEXT NOT NULL | `single`, `multi`, or `folder` |
| `display_name` | TEXT NULL | UI group name, for example `Screenshots_20260614153000` |
| `source_folder_name` | TEXT NULL | Sanitized root folder name for folder uploads |
| `total_files` | INTEGER NOT NULL | Count |
| `succeeded_files` | INTEGER NOT NULL | Count |
| `failed_files` | INTEGER NOT NULL | Count |
| `created_at` | TEXT NOT NULL | ISO timestamp |
| `completed_at` | TEXT NULL | ISO timestamp |

#### `upload_batch_items`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `batch_id` | TEXT NOT NULL | FK upload_batches |
| `image_id` | TEXT NULL | FK images, when successful |
| `relative_path` | TEXT NULL | Folder upload metadata |
| `original_filename` | TEXT NOT NULL | Original name |
| `status` | TEXT NOT NULL | `success` or `failed` |
| `error_code` | TEXT NULL | Stable error code |
| `error_message` | TEXT NULL | Safe error message |

Indexes:

- `idx_upload_batches_uploader_created`
- `idx_upload_batch_items_batch_id`
- `idx_upload_batch_items_image_id`

#### `settings`

| Column | Type | Notes |
| --- | --- | --- |
| `key` | TEXT PK | Setting key |
| `value` | TEXT NOT NULL | JSON encoded value |
| `updated_by_user_id` | TEXT NULL | FK users |
| `updated_at` | TEXT NOT NULL | ISO timestamp |

#### `allowed_domains`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `pattern` | TEXT NOT NULL | Exact or wildcard pattern |
| `enabled` | INTEGER NOT NULL | Boolean |
| `created_by_user_id` | TEXT NULL | FK users |
| `created_at` | TEXT NOT NULL | ISO timestamp |
| `updated_at` | TEXT NOT NULL | ISO timestamp |

#### `block_rules`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `type` | TEXT NOT NULL | `domain`, `domain_suffix`, `ip`, `cidr`, `user_agent` |
| `value` | TEXT NOT NULL | Rule value |
| `organization` | TEXT NULL | Tencent, Alibaba, Baidu, etc. |
| `description` | TEXT NULL | Admin note |
| `source` | TEXT NOT NULL | `seed`, `config`, `admin` |
| `enabled` | INTEGER NOT NULL | Boolean |
| `created_by_user_id` | TEXT NULL | FK users |
| `created_at` | TEXT NOT NULL | ISO timestamp |
| `updated_at` | TEXT NOT NULL | ISO timestamp |

Indexes:

- `idx_block_rules_type_enabled`
- `idx_block_rules_organization`

#### `audit_logs`

| Column | Type | Notes |
| --- | --- | --- |
| `id` | TEXT PK | UUID |
| `timestamp` | TEXT NOT NULL | ISO timestamp |
| `actor_user_id` | TEXT NULL | FK users |
| `actor_ip` | TEXT NULL | IP |
| `action` | TEXT NOT NULL | Stable action name |
| `target_type` | TEXT NULL | Entity type |
| `target_id` | TEXT NULL | Entity ID |
| `metadata_json` | TEXT NULL | JSON metadata |

Indexes:

- `idx_audit_logs_timestamp`
- `idx_audit_logs_actor`
- `idx_audit_logs_action`

### 10.3 Data Not Stored In SQLite

Successful image view logs are not stored in SQLite. They are written to daily files only if access logging is enabled.

Blocked requests are logged to daily files. The admin dashboard can read and paginate recent blocked log files, or a later version can add an optional database-backed blocked request table if operational needs require it.

## 11. Storage Design

### 11.1 Local Filesystem Layout

```text
/app/uploads/
  2026/
    06/
      14/
        cat_photo_550e8400-e29b-41d4-a716-446655440000.jpg
```

Stored filename format:

```text
{sanitized_original_base_name}_{uuid}.{normalized_extension}
```

The database stores:

- Original filename.
- Stored filename.
- Internal storage path.
- Public URL path.

Public URLs use:

```text
/i/{id}
```

The response handler resolves the image ID to the internal storage path after authorization and rule checks.

### 11.2 Delete Behavior

Deletion is implemented as:

1. Mark `images.deleted_at`.
2. Delete the physical file.
3. Write audit log.

If physical deletion fails after database update, the backend writes an application log and exposes the image as deleted. A future maintenance job can clean orphan files.

## 12. Upload Flow

### 12.1 Web Upload Flow

1. User opens upload page.
2. Frontend accepts single files, multiple files, drag-and-drop, and folder selection.
3. Folder uploads include relative path metadata.
4. Folder uploads include upload kind metadata and the sanitized root folder name.
5. Frontend sends multipart request to `/api/v1/upload` or `/api/v1/upload/batch`.
6. Backend authenticates the user.
7. Backend verifies upload permission.
8. Backend creates an upload batch record for every upload operation, including single-file uploads.
9. Backend streams each file to a temporary location.
10. Backend validates signature, MIME type, executable signatures, filename, path traversal risk, and SVG policy.
11. Backend writes the file through the storage backend.
12. Backend writes image and batch item metadata in a transaction.
13. Backend returns per-file success or failure result.
14. Frontend shows generated URLs and failed file details.

For folder uploads, the backend derives `display_name` as:

```text
{sanitized_root_folder_name}_{yyyyMMddHHmmss}
```

The timestamp uses the upload batch creation time and is accurate to seconds.

### 12.2 API Upload Flow

API upload uses bearer token authentication:

```text
Authorization: Bearer {token}
```

The flow is otherwise the same as web upload. The response is JSON.

### 12.3 Temporary File Handling

Uploads are streamed to a temporary directory under `/app/uploads/.tmp` or OS temp. Files are moved into the final dated directory only after validation succeeds.

Temporary files must be deleted on validation failure, storage failure, request cancellation, and panic recovery paths.

## 13. File Validation Design

### 13.1 Validation Order

1. Enforce HTTP request body maximum.
2. Parse multipart stream.
3. Sanitize original filename.
4. Reject path traversal attempts.
5. Detect file signature from initial bytes.
6. Reject executable signatures.
7. Verify allowed image MIME type.
8. Apply SVG policy.
9. Generate stored filename.
10. Store file.

### 13.2 Executable Detection

Reject files with signatures or content patterns for:

- Windows PE files.
- ELF binaries.
- Mach-O binaries.
- Shell scripts with shebang.
- Batch and PowerShell scripts by extension and content.
- Java archives and class files.
- MSI and installer formats where detectable.

Extension checks are used only as an additional signal. They are not the primary validation mechanism.

### 13.3 SVG Policy

Default:

- SVG upload disabled.

When enabled by an administrator:

- SVG is sanitized before storage or before serving.
- Scripts, event handlers, external references, `foreignObject`, unsafe links, and embedded active content are removed.
- Served SVG responses include safe headers:
  - `Content-Type: image/svg+xml`
  - `X-Content-Type-Options: nosniff`
  - A restrictive `Content-Security-Policy`

If sanitization fails, the upload is rejected.

## 14. Image Serving Flow

Route:

```text
GET /i/{id}
HEAD /i/{id}
```

Evaluation order:

1. Blocklist rules.
2. Image exists and is not deleted.
3. Global access mode authorization.
4. Referer allowlist and no-referer policy.
5. Anonymous rate limit.
6. Serve file.

Blocklist always takes priority over allowlist and authentication.

### 14.1 Public Mode

Public mode allows anonymous access to images unless blocked by:

- Blocklist.
- Referer policy.
- Rate limit.
- Missing or deleted image.

### 14.2 Private Mode

Private mode allows image access when one of the following is true:

- User has an authenticated session and permission to view the image.
- API token is valid and owner has permission.
- Signed URL is valid and not expired.

Signed URLs do not bypass blocklist, referer policy, or rate limits unless explicitly configured later.

## 15. Domain Allowlist And Hotlink Protection

Allowed domain rules are based on the `Referer` header host.

Rule types:

- Exact host, for example `example.com`.
- Wildcard suffix, for example `*.example.com`.

No-referer behavior:

- Default: allow.
- Configurable: deny.

If no allowed domain rules are configured, referer checks are skipped except for no-referer behavior when explicitly set to deny.

## 16. Blocklist Design

### 16.1 Rule Types

Version 1 supports:

- Domain.
- Domain suffix.
- IP address.
- CIDR range.
- User-Agent substring.

Future optional support:

- Reverse DNS domain.
- ASN.

### 16.2 Default Blocklist Source

Default data is provided in two places:

```text
backend/seeds/default_block_rules.sql
backend/config/default_block_rules.yaml
```

Seed migration inserts default rules if they do not already exist. The YAML file documents and provides an editable import source. Administrators can edit, disable, or delete seeded rules in the admin dashboard.

The default blocklist should include editable entries for Tencent, Alibaba, Baidu, and other common crawler, scanner, SNS, and content review infrastructure where identifiable.

IP ranges must not be hard-coded in request matching code. They must come from database or editable configuration.

### 16.3 Block Response

Default:

```text
404 Not Found
```

Configurable modes:

- `404`
- `403`
- `301`

For `301`, `block_redirect_url` must be configured. If missing, the backend falls back to `404` and writes an application warning.

### 16.4 Blocked Request Log

Daily file:

```text
/app/logs/blocked-YYYY-MM-DD.log
```

Each entry includes:

- Timestamp.
- Source IP.
- Request method.
- Request path.
- User-Agent.
- Referer.
- Matched rule ID.
- Matched rule type.
- Response behavior.

## 17. Rate Limiting

Anonymous requests are limited by source IP.

Default behavior:

- Anonymous image views are allowed but rate limited.
- Anonymous upload is disabled.
- Logged-in users do not have upload limits by default.

Implementation:

- In-memory token bucket or sliding window.
- Key: normalized client IP.
- Configurable limit, window, and exceeded behavior.

Since deployment is single-node, in-memory rate limiting is acceptable for version 1.

## 18. API Design

All API responses use JSON.

### 18.1 Common Response Shape

Success:

```json
{
  "data": {},
  "request_id": "req_..."
}
```

Error:

```json
{
  "error": {
    "code": "invalid_upload_type",
    "message": "Unsupported file type."
  },
  "request_id": "req_..."
}
```

### 18.2 Auth Endpoints

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `POST` | `/api/v1/auth/login` | Public | Login with username and password |
| `POST` | `/api/v1/auth/logout` | Authenticated | Logout current session |
| `GET` | `/api/v1/me` | Optional auth | Current user profile |
| `POST` | `/api/v1/register` | Public when enabled | Public registration |

### 18.3 Upload And Image Endpoints

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `POST` | `/api/v1/upload` | Upload | Single file upload |
| `POST` | `/api/v1/upload/batch` | Upload | Multi-file or folder-style upload |
| `GET` | `/api/v1/images` | Authenticated | List visible images, with `limit`, `from`, `to`, `uploader`, and `mime_type` filters |
| `GET` | `/api/v1/library` | Authenticated | List grouped Library data by upload batch/time |
| `GET` | `/api/v1/images/{id}` | Authenticated | Get image metadata |
| `DELETE` | `/api/v1/images/{id}` | Owner or admin | Delete image |
| `POST` | `/api/v1/images/{id}/signed-url` | Owner or admin | Create signed URL |

Upload response item:

```json
{
  "image_id": "uuid",
  "original_filename": "cat photo.jpg",
  "stored_filename": "cat_photo_uuid.jpg",
  "url": "http://localhost:7651/i/uuid",
  "file_size": 12345,
  "mime_type": "image/jpeg",
  "uploaded_at": "2026-06-14T03:30:00Z"
}
```

Library response time bucket:

```json
{
  "bucket_id": "day-2026-06-14",
  "bucket_type": "day",
  "display_name": "2026-06-14",
  "start_at": "2026-06-14T00:00:00Z",
  "folder_groups": [
    {
      "group_id": "upload-batch-uuid",
      "group_type": "folder",
      "display_name": "Screenshots_20260614153000",
      "created_at": "2026-06-14T06:30:00Z",
      "default_sort": "filename_asc",
      "images": []
    }
  ],
  "loose_images": []
}
```

`GET /api/v1/library` supports:

- `limit`: maximum time buckets returned.
- `group_scale`: `day` or `month`; defaults to `day`.
- `folder_image_sort`: optional global folder image sort override for this request, `created_desc` or `filename_asc`; omitted requests use each folder group's default.
- `loose_image_sort`: optional loose image sort, `created_desc` only in the first version.
- `include_empty_batches`: defaults to `false`.

For backward compatibility during implementation, the service may temporarily return `groups` while the frontend migrates, but the target response shape is `buckets`.

### 18.4 Token Endpoints

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `POST` | `/api/v1/tokens` | Authenticated | Create permanent API token |
| `GET` | `/api/v1/tokens` | Authenticated | List own tokens |
| `DELETE` | `/api/v1/tokens/{id}` | Owner | Delete own token |

### 18.5 Admin Endpoints

| Method | Path | Permission | Description |
| --- | --- | --- | --- |
| `GET` | `/api/v1/admin/users` | Admin | List users |
| `POST` | `/api/v1/admin/users` | Admin | Create user |
| `PATCH` | `/api/v1/admin/users/{id}` | Admin | Update user |
| `GET` | `/api/v1/admin/settings` | Admin | Read settings |
| `PATCH` | `/api/v1/admin/settings` | Admin | Update settings |
| `GET` | `/api/v1/admin/block-rules` | Admin | List block rules |
| `POST` | `/api/v1/admin/block-rules` | Admin | Create block rule |
| `PATCH` | `/api/v1/admin/block-rules/{id}` | Admin | Update block rule |
| `DELETE` | `/api/v1/admin/block-rules/{id}` | Admin | Delete block rule |
| `GET` | `/api/v1/admin/allowed-domains` | Admin | List allowed domains |
| `POST` | `/api/v1/admin/allowed-domains` | Admin | Create allowed domain |
| `PATCH` | `/api/v1/admin/allowed-domains/{id}` | Admin | Update allowed domain |
| `DELETE` | `/api/v1/admin/allowed-domains/{id}` | Admin | Delete allowed domain |
| `GET` | `/api/v1/admin/logs` | Admin | Read daily logs |
| `GET` | `/api/v1/admin/audit-logs` | Admin | Query audit logs |

## 19. Security Design

Required controls:

- Argon2id password hashing.
- Hashed session tokens.
- Hashed API tokens.
- CSRF protection for cookie-authenticated unsafe methods.
- Secure session cookie settings.
- Strict MIME and magic-byte upload validation.
- Executable file rejection.
- SVG disabled by default.
- Path traversal prevention.
- Filename normalization.
- Request body size protection.
- Anonymous rate limiting.
- RBAC checks on all write and admin actions.
- Safe error messages.

Recommended response headers:

```text
X-Content-Type-Options: nosniff
Referrer-Policy: same-origin
X-Frame-Options: DENY
Content-Security-Policy: default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'
```

For frontend development, CSP can be relaxed only in development mode.

## 20. Logging And Audit Design

### 20.1 Daily File Logs

Logs are rotated by date using filename convention, not by database persistence.

Categories:

- Application logs.
- Authentication logs.
- Upload logs.
- Delete logs.
- Admin setting change logs.
- Blocked request logs.
- API token creation and deletion logs.
- Optional successful access logs.

### 20.2 Audit Logs

Audit logs are stored in SQLite because the admin dashboard must query them.

Audited actions:

- Login success and failure.
- Logout.
- Upload.
- Delete image.
- Create user.
- Update user.
- Disable user.
- Reset password.
- Create API token.
- Delete API token.
- Update settings.
- Create, update, delete block rules.
- Create, update, delete allowed domains.

Audit logs must avoid storing plaintext secrets.

## 21. Image Processing

Default behavior:

- Store and serve the original uploaded image.
- No thumbnail generation.
- No format conversion.
- No compression.
- No watermark.

The settings model includes disabled-by-default options for future processing:

- Generate thumbnails.
- Convert to WebP.
- Convert to AVIF.
- Strip EXIF.
- Compress images.
- Resize images.
- Add watermark.

Implementation can define interfaces and configuration keys in version 1 without implementing all transformations.

## 22. Error Handling

External errors must be stable and safe.

Common error codes:

| Code | Meaning |
| --- | --- |
| `invalid_credentials` | Login failed |
| `account_disabled` | User is disabled |
| `unauthorized` | Authentication required |
| `forbidden` | Permission denied |
| `invalid_upload_type` | Unsupported image type |
| `executable_rejected` | Executable file detected |
| `svg_disabled` | SVG upload disabled |
| `svg_sanitization_failed` | SVG could not be sanitized |
| `storage_write_failed` | File storage failed |
| `database_error` | Database operation failed |
| `rate_limited` | Anonymous rate limit exceeded |
| `not_found` | Resource not found |

Internal logs can include more diagnostic detail. API responses must not expose stack traces, full filesystem paths, SQL statements, or secrets.

## 23. Performance Design

The service targets a single node with up to 10 users and potentially high upload count.

Design choices:

- Stream uploads instead of loading whole files into memory.
- Use SQLite WAL mode.
- Use transactions for batch upload metadata.
- Keep successful image access logs out of SQLite.
- Add indexes for common image, audit, and rule queries.
- Use filesystem path by date to avoid very large flat directories.
- Use in-memory rate limiting for the single-node deployment model.

## 24. Frontend Route Map

```text
/login
/register
/upload
/library
/tokens
/admin
/admin/users
/admin/images
/admin/settings
/admin/domains
/admin/block-rules
/admin/logs
/admin/audit
```

After login, the default authenticated route is `/upload`.

`/upload` is the upload workspace and recent uploads view.

`/library` is the full image browsing view.

The frontend should hide routes and controls that the current user cannot use, but the backend remains the source of truth for authorization.

## 25. Docker Artifacts

Required files:

```text
Dockerfile.backend
Dockerfile.frontend
docker-compose.yml
.env.example
```

The repository may also use:

```text
backend/Dockerfile
frontend/Dockerfile
```

Either layout is acceptable, but Compose should make the build context explicit.

`.env.example` must include:

```text
APP_PUBLIC_BASE_URL=http://localhost:7651
APP_INITIAL_ADMIN_USERNAME=admin
APP_INITIAL_ADMIN_PASSWORD=change-me
APP_INITIAL_ADMIN_EMAIL=
APP_SIGNING_SECRET=change-me-random-secret
APP_DEFAULT_ACCESS_MODE=public
APP_REGISTRATION_ENABLED=false
```

## 26. Implementation Phases

### Phase 1: Foundation

- Backend project structure.
- Frontend project structure.
- Docker Compose.
- SQLite migrations.
- Config loading.
- Initial Super Admin bootstrap.
- Basic login and session auth.

### Phase 2: Upload And Image Serving

- Local storage backend.
- Upload API.
- File validation.
- Image metadata.
- `/i/{id}` serving.
- Upload UI.
- Image library UI.

### Phase 3: Admin And RBAC

- User management.
- Role enforcement.
- API token management.
- Admin image management.
- Audit logs.

### Phase 4: Access Control

- Public and private access modes.
- Signed URLs.
- Anonymous rate limiting.
- Referer allowlist.
- No-referer behavior.

### Phase 5: Blocklist And Logs

- Default seed block rules.
- YAML blocklist import.
- Admin blocklist CRUD.
- Block response modes.
- Daily log files.
- Admin log viewer.

### Phase 6: Polish

- English and Simplified Chinese UI.
- Settings UI completion.
- SVG admin policy.
- Security headers.
- Error message cleanup.
- Docker documentation.

## 27. Open Items For Implementation

The following are intentionally left as implementation-level choices:

- Exact SQLite driver selection after checking target build environment.
- Exact SVG sanitizer library.
- Whether frontend production serving uses Nginx, Caddy, or a tiny Node static server.
- Whether access logs are enabled by default. The design recommends disabled by default for successful image views.
- Whether optional image metadata extraction includes width and height in the first milestone.

## 28. Requirement Traceability

| Requirement Area | Design Coverage |
| --- | --- |
| Docker deployment | Sections 4, 5, 25 |
| SQLite | Sections 5, 6, 10 |
| Local storage | Sections 6, 11 |
| RBAC | Sections 8, 9 |
| Login and API auth | Sections 8, 18 |
| Public/private access | Sections 8, 14 |
| Signed URLs | Sections 8, 14, 18 |
| Uploads and folder metadata | Sections 12, 18 |
| File validation | Sections 12, 13 |
| SVG safety | Sections 13, 19 |
| Filename format | Section 11 |
| `/i/{id}` URLs | Sections 11, 14 |
| Hotlink protection | Section 15 |
| Blocklists | Section 16 |
| Block response modes | Section 16 |
| Admin dashboard | Sections 7, 18, 24 |
| Public API | Section 18 |
| i18n | Section 7 |
| Logging and audit | Sections 16, 20 |
| Security | Section 19 |
| Performance | Section 23 |
