# Phase 1: Foundation 开发指导

## 1. 阶段目标

本阶段建立项目可以持续迭代的基础骨架。完成后，系统应能通过 Docker Compose 启动前后端，后端可以连接 SQLite、运行迁移、加载配置、创建初始 Super Admin，并支持最小可用的登录与会话认证。

本阶段不追求上传、图片访问、完整管理后台或复杂权限体验。重点是把项目结构、启动流程、配置边界、数据库迁移和认证基础一次打稳。

## 2. 输入依据

- `dev_documents/design/image-host-design.md`
- `dev_documents/requirements/image-host-requirements.md`

实现时以详细设计文档为主；当需求文档与设计文档存在差异时，优先遵循详细设计文档中的已确认决策。

## 3. 交付物

- 后端 Go 项目结构。
- 前端 Svelte + Vite 项目结构。
- Docker Compose 启动文件。
- 后端 Dockerfile 与前端 Dockerfile。
- `.env.example`。
- SQLite 迁移框架与初始表。
- 配置加载模块。
- 初始 Super Admin 首次启动创建逻辑。
- 登录、登出、当前用户接口。
- 最小登录页面。
- 基础测试或可重复的手动验收步骤。

## 4. 建议目录结构

后端：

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
  internal/settings/
  migrations/
  seeds/
```

前端：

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

根目录：

```text
docker-compose.yml
.env.example
```

## 5. 实施顺序

1. 初始化后端 Go module。
2. 初始化前端 Svelte + Vite 项目。
3. 添加 Docker Compose 和两个容器构建文件。
4. 实现后端配置加载。
5. 实现 SQLite 连接与迁移执行。
6. 编写初始数据库结构。
7. 实现密码哈希、会话 token 哈希和 cookie 设置。
8. 实现初始 Super Admin bootstrap。
9. 实现最小认证 API。
10. 实现前端登录页面和 `/api/v1/me` 状态检查。
11. 做端到端启动验收。

## 6. 后端开发指导

### 6.1 启动流程

`cmd/server` 应按固定顺序启动：

1. 加载配置。
2. 打开 SQLite。
3. 设置 SQLite PRAGMA。
4. 执行迁移。
5. 写入默认 settings seed。
6. 如果用户表为空，按环境变量创建初始 Super Admin。
7. 构建 router 和 middleware。
8. 启动 HTTP server。

初始启动失败时，日志要明确指出是配置、数据库、迁移还是监听端口问题。

### 6.2 配置模块

配置来源顺序：

1. 内置默认值。
2. `/app/config/config.yaml`，本阶段可以先保留接口，允许文件不存在。
3. 环境变量。
4. 数据库 settings，本阶段仅完成 seed，不要求完整管理界面。

本阶段必须支持的环境变量：

```text
APP_HTTP_ADDR
APP_PUBLIC_BASE_URL
APP_DB_PATH
APP_UPLOAD_PATH
APP_LOG_PATH
APP_CONFIG_PATH
APP_DEFAULT_ACCESS_MODE
APP_REGISTRATION_ENABLED
APP_DEFAULT_LOCALE
APP_INITIAL_ADMIN_USERNAME
APP_INITIAL_ADMIN_PASSWORD
APP_INITIAL_ADMIN_EMAIL
APP_SIGNING_SECRET
```

不要在 HTTP handler 中直接读取环境变量。handler 只能依赖已经构造好的配置对象或 settings 服务。

### 6.3 数据库模块

SQLite 连接初始化必须执行：

```sql
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
```

迁移策略：

- 使用 plain SQL 文件。
- 使用 `schema_migrations` 表记录已执行迁移。
- 迁移必须幂等地按文件名顺序执行。
- 本阶段不要引入 ORM。

### 6.4 初始表

本阶段至少创建：

- `schema_migrations`
- `users`
- `sessions`
- `settings`
- `audit_logs`

可以同时创建后续阶段需要的空表，例如 `api_tokens`、`images`、`upload_batches`、`allowed_domains`、`block_rules`，但如果创建，就必须与设计文档字段保持一致。

### 6.5 Bootstrap Super Admin

规则必须严格遵守：

- 迁移完成后再执行 bootstrap。
- 如果 `users` 表为空，并且 `APP_INITIAL_ADMIN_USERNAME` 与 `APP_INITIAL_ADMIN_PASSWORD` 存在，则创建 `super_admin`。
- 如果已经存在用户，忽略 bootstrap 环境变量。
- 如果没有用户且缺少 bootstrap 凭据，启动不必失败，但必须写清晰 warning。
- bootstrap 不能覆盖、重置或修改已有账户。

### 6.6 认证

本阶段实现：

- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `GET /api/v1/me`

密码哈希使用 Argon2id。会话 token 只向客户端展示一次，数据库只保存哈希。

Cookie 要求：

- `HttpOnly`
- `SameSite=Lax`
- 当 public base URL 使用 HTTPS 时设置 `Secure`
- 默认过期时间 7 天

### 6.7 中间件

建议先实现以下 middleware：

- request id
- panic recovery
- structured error response
- authentication context
- basic security headers

CSRF 可以在本阶段搭好接口，最迟在有 cookie-authenticated unsafe methods 前完成。

## 7. 前端开发指导

### 7.1 页面范围

本阶段只需要：

- `/login`
- 登录后默认入口，可以临时跳转到 `/images` 或一个简单占位页。
- 应用启动时调用 `/api/v1/me`。

### 7.2 API 客户端

前端统一从 `src/api/` 调用后端，不要在组件中散落 `fetch` 细节。

API 客户端应处理：

- JSON success/error shape。
- `401` 后清理本地用户状态。
- request id 可展示给调试日志，但不要作为普通用户主流程文案。

### 7.3 用户状态

用 store 保存：

- 当前用户。
- 权限列表或角色。
- 登录状态加载中。
- 当前 locale。

本阶段可以先只根据角色做最小页面控制，但后端必须保留后续显式 permission check 的设计空间。

## 8. Docker 指导

Compose 默认只暴露前端：

```text
7651 -> frontend:7651
```

后端只在 Compose 内网监听，例如 `backend:8080`。

需要挂载的 volume：

- `/app/data`
- `/app/uploads`
- `/app/logs`
- `/app/config`

`.env.example` 必须包含：

```text
APP_PUBLIC_BASE_URL=http://localhost:7651
APP_INITIAL_ADMIN_USERNAME=admin
APP_INITIAL_ADMIN_PASSWORD=change-me
APP_INITIAL_ADMIN_EMAIL=
APP_SIGNING_SECRET=change-me-random-secret
APP_DEFAULT_ACCESS_MODE=public
APP_REGISTRATION_ENABLED=false
```

## 9. API 响应规范

成功：

```json
{
  "data": {},
  "request_id": "req_..."
}
```

失败：

```json
{
  "error": {
    "code": "invalid_credentials",
    "message": "Invalid username or password."
  },
  "request_id": "req_..."
}
```

不要返回 stack trace、SQL、文件系统路径、哈希、token 或环境变量值。

## 10. 安全要求

本阶段必须完成：

- Argon2id 密码哈希。
- session token 哈希存储。
- 禁用 disabled 用户登录。
- 安全 cookie 基础属性。
- 登录失败使用统一错误，不暴露用户名是否存在。
- 响应不暴露内部错误细节。

本阶段建议完成：

- CSRF 框架。
- 基础安全响应头。
- auth 相关审计日志。

## 11. 测试建议

后端单元测试：

- 配置默认值与环境变量覆盖。
- 迁移重复执行不会重复应用。
- bootstrap 只在空用户表执行。
- Argon2id verify 成功与失败。
- disabled 用户无法登录。
- logout 后 session 不可再用。

接口测试：

- 未登录访问 `/api/v1/me` 返回未认证状态或空用户。
- 错误密码返回 `invalid_credentials`。
- 正确登录设置 cookie。
- 登录后 `/api/v1/me` 返回当前用户。

手动验收：

1. 使用 `.env.example` 启动 Compose。
2. 首次启动自动创建 admin。
3. 使用 admin 登录成功。
4. 重启后不会重复创建或覆盖 admin。
5. 前端通过 `7651` 可访问。

## 12. 完成标准

- `docker compose up` 可以启动前后端。
- SQLite 文件创建在 `/app/data/app.db`。
- 迁移记录可查询。
- 初始 Super Admin 创建逻辑符合规则。
- 登录、登出、当前用户接口可用。
- 前端登录页面可完成登录流程。
- 所有外部错误都符合统一 JSON 结构。
- 本阶段测试通过，或有明确的手动验收记录。

## 13. 本阶段不做

- 图片上传。
- 图片访问 `/i/{id}`。
- API token。
- 完整用户管理界面。
- blocklist 和 referer 规则。
- signed URL。
- 中英完整文案。

