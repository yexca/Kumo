# Image Host

Image Host 是一个面向小团队的轻量自托管图床服务。它提供网页界面、上传 API、本地文件存储、SQLite 元数据、基于角色的权限控制、签名图片链接、防盗链、可编辑拦截规则、审计日志，以及英文/简体中文界面。

## 功能

- 支持单文件、多文件、拖放和文件夹上传。
- 支持通过永久 Bearer Token 调用上传 API。
- 图片公开地址使用 `/i/{id}` 格式，不暴露真实存储路径。
- 支持公开模式和私有模式；私有模式可通过登录会话、API Token 或限时签名链接访问。
- 使用 SQLite 数据库和普通 SQL 迁移。
- 使用 Docker 保存数据库、日志和运行配置，上传文件挂载到 `data/uploads`。
- 支持 Super Admin、Admin、Uploader、Read-only、Disabled 用户角色。
- 管理后台包含用户、图片、系统设置、允许来源域名、拦截规则、日志和审计记录。
- 上传前校验图片签名、文件名、路径穿越、SVG 策略和可执行文件特征。
- 内置可编辑的默认拦截规则，用于常见爬虫、扫描器、SNS 和内容审核基础设施。

当前版本支持上传 JPEG、PNG、GIF、WebP 和 AVIF。SVG 上传已禁用，安全 SVG 清洗支持属于后续工作。

## 快速开始

前置条件：

- Docker，并支持 Docker Compose。

启动服务：

```powershell
Copy-Item .env.example .env
docker compose up --build
```

打开：

```text
http://localhost:7651
```

`.env.example` 中的首次启动账号是：

```text
用户名：admin
密码：change-me
```

在本地测试之外部署前，请修改 `APP_INITIAL_ADMIN_PASSWORD` 和 `APP_SIGNING_SECRET`。

## 部署

Docker Compose 会启动两个服务：

- `frontend`：提供构建后的 Svelte 前端，代理 `/api/*` 和 `/i/*`，并对外暴露主机端口 `7651`。
- `backend`：运行 Go API，只在 Docker 内部网络监听 `8080`。

持久卷：

| 卷名 | 容器路径 | 用途 |
| --- | --- | --- |
| `app_data` | `/app/data` | SQLite 数据库，路径为 `/app/data/app.db` |
| `data/uploads` | `/app/uploads` | 上传后的图片文件 |
| `app_logs` | `/app/logs` | 按天写入的应用、认证、上传、审计、拦截和可选访问日志 |
| `app_config` | `/app/config` | 运行时配置目录 |

常用命令：

```powershell
docker compose up -d --build
docker compose logs -f
docker compose down
```

如果要改对外端口，请修改 `docker-compose.yml` 中 `frontend` 的端口映射，例如 `8088:7651`。

## 配置

复制 `.env.example` 为 `.env`，并在首次生产启动前调整配置。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `APP_PUBLIC_BASE_URL` | `http://localhost:7651` | 生成图片链接和签名链接时使用的基础 URL |
| `APP_INITIAL_ADMIN_USERNAME` | `admin` | 首个 Super Admin 用户名，仅在数据库没有用户时生效 |
| `APP_INITIAL_ADMIN_PASSWORD` | `change-me` | 首个 Super Admin 密码，仅在数据库没有用户时生效 |
| `APP_INITIAL_ADMIN_EMAIL` | 空 | 首个 Super Admin 邮箱，可选 |
| `APP_SIGNING_SECRET` | `change-me-random-secret` | 用于 API Token 哈希和签名 URL 的密钥 |
| `APP_DEFAULT_ACCESS_MODE` | `public` | 初始访问模式：`public` 或 `private` |
| `APP_REGISTRATION_ENABLED` | `false` | 是否启用公开注册 |
| `APP_DEFAULT_LOCALE` | `en` | 默认语言：`en` 或 `zh-CN` |
| `APP_MAX_UPLOAD_BYTES` | `20971520` | 单个上传文件最大字节数 |
| `APP_MAX_BATCH_FILES` | `100` | 单次批量上传最大文件数 |

首次管理员相关变量只会在数据库没有任何用户时创建首个 Super Admin，不会覆盖已有账号。

管理员可在 `/admin/settings` 修改这些运行时设置：

- 公开基础 URL。
- 图片公开/私有访问模式。
- 是否启用注册。
- 匿名图片访问限流次数和时间窗口。
- 无 `Referer` 请求的处理方式。
- 拦截响应模式：`404`、`403` 或 `301`。
- `301` 拦截响应的跳转地址。
- 是否记录成功访问日志。
- 默认语言。
- SVG 上传策略。
- 默认关闭的图片处理选项。

全局访问模式和拦截规则修改后无需重启即可生效。

## 首次上线检查

1. 复制 `.env.example` 为 `.env`。
2. 设置足够长且随机的 `APP_SIGNING_SECRET`。
3. 设置强密码 `APP_INITIAL_ADMIN_PASSWORD`。
4. 将 `APP_PUBLIC_BASE_URL` 改为最终公网地址。
5. 执行 `docker compose up -d --build`。
6. 登录后为团队成员创建独立账号。
7. 检查 `/admin/settings`、允许域名和拦截规则。

## 用户角色

| 角色 | 能力 |
| --- | --- |
| Super Admin | 完整权限，包括管理 Super Admin 账号 |
| Admin | 管理非 Super Admin 用户、全部图片、设置、允许域名、拦截规则、日志和审计记录 |
| Uploader | 上传、查看自己的图片、删除自己的图片、管理自己的 API Token |
| Read-only | 登录并查看可见图片 |
| Disabled | 无法登录；API Token 会被拒绝 |

系统不允许降级或禁用最后一个处于 active 状态的 Super Admin。

## 图片访问

公开模式下，匿名用户可以访问图片地址，除非请求命中拦截规则、来源域名策略或限流。

私有模式下，需要满足以下任一条件：

- 拥有有效登录会话。
- 使用有效 Bearer API Token。
- 使用该图片的有效签名链接。

签名链接格式：

```text
/i/{id}?expires={unix_timestamp}&sig={signature}
```

拦截规则仍然会作用于签名链接。

## 上传安全

文件保存前会进行校验：

- 检查文件签名，不只依赖扩展名。
- 拒绝可执行文件格式和类似脚本的内容。
- 拒绝危险文件名和路径穿越。
- 存储文件名格式为 `{sanitized_original_base}_{uuid}.{extension}`。
- 文件夹上传的相对路径只作为元数据记录，不会出现在公开图片地址中。
- 当前版本拒绝 SVG。

## API

所有 API 响应均为 JSON：

```json
{
  "data": {},
  "request_id": "req_..."
}
```

错误响应格式：

```json
{
  "error": {
    "code": "forbidden",
    "message": "Permission denied."
  },
  "request_id": "req_..."
}
```

### 认证

网页登录使用 Cookie 会话和 CSRF 保护。Bearer Token 请求不需要 CSRF 请求头。

可以在页面的 Tokens 功能中创建 Token，也可以调用：

```powershell
$body = @{ name = "automation" } | ConvertTo-Json
Invoke-RestMethod http://localhost:7651/api/v1/tokens `
  -Method Post `
  -ContentType "application/json" `
  -Body $body `
  -Headers @{ Authorization = "Bearer <existing-token>" }
```

Token 明文只会在创建时返回一次。

### 使用 Bearer Token 上传

单文件：

```powershell
curl.exe -H "Authorization: Bearer <token>" `
  -F "file=@C:\path\image.png" `
  http://localhost:7651/api/v1/upload
```

批量上传：

```powershell
curl.exe -H "Authorization: Bearer <token>" `
  -F "files=@C:\path\one.jpg" `
  -F "relative_path=album/one.jpg" `
  -F "files=@C:\path\two.png" `
  -F "relative_path=album/two.png" `
  http://localhost:7651/api/v1/upload/batch
```

### 主要接口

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

## 备份和恢复

请备份这些 Docker 卷：

- `app_data`
- `data/uploads`
- `app_logs`
- `app_config`

简单冷备份可以先停止服务：

```powershell
docker compose down
```

然后用服务器上的常规备份工具归档 Docker 卷数据和本地上传目录。最重要的是 `/app/data/app.db` 下的 SQLite 数据库和 `data/uploads` 下的上传文件树。

## 更新

1. 先备份持久卷。
2. 拉取或复制新版本。
3. 检查 `.env.example` 是否新增变量。
4. 执行：

```powershell
docker compose up -d --build
```

数据库迁移会在后端启动时自动执行。

## 本地校验

仓库中的 `env/README.md` 记录了可复现环境。推荐运行方式仍然是 Docker，但本工作区也可以使用存放在 `env/` 下的本地 Go 和 Node 工具链。

后端测试：

```powershell
cd backend
..\env\go\bin\go.exe test ./...
```

前端生产构建：

```powershell
cd frontend
$env:PATH = "$PWD\..\env\node;$env:PATH"
npm.cmd run build
```

Docker 构建：

```powershell
docker compose build
```

## 当前限制

- 仅支持单节点部署。
- 仅支持 SQLite 和本地文件系统存储。
- 公开注册默认关闭。
- API Token 创建后永久有效，直到手动删除。
- SVG 上传已禁用。
- 成功图片访问日志默认关闭。
- 当前版本不包含 S3/R2/MinIO 存储、备份工具、双因素认证和定时更新拦截规则。
