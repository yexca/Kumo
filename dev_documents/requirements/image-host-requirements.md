# Kumo Requirements

## 1. Purpose

Build a lightweight, self-hosted image hosting service for a small team. The system must be easy to deploy with Docker, use SQLite as the primary database, store image files on the local filesystem by default, and expose both a web UI and public APIs for upload and management.

This document is intended for AI-assisted software implementation. Requirements should be treated as implementation guidance unless explicitly marked as optional or future work.

## 2. Product Goals

- Provide a lightweight single-node image hosting application.
- Support multi-account management with RBAC.
- Support both public and private image access modes.
- Support batch uploads, including folder uploads from the web UI and API.
- Provide configurable anti-hotlinking and request blocking rules.
- Block known crawler, scanner, SNS, and content review infrastructure by default, especially Tencent review AI infrastructure where identifiable.
- Keep deployment simple with Docker and persistent local volumes.
- Keep storage modular so S3-compatible backends can be added later.
- Provide bilingual UI support, automatically switching between English and Chinese based on browser language.

## 3. Non-Goals

- Distributed deployment is not required.
- Built-in backup and restore are not required for the first version.
- Object storage integration is not required for the first version.
- Public self-registration is disabled by default and is not required for the first version.
- Advanced virus scanning engines are not required initially, but executable file detection is required.

## 4. Target Users

The service is intended for a small team with no more than 10 users. Upload volume may be high, but the deployment target is a single server with local disk storage and SQLite.

## 5. Recommended Technology Stack

- Backend: Go
- Database: SQLite
- Storage: local filesystem by default
- Deployment: Docker and Docker Compose
- Web UI: server-rendered Go templates or a lightweight frontend, depending on implementation preference
- Image processing: use mature Go libraries or external tools only when needed

## 6. Deployment Requirements

### 6.1 Docker

The application must support Docker deployment.

Required artifacts:

- `Dockerfile`
- `docker-compose.yml`
- Example environment configuration, such as `.env.example`
- Persistent volume for SQLite data
- Persistent volume for uploaded files
- Persistent volume for logs, if logs are file-based

### 6.2 Default Runtime Layout

Recommended container paths:

- `/app/data/app.db` for SQLite
- `/app/uploads` for uploaded image files
- `/app/logs` for log files
- `/app/config` for optional runtime configuration

### 6.3 Configuration

The application must support configuration through environment variables and/or a config file.

Required configurable items:

- HTTP listen address and port
- Public base URL
- Database path
- Upload storage path
- Default access mode
- Anonymous access rate limits
- Allowed referer/domain rules
- Blocked domain, IP, CIDR, User-Agent, and ASN rules where supported
- Block response behavior: `404`, `403`, or `301`
- Redirect URL when block behavior is `301`
- Registration enabled/disabled flag, default `false`
- Default locale fallback

## 7. Account and RBAC Requirements

### 7.1 Account Model

The system must support multiple user accounts. Public registration must be disabled by default. Accounts are created manually by users with sufficient permissions.

Required account fields:

- ID
- Username
- Display name
- Email, optional
- Password hash
- Role
- Status: active, disabled
- Created timestamp
- Updated timestamp
- Last login timestamp, optional

### 7.2 Roles

The following roles are required:

- Super Admin
- Admin
- Uploader
- Read-only User
- Disabled User

### 7.3 Permission Expectations

Super Admin:

- Full system access
- Manage all users
- Manage global settings
- Manage all images
- Manage blocklists and allowlists
- View logs and audit records

Admin:

- Manage non-super-admin users
- Manage global image settings unless restricted
- Manage all images
- Manage blocklists and allowlists
- View logs and audit records

Uploader:

- Upload images
- Batch upload images and folders
- View own uploaded images
- Delete own uploaded images
- Use API keys for upload

Read-only User:

- Log in
- View images available to the account
- Cannot upload
- Cannot delete
- Cannot manage settings

Disabled User:

- Cannot log in
- API keys must be rejected
- Existing uploaded images remain unless deleted by an admin

## 8. Authentication Requirements

### 8.1 Login UI

The system must include a login page.

### 8.2 Registration

Public registration must exist as a configurable option but default to disabled.

When disabled:

- No public user creation is allowed.
- Admin or Super Admin users must create accounts manually.

### 8.3 API Authentication

The system must support API keys or bearer tokens for API access.

API tokens must be associated with a user account and inherit that user's permissions.

## 9. Access Mode Requirements

The system must support two image access modes:

### 9.1 Public Mode

Images are accessible by URL without login unless blocked by access rules, hotlink rules, or rate limits.

Anonymous requests must be rate limited by source IP.

### 9.2 Private Mode

Image access requires authentication, signed URL, or another explicit authorization mechanism.

The first version may implement private access through authenticated session and API token access.

### 9.3 Mode Switching

The access mode must be configurable globally.

Optional future enhancement:

- Per-user or per-image access mode override.

## 10. Anonymous Rate Limiting

Anonymous, not-logged-in users must be rate limited by source IP.

Logged-in users should not have upload limits by default.

Required configurable values:

- Anonymous request limit
- Anonymous upload limit, if anonymous upload is ever enabled
- Rate limit time window
- Behavior after limit exceeded

Default recommendation:

- Anonymous image view requests are allowed but rate limited.
- Anonymous upload is disabled unless explicitly enabled.

## 11. Upload Requirements

### 11.1 Web Upload

The web UI must support:

- Single file upload
- Multi-file upload
- Folder upload
- Drag-and-drop upload
- Upload progress display
- Upload result list with generated URLs
- Failed file reporting

Folder upload must preserve enough relative path information to display the folder structure during upload review, but stored image URLs do not need to expose the original folder path.

### 11.2 API Upload

The public API must support:

- Single file upload
- Multi-file upload
- Folder-style batch upload with relative path metadata
- Authenticated upload through API token

### 11.3 Upload Limits

No hard upload size or count limits are required by default.

The implementation should still expose optional configurable limits to protect deployments:

- Max single file size
- Max files per batch
- Max request body size
- Max total storage per user

These limits should default to unlimited or a very high value, depending on framework safety needs.

### 11.4 File Validation

The system must inspect uploads before storing them permanently.

Required validation:

- Detect and reject executable files.
- Verify MIME type and file signature where possible.
- Do not trust file extensions alone.
- Reject files with executable signatures even if renamed as images.
- Sanitize filenames.
- Prevent path traversal.

Executable formats to reject by default include, but are not limited to:

- Windows PE files: `.exe`, `.dll`, `.scr`, `.msi`
- Unix executables and ELF binaries
- Mach-O binaries
- Shell scripts and batch scripts: `.sh`, `.bat`, `.cmd`, `.ps1`
- Java archives or class files where detected: `.jar`, `.class`

### 11.5 SVG Safety

SVG uploads require special handling.

Required behavior:

- Treat SVG as potentially unsafe.
- Sanitize SVG before serving.
- Remove scripts, event handlers, external references, embedded foreign objects, and unsafe links.
- Serve SVG with safe content headers.
- Optionally allow admins to disable SVG upload entirely.

## 12. Supported File Types

The first version should support common image formats:

- JPEG
- PNG
- GIF
- WebP
- AVIF, if supported by selected libraries
- SVG, only with sanitization

Optional future support:

- HEIC/HEIF
- TIFF
- Video files
- PDF files

## 13. Image Processing Requirements

Image processing options must be available but disabled by default.

Default behavior:

- Store and serve the original uploaded image.

Optional processing features:

- Generate thumbnails
- Convert to WebP
- Convert to AVIF
- Strip EXIF metadata
- Compress images
- Resize images
- Add watermark

Processing should be configurable globally and, where practical, per upload request.

## 14. File Naming Requirements

Uploaded image filenames must use the original filename plus a UUID.

Required format:

```text
{original_base_name}_{uuid}.{extension}
```

Example:

```text
cat_photo_550e8400-e29b-41d4-a716-446655440000.jpg
```

Requirements:

- Preserve the original base name when safe.
- Sanitize unsafe characters.
- Preserve the normalized extension.
- Ensure uniqueness through UUID.
- Store the original filename separately in the database.

## 15. Storage Requirements

### 15.1 Local Storage

The first version must store uploaded files on the local filesystem.

The database must store metadata, not image binary content.

Recommended file organization:

```text
uploads/
  yyyy/
    mm/
      dd/
        sanitized_original_uuid.ext
```

### 15.2 Storage Abstraction

Storage must be implemented behind an interface so future backends can be added.

Future backend candidates:

- S3
- Cloudflare R2
- MinIO
- Other S3-compatible object storage

The application should not hard-code local filesystem behavior throughout business logic.

## 16. Domain Access and Hotlink Protection

### 16.1 Allowed Domains

The system must support allowed domain configuration for image access.

This is primarily anti-hotlinking behavior based on the `Referer` header.

Required behavior:

- Allow admins to configure allowed referer domains.
- Allow wildcard domain patterns where practical, such as `*.example.com`.
- Allow exact domain matches.
- Apply rules globally in the first version.

### 16.2 Requests Without Referer

Requests without a `Referer` header must be configurable.

Default behavior:

- Allow requests without `Referer`.

Required configuration options:

- Allow no-referer requests
- Deny no-referer requests

### 16.3 Rule Evaluation

Recommended evaluation order:

1. Blocklist rules
2. Access mode authentication rules
3. Allowed referer/domain rules
4. Rate limit rules
5. Serve file

Blocklist rules should take priority over allowed domain rules.

## 17. Blocklist Requirements

### 17.1 Purpose

The system must block requests from known unwanted infrastructure, including common SNS servers, crawlers, scanners, and content review systems.

The default blocklist should include configurable entries for Tencent, Alibaba, Baidu, and especially identifiable Tencent review AI infrastructure.

### 17.2 Rule Types

The blocklist must be configurable by admins.

Supported rule types should include:

- Domain
- Domain suffix
- IP address
- CIDR range
- User-Agent substring or pattern
- Reverse DNS domain, if implemented
- ASN, if implemented

ASN and reverse DNS checks are optional for the first version because they require additional lookup logic and caching.

### 17.3 Default Blocklist

The application must ship with a default blocklist configuration that can be edited or disabled by admins.

Default blocked organizations should include:

- Tencent
- Alibaba
- Baidu
- Other common SNS, crawler, scanner, or content moderation infrastructure if identifiable

Important implementation note:

- IP ranges and infrastructure ownership change over time. Default IP and CIDR entries must be stored as editable configuration, not hard-coded constants.
- The project should document that maintainers must periodically review and update default blocklist data.

### 17.4 Block Response Behavior

When a request matches the blocklist, the default response must be `404 Not Found`.

Admins must be able to configure block behavior:

- Return `404 Not Found`
- Return `403 Forbidden`
- Return `301 Moved Permanently` to a configured URL

For `301`, the redirect URL must be configured by an admin.

### 17.5 Logging Blocked Requests

Blocked requests must be logged.

Required logged fields:

- Timestamp
- Source IP
- Request method
- Request path
- User-Agent
- Referer
- Matched rule ID
- Matched rule type
- Response behavior

## 18. Admin Dashboard Requirements

The application must include an admin dashboard.

Required sections:

- Overview
- User management
- Image management
- Upload history
- Access mode settings
- Domain allowlist settings
- Blocklist settings
- API token management
- Logs and audit events
- Storage usage summary
- System settings

### 18.1 User Management

Admins must be able to:

- Create users
- Edit users
- Disable users
- Reset passwords
- Assign roles
- View user upload statistics

Super Admin protection:

- Admin users must not be able to demote, disable, or delete the final Super Admin account.

### 18.2 Image Management

Admins must be able to:

- Search images
- Filter by uploader
- Filter by date
- Filter by file type
- View metadata
- Delete images
- Copy image URLs

### 18.3 Settings Management

Admins must be able to configure:

- Global access mode
- Public base URL
- Registration enabled/disabled
- No-referer behavior
- Allowed domains
- Blocklist rules
- Block response mode
- Redirect URL
- Image processing defaults
- SVG upload policy

## 19. Public API Requirements

The application must expose a public API.

Required endpoints, names may vary:

```text
POST /api/v1/upload
POST /api/v1/upload/batch
GET  /api/v1/images
GET  /api/v1/images/{id}
DELETE /api/v1/images/{id}
POST /api/v1/tokens
DELETE /api/v1/tokens/{id}
```

Admin-only API endpoints:

```text
GET    /api/v1/admin/users
POST   /api/v1/admin/users
PATCH  /api/v1/admin/users/{id}
GET    /api/v1/admin/settings
PATCH  /api/v1/admin/settings
GET    /api/v1/admin/block-rules
POST   /api/v1/admin/block-rules
PATCH  /api/v1/admin/block-rules/{id}
DELETE /api/v1/admin/block-rules/{id}
GET    /api/v1/admin/logs
```

API responses should use JSON.

Upload responses must return:

- Image ID
- Original filename
- Stored filename
- Public or authorized URL
- File size
- MIME type
- Upload timestamp

## 20. Internationalization Requirements

The UI must support:

- English
- Simplified Chinese

Language selection:

- Automatically select language based on browser `Accept-Language`.
- Allow user-level language preference if logged in.
- Use English as fallback.

All user-facing UI strings must be externalized instead of hard-coded in templates or components.

## 21. Logging and Audit Requirements

The system must write logs.

Required log categories:

- Application logs
- Authentication events
- Upload events
- Delete events
- Admin setting changes
- Blocked request events
- API token creation and deletion

Audit logs should be queryable from the admin dashboard.

Recommended audit fields:

- ID
- Timestamp
- Actor user ID, optional
- Actor IP
- Action
- Target type
- Target ID
- Metadata JSON

## 22. Database Requirements

SQLite is required.

The application must use migrations.

Recommended tables:

- `users`
- `roles` or role enum field
- `api_tokens`
- `images`
- `upload_batches`
- `settings`
- `allowed_domains`
- `block_rules`
- `audit_logs`
- `access_logs`, optional depending on log volume strategy

### 22.1 Image Metadata Fields

Recommended image fields:

- ID
- Uploader user ID
- Original filename
- Stored filename
- Storage backend
- Storage path
- URL path
- MIME type
- Extension
- File size
- Width, optional
- Height, optional
- Hash, optional
- Visibility or access mode, optional
- Created timestamp
- Updated timestamp
- Deleted timestamp, optional

## 23. Security Requirements

Required security controls:

- Password hashing with a strong algorithm such as Argon2id or bcrypt.
- CSRF protection for session-based web forms.
- Secure session cookies.
- API token hashing at rest.
- MIME and magic-byte validation for uploads.
- Executable file detection and rejection.
- SVG sanitization.
- Path traversal prevention.
- Safe filename normalization.
- Request body size protection at the HTTP server layer, even if logical upload limits are disabled.
- Rate limiting for anonymous requests.
- Permission checks for every admin and write action.

Recommended security headers:

- `X-Content-Type-Options: nosniff`
- `Content-Security-Policy`
- `Referrer-Policy`
- `X-Frame-Options` or CSP `frame-ancestors`

## 24. Performance Requirements

The system is optimized for single-node use.

Expected scale:

- Up to 10 users
- High upload count possible
- Batch uploads are expected
- SQLite is acceptable

Implementation recommendations:

- Use streaming uploads to avoid loading whole files into memory.
- Use database transactions for batch upload metadata writes.
- Use indexes for image lookup, uploader, created time, and block rule matching where useful.
- Avoid writing every successful image view into SQLite at very high traffic unless explicitly enabled.

## 25. Error Handling Requirements

The system should provide clear errors for:

- Invalid login
- Disabled account
- Unauthorized access
- Forbidden role action
- Invalid upload type
- Executable file rejected
- Unsafe SVG rejected or sanitized
- Storage write failure
- Database failure
- Rate limit exceeded
- Blocked request, internally logged but externally returned according to configured block behavior

External error responses should avoid exposing sensitive internal details.

## 26. Suggested First-Version Scope

The first implementation should include:

- Docker deployment
- SQLite migrations
- Local storage backend
- Login UI
- Manual user creation by admins
- RBAC roles
- Image upload UI
- Folder upload UI
- API upload
- Original-file storage
- Filename format `{original_base_name}_{uuid}.{extension}`
- Basic admin dashboard
- Public/private global access mode
- Anonymous IP rate limiting
- Referer allowlist with configurable no-referer behavior
- Editable blocklist rules
- Default block behavior `404`
- Optional `403` or `301` block behavior
- Upload validation for executable file detection
- SVG sanitization or SVG disable switch
- English and Simplified Chinese UI strings
- Audit logs

## 27. Future Enhancements

- S3, Cloudflare R2, and MinIO storage backends
- Per-user or per-image access modes
- Signed expiring URLs
- Image transformation URLs
- Advanced virus scanning integration, such as ClamAV
- ASN-based blocking
- Reverse DNS-based blocking
- Scheduled blocklist updates
- ShareX, PicGo, uPic, Typora, and Obsidian presets
- Backup and restore tooling
- Two-factor authentication

## 28. Open Implementation Decisions

The following decisions can be made during implementation:

- Whether the web UI is server-rendered or implemented with a lightweight frontend framework.
- Whether SVG is sanitized and allowed by default, or disabled by default with an admin override.
- Whether successful image view logs are stored in SQLite, written only to file logs, or sampled.
- Whether private mode uses authenticated sessions only in version one or also supports signed URLs.
- Whether default organization blocklists are shipped as a seed migration, editable YAML, or both.
