# Phase 3: Admin And RBAC 开发指导

## 1. 阶段目标

本阶段将系统从“个人可上传”推进到“小团队可管理”。完成后，Super Admin 和 Admin 可以管理用户、管理全部图片、查看审计事件；普通用户只能访问自己权限允许的功能；API token 可以创建、列出和删除，并继承所属用户权限。

本阶段的关键不是做一个漂亮后台，而是让权限模型成为后端的强约束。

## 2. 前置条件

- Phase 1 认证与 session 可用。
- Phase 2 上传、图片元数据和图片库可用。
- `users`、`images`、`audit_logs` 基础表可用。
- 前端已有登录状态和路由保护。

## 3. 交付物

- RBAC permission 定义与检查函数。
- 管理员用户管理 API。
- API token 管理 API。
- 管理员图片管理 API。
- audit log 写入与查询。
- 管理后台基础页面。
- 用户管理页面。
- API token 页面。
- 管理员图片管理页面。
- 审计日志页面。
- Super Admin 保护规则。

## 4. 实施顺序

1. 定义 permission 常量和角色到权限的映射。
2. 将已有 handler 从角色判断改为 permission check。
3. 实现 Super Admin 保护规则。
4. 实现用户 CRUD API。
5. 实现 API token 创建、哈希存储、验证和删除。
6. 接入 token bearer authentication。
7. 实现管理员图片列表、筛选和删除。
8. 完善 audit log 写入。
9. 实现 admin 前端页面。
10. 做跨角色权限验收。

## 5. RBAC 指导

### 5.1 角色

角色：

```text
super_admin
admin
uploader
readonly
disabled
```

状态：

```text
active
disabled
```

`disabled` 可以作为角色存在，但账户状态也必须生效。只要 status 为 `disabled`，登录和 API token 都必须拒绝。

### 5.2 权限

建议定义显式权限：

```text
auth.login
images.upload
images.view_own
images.delete_own
images.manage_all
users.create
users.update
users.manage_super_admin
settings.manage
blocklists.manage
domains.manage
tokens.manage_self
logs.view
audit.view
```

handler 只检查权限，不直接检查角色名。只有 Super Admin 保护这种业务规则可以额外检查角色关系。

### 5.3 权限矩阵

必须满足设计文档的矩阵：

- Super Admin 拥有全部权限。
- Admin 可以管理非 Super Admin 用户。
- Uploader 可以上传、查看和删除自己的图片。
- Read-only 可以登录和查看允许范围内的图片，不能上传或删除。
- Disabled 无法登录，API token 被拒绝。

### 5.4 Super Admin 保护

必须实现：

- 最后一个 Super Admin 不能被禁用。
- 最后一个 Super Admin 不能被删除。
- 最后一个 Super Admin 不能被降级。
- Admin 不能修改 Super Admin 账户。
- Admin 不能创建 Super Admin，除非明确授权给 Super Admin 权限。

这些规则必须在事务中检查，避免并发请求同时破坏约束。

## 6. 用户管理 API

### 6.1 接口

```text
GET   /api/v1/admin/users
POST  /api/v1/admin/users
PATCH /api/v1/admin/users/{id}
```

建议补充：

```text
POST /api/v1/admin/users/{id}/reset-password
```

如果不新增 reset endpoint，也可以在 PATCH 中处理，但要避免误返回密码或哈希。

### 6.2 字段

管理员可设置：

- username，创建后是否允许修改由实现决定，建议第一版不允许修改。
- display_name。
- email。
- role。
- status。
- locale。
- password，仅创建或重置时使用。

永远不要返回：

- password hash。
- session hash。
- token hash。

### 6.3 审计

必须写入审计：

- 创建用户。
- 更新用户。
- 禁用用户。
- 重置密码。
- 角色变更。

metadata 中只存安全字段，例如角色变更前后，不存明文密码。

## 7. API Token 指导

### 7.1 行为

API token：

- 属于一个用户。
- 继承用户当前权限。
- 永久有效，直到手动删除。
- 创建时只显示一次明文。
- 数据库只保存哈希。
- 用户 disabled 后 token 必须拒绝。

### 7.2 接口

```text
POST   /api/v1/tokens
GET    /api/v1/tokens
DELETE /api/v1/tokens/{id}
```

权限：Authenticated，管理自己的 token。

Read-only 是否能创建 token 按设计为 optional read-only token view only。第一版建议 read-only 可以查看已有 token 元数据，但不能创建上传用途 token；若实现简单，可直接禁止 read-only 创建 token。

### 7.3 Token 格式

建议使用带前缀的高熵随机字符串，例如：

```text
ihp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

前缀便于日志识别 token 类型，但日志不得记录完整 token。

### 7.4 Bearer 认证

请求头：

```text
Authorization: Bearer {token}
```

认证顺序建议：

1. 如果存在 session cookie，尝试 session。
2. 如果存在 bearer token，尝试 token。
3. 两者冲突时可优先 session，也可以返回错误；需要保持一致。

上传 API 必须支持 bearer token。

## 8. 管理员图片管理

### 8.1 接口

可以复用：

```text
GET /api/v1/images
DELETE /api/v1/images/{id}
```

当用户拥有 `images.manage_all` 时返回全局图片；否则只返回自己的可见图片。

也可以新增：

```text
GET /api/v1/admin/images
DELETE /api/v1/admin/images/{id}
```

无论选择哪种，前后端应保持一致。

### 8.2 功能

管理员图片管理至少支持：

- 按 uploader 筛选。
- 按日期筛选。
- 按 MIME 类型筛选。
- 查看元数据。
- 删除图片。
- 复制 URL。

删除沿用 Phase 2 的软删除与物理文件删除策略。

## 9. Audit Log 指导

### 9.1 存储

审计记录存 SQLite，因为后台需要查询。

字段：

- id。
- timestamp。
- actor_user_id。
- actor_ip。
- action。
- target_type。
- target_id。
- metadata_json。

### 9.2 必须审计的动作

- 登录成功和失败。
- 登出。
- 上传。
- 删除图片。
- 创建用户。
- 更新用户。
- 禁用用户。
- 重置密码。
- 创建 API token。
- 删除 API token。

后续阶段补充 settings、block rules、allowed domains。

### 9.3 查询

```text
GET /api/v1/admin/audit-logs
```

支持：

- 时间倒序。
- 分页。
- actor 过滤。
- action 过滤。

不要一次读取全部审计记录。

## 10. 前端开发指导

### 10.1 Admin 导航

后台路由：

```text
/admin
/admin/users
/admin/images
/admin/logs
/admin/audit
```

本阶段 `/admin/logs` 可以先展示占位或只链接到 audit，daily log viewer 在 Phase 5 完成。

### 10.2 用户管理页

需要支持：

- 用户列表。
- 创建用户。
- 编辑 display name、email、role、status、locale。
- 重置密码。
- 禁用用户。
- 对无法操作的 Super Admin 显示禁用状态，而不是让请求失败后才反馈。

但前端隐藏按钮只是体验优化，后端仍必须强校验。

### 10.3 Token 管理页

需要支持：

- token 列表。
- 创建 token。
- 创建成功后显示一次明文。
- 删除 token。
- 提醒用户 token 关闭后不可再次查看。

### 10.4 Admin 图片页

需要支持：

- 表格或网格。
- 筛选器。
- 删除确认。
- URL 复制。
- 元数据查看。

## 11. 测试建议

后端单元测试：

- 角色到权限映射。
- Super Admin 最后账户保护。
- Admin 不能修改 Super Admin。
- disabled 用户 token 被拒绝。
- token 明文只在创建响应出现。

接口测试：

- Uploader 无法访问 admin users。
- Admin 可以创建 uploader。
- Admin 无法创建或修改 Super Admin。
- Super Admin 可以修改 Admin。
- Read-only 无法上传。
- Token 可以上传图片。
- 删除 token 后不能再认证。

前端验收：

- 不同角色登录后导航不同。
- 管理员可以创建用户并用新用户登录。
- Token 创建后明文只展示一次。
- 审计页面能看到用户管理动作。

## 12. 完成标准

- 所有写操作和 admin 操作都有后端权限检查。
- Super Admin 保护规则有效。
- 用户管理 API 和页面可用。
- API token 创建、列出、删除和 bearer 认证可用。
- 管理员可以管理全部图片。
- audit logs 可查询。
- 跨角色测试通过。

## 13. 本阶段不做

- public/private mode 完整切换。
- signed URL。
- referer allowlist。
- anonymous rate limit。
- blocklist CRUD。
- daily log viewer。
- 完整 settings 页面。

