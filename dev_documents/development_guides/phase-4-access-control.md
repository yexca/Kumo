# Phase 4: Access Control 开发指导

## 1. 阶段目标

本阶段实现图片访问控制能力。完成后，系统可以在 public mode 与 private mode 之间全局切换，private mode 下支持 session、API token 和 signed URL 访问；同时实现 anonymous rate limit、referer allowlist 和 no-referer 行为。

本阶段的核心是统一 `/i/{id}` 的访问决策链，避免规则散落在多个 handler 中。

## 2. 前置条件

- Phase 2 `/i/{id}` 已可访问图片。
- Phase 3 RBAC 和 API token 已可用。
- settings 服务可以读写数据库配置。
- 管理后台基础结构可用。

## 3. 交付物

- 全局访问模式设置。
- private mode 授权逻辑。
- signed URL 创建与校验。
- anonymous rate limiter。
- referer allowlist。
- no-referer 策略。
- 管理后台 access settings 页面。
- allowed domains 管理页面。
- 对应测试。

## 4. 实施顺序

1. 梳理 `/i/{id}` 访问决策链。
2. 实现 settings 中的 access mode 读取。
3. 实现 private mode 下 session 和 token 授权。
4. 实现 signed URL 生成与校验。
5. 实现 anonymous rate limit。
6. 实现 allowed domains 数据表和匹配逻辑。
7. 实现 no-referer 行为。
8. 实现管理 API 和前端设置页面。
9. 做 public/private 和 referer 场景验收。

## 5. 图片访问决策链

最终顺序必须是：

```text
blocklist -> image exists -> access mode -> referer allowlist -> anonymous rate limit -> serve
```

本阶段 blocklist 还未完整实现，可以保留空检查或接口占位，但位置要固定。

### 5.1 为什么顺序重要

- blocklist 优先级最高，后续 Phase 5 加入后不能被登录态或 signed URL 绕过。
- 图片不存在或已删除应尽早返回。
- access mode 决定是否需要认证。
- referer allowlist 用于 hotlink protection。
- rate limit 控制匿名流量。

## 6. Public Mode

public mode 行为：

- 匿名用户可以访问图片。
- 仍受 referer allowlist 影响。
- 仍受 anonymous rate limit 影响。
- 未来仍受 blocklist 影响。
- 已删除或不存在图片返回 not found。

默认全局模式为 `public`。

## 7. Private Mode

private mode 下允许访问的情况：

- 当前 session 用户有权限查看该图片。
- bearer token 有权限查看该图片。
- signed URL 有效且未过期。

权限判断：

- 上传者可以查看自己的图片。
- 拥有 `images.manage_all` 的用户可以查看全部图片。
- read-only 用户可查看其被允许范围内的图片。第一版可以按“自己的可见图片 + public image library 规则”简化，但必须与产品设定保持一致。

private mode 下未授权访问建议返回 `404` 或 `403`，具体由 privacy failure behavior 配置决定。如果配置尚未独立提供，本阶段可以统一返回 `404`，减少资源枚举风险。

## 8. Signed URL

### 8.1 创建接口

```text
POST /api/v1/images/{id}/signed-url
```

权限：图片 owner 或 admin。

请求应允许指定过期时间，例如分钟数或 unix timestamp。必须设置最大允许有效期，防止误创建永久 signed URL。

### 8.2 URL 格式

```text
/i/{id}?expires={unix_timestamp}&sig={hmac}
```

签名输入：

```text
GET
/i/{id}
expires={unix_timestamp}
```

### 8.3 校验规则

- `expires` 必须存在。
- `sig` 必须存在。
- 当前时间必须早于 expires。
- HMAC 使用 `APP_SIGNING_SECRET`。
- 签名比较使用 constant-time compare。
- signed URL 只绕过登录要求，不绕过 blocklist、referer allowlist 和 rate limit，除非未来新增配置。

### 8.4 密钥要求

如果 `APP_SIGNING_SECRET` 为空：

- 开发环境可以启动但必须 warning。
- 生产部署应在文档中要求显式设置。
- 不得使用固定内置密钥。

## 9. Anonymous Rate Limiting

### 9.1 范围

匿名图片访问必须限流。登录用户默认不限制上传。

本阶段实现单节点内存限流即可。

### 9.2 Key

key 为规范化 source IP。

如果部署在反向代理后，必须明确只信任受控代理传入的 forwarded header。第一版如果没有 trusted proxy 配置，建议直接使用 remote address，避免伪造。

### 9.3 配置

settings 中至少包含：

- anonymous limit。
- window。
- exceeded behavior。

默认行为：

- 允许匿名访问。
- 达到限制后返回 `rate_limited`，HTTP 429。

### 9.4 实现

可用 token bucket 或 sliding window。

需要有清理过期 key 的机制，避免长期运行内存增长。

## 10. Referer Allowlist

### 10.1 数据表

`allowed_domains` 字段按设计文档：

- id。
- pattern。
- enabled。
- created_by_user_id。
- created_at。
- updated_at。

### 10.2 规则类型

支持：

- exact host，例如 `example.com`。
- wildcard suffix，例如 `*.example.com`。

pattern 存储时应规范化：

- 小写。
- 去除 scheme。
- 去除 path。
- 去除尾部点。
- IDN 处理可按实现能力决定，但要避免直接把完整 URL 当 host 匹配。

### 10.3 匹配行为

- 无 allowed domain 规则时，referer 检查跳过。
- 有规则时，referer host 必须匹配启用规则。
- no-referer 默认 allow。
- no-referer 可配置为 deny。

如果 `Referer` 格式无效，建议按不匹配处理。

## 11. 管理 API

### 11.1 Settings

```text
GET   /api/v1/admin/settings
PATCH /api/v1/admin/settings
```

本阶段 settings 至少支持：

- `global_access_mode`
- `anonymous_rate_limit`
- `anonymous_rate_window`
- `rate_limit_exceeded_behavior`
- `no_referer_behavior`

### 11.2 Allowed Domains

```text
GET    /api/v1/admin/allowed-domains
POST   /api/v1/admin/allowed-domains
PATCH  /api/v1/admin/allowed-domains/{id}
DELETE /api/v1/admin/allowed-domains/{id}
```

所有写操作必须写 audit log。

## 12. 前端开发指导

### 12.1 Access Settings 页面

放在：

```text
/admin/settings
```

需要支持：

- public/private mode 切换。
- anonymous rate limit 配置。
- no-referer allow/deny。
- 保存反馈。
- 保存失败时显示后端错误。

### 12.2 Allowed Domains 页面

放在：

```text
/admin/domains
```

需要支持：

- 列表。
- 新增 exact 或 wildcard pattern。
- 启用/禁用。
- 删除。
- 基础格式校验。

### 12.3 Signed URL UI

在图片详情或图片库操作中加入：

- 创建 signed URL。
- 选择有效期。
- 复制生成链接。

UI 应明确 signed URL 有过期时间。

## 13. 测试建议

后端单元测试：

- signed URL 生成与校验。
- signed URL 过期。
- HMAC constant-time compare 封装。
- exact host 匹配。
- wildcard host 匹配。
- no-referer allow/deny。
- rate limiter 超限。

接口测试：

- public mode 匿名可访问。
- private mode 匿名不可访问。
- private mode owner session 可访问。
- private mode bearer token 可访问。
- signed URL 可访问 private 图片。
- 过期 signed URL 不可访问。
- referer 不匹配被拒绝。
- no-referer deny 生效。

前端验收：

- 切换 private 后匿名打开图片失败。
- 创建 signed URL 后无登录也可访问。
- 添加 allowed domain 后匹配域可访问。
- 禁用 allowed domain 后规则不再生效。

## 14. 完成标准

- public/private mode 可全局切换。
- private mode 授权规则生效。
- signed URL 可生成、访问和过期。
- anonymous rate limit 生效。
- referer allowlist 和 no-referer 策略生效。
- settings 与 allowed domains 管理页面可用。
- 所有 access-control 写操作有 audit log。

## 15. 本阶段不做

- blocklist 默认数据。
- block response 404/403/301。
- daily blocked log。
- 完整 admin log viewer。
- SVG sanitize 完整体验。

