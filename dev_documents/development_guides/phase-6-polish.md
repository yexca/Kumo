# Phase 6: Polish 开发指导

## 1. 阶段目标

本阶段完成发布前打磨：补齐 English 和 Simplified Chinese 文案、完善 settings UI、明确 SVG 策略、加固安全响应头、清理错误信息、完善 Docker 文档，并对前五个阶段的主要流程做整体回归。

本阶段不是随意美化，而是把系统从“功能可用”整理到“可以交付给小团队长期使用”。

## 2. 前置条件

- Phase 1 到 Phase 5 的核心功能已完成。
- 前后端主要路由可用。
- 管理后台基础页面可用。
- Docker Compose 可启动。
- 日志和 audit 机制可用。

## 3. 交付物

- 完整英文 UI 文案。
- 完整简体中文 UI 文案。
- settings 页面完整化。
- SVG 上传策略最终实现。
- 安全响应头。
- CSRF 保护确认。
- 错误 code 与 message 清理。
- Docker 部署文档。
- `.env.example` 完整化。
- 回归测试清单。
- 发布前验收记录。

## 4. 实施顺序

1. 梳理所有用户可见文案。
2. 补齐 `en.json` 和 `zh-CN.json`。
3. 检查前端是否仍有硬编码 UI 字符串。
4. 完善 settings 页面所有第一版配置。
5. 实现或最终确认 SVG disabled/sanitize 策略。
6. 加固安全 headers 和 CSRF。
7. 清理 API 错误响应。
8. 完善 Docker 文档。
9. 做跨角色、跨访问模式、跨浏览器尺寸回归。
10. 修复发布阻断问题。

## 5. 国际化指导

### 5.1 文件

```text
frontend/src/i18n/en.json
frontend/src/i18n/zh-CN.json
```

所有用户可见文案必须外置：

- 页面标题。
- 按钮。
- 表单 label。
- placeholder。
- validation message。
- toast。
- empty state。
- error message。
- admin table column。
- settings option label。

不要把中文或英文直接写在 Svelte 组件里，除非是不可见测试 id 或技术常量。

### 5.2 语言选择顺序

必须符合设计：

1. 登录用户 preference。
2. Browser `Accept-Language`。
3. `APP_DEFAULT_LOCALE`。
4. English fallback。

前端和后端都要保持一致。后端返回 localized validation message 时，可以使用 request 的 Accept-Language 或用户 locale。

### 5.3 文案风格

英文：

- 简短、直接。
- 避免暴露内部实现。

中文：

- 使用简体中文。
- 管理后台用词保持一致，例如“用户”“图片”“访问模式”“拦截规则”“审计日志”。

错误文案不能泄露：

- 文件系统路径。
- SQL。
- token。
- hash。
- 签名密钥。
- stack trace。

## 6. Settings UI 完整化

`/admin/settings` 最终应覆盖第一版配置：

- Public base URL。
- Global access mode。
- Registration enabled。
- Anonymous rate limits。
- Allowed referer/no-referer behavior 的入口。
- Block response mode。
- Redirect URL。
- Image processing defaults。
- SVG upload policy。
- Access log enabled。
- Default locale。

其中 image processing defaults 在第一版可以只展示 disabled 状态和保存配置，不要求实现真实转换。

设置保存要求：

- 后端校验类型和值域。
- 前端显示保存状态。
- 写 audit log。
- 保存后影响运行时 settings，不要求重启。

## 7. SVG 策略

设计要求默认禁用 SVG。

最终实现有两个可接受路径：

### 7.1 推荐路径：默认禁用，可管理员开启并 sanitize

启用后必须：

- 移除 scripts。
- 移除 event handlers。
- 移除 external references。
- 移除 `foreignObject`。
- 移除 unsafe links。
- 移除 embedded active content。
- 失败时拒绝上传并返回 `svg_sanitization_failed`。

Serve SVG 时必须设置：

```text
Content-Type: image/svg+xml
X-Content-Type-Options: nosniff
Content-Security-Policy: default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'
```

### 7.2 简化路径：第一版保持禁用

如果 sanitize 库选择或安全性无法确认，第一版可以保持 SVG 禁用，但必须：

- settings 中明确显示 SVG disabled。
- 上传 SVG 返回 `svg_disabled`。
- 文档说明启用 SVG 是后续工作。

不要实现“允许 SVG 但不 sanitize”的中间状态。

## 8. 安全加固

### 8.1 响应头

普通 API 和前端建议设置：

```text
X-Content-Type-Options: nosniff
Referrer-Policy: same-origin
X-Frame-Options: DENY
Content-Security-Policy: default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'
```

开发模式下可以放宽 Vite 需要的 CSP，但生产构建必须收紧。

### 8.2 CSRF

所有 cookie-authenticated unsafe methods 必须有 CSRF 保护：

- POST。
- PATCH。
- DELETE。
- PUT，如有。

Bearer token API 可以不使用 CSRF，但必须清晰区分认证方式。

### 8.3 Cookie

复核：

- `HttpOnly`。
- `SameSite=Lax`。
- HTTPS public base URL 时 `Secure`。
- 合理过期。

### 8.4 Secrets

复核：

- token 只存 hash。
- session 只存 hash。
- signing secret 不写日志。
- `.env.example` 使用明显 placeholder。
- 错误响应不包含 secret。

## 9. 错误处理清理

统一 error codes：

```text
invalid_credentials
account_disabled
unauthorized
forbidden
invalid_upload_type
executable_rejected
svg_disabled
svg_sanitization_failed
storage_write_failed
database_error
rate_limited
not_found
```

要求：

- 外部 API 使用稳定 code。
- UI 根据 code 映射文案。
- 内部日志可以更详细。
- 不向用户显示 stack trace。
- request id 出现在响应中，便于排查。

## 10. Docker 与部署文档

必须提供或完善：

- Docker Compose 启动方式。
- `.env.example` 字段解释。
- 初始 Super Admin 创建规则。
- 数据 volume 说明。
- 上传 volume 说明。
- 日志 volume 说明。
- 配置 volume 说明。
- public base URL 设置说明。
- signing secret 设置说明。
- 端口 `7651` 说明。

需要特别说明：

- bootstrap 只在没有用户时执行。
- `APP_INITIAL_ADMIN_PASSWORD` 后续不会覆盖已有用户。
- 修改访问模式和 blocklist 可在后台完成。
- 默认 SVG 禁用。
- successful access log 默认是否启用。

## 11. UI 回归重点

### 11.1 通用

- 登录失败。
- 登录成功。
- 登出。
- session 过期。
- API 错误 toast。
- 空状态。
- 加载状态。

### 11.2 上传

- 单文件。
- 多文件。
- 文件夹。
- 进度显示。
- 部分失败。
- URL 复制。
- SVG 默认拒绝。
- 可执行文件伪装成图片被拒绝。

### 11.3 管理后台

- 用户创建。
- 用户禁用。
- 角色切换。
- 最后 Super Admin 保护。
- 图片删除。
- token 创建和删除。
- settings 保存。
- allowed domains。
- block rules。
- logs。
- audit。

### 11.4 访问控制

- public mode 匿名访问。
- private mode 匿名拒绝。
- signed URL 有效和过期。
- referer allowlist。
- no-referer deny。
- rate limit。
- blocklist 优先。

## 12. 测试建议

自动化测试：

- 后端核心单元测试全部通过。
- API 集成测试覆盖关键角色。
- 前端 build 成功。
- 基础端到端流程至少覆盖登录、上传、访问、管理设置。

手动验收：

1. 使用全新 volume 启动。
2. bootstrap 创建 admin。
3. 登录并创建 uploader。
4. uploader 上传图片。
5. public mode 匿名访问图片。
6. 切换 private mode 后匿名访问失败。
7. 创建 signed URL 并成功访问。
8. 新增 block rule 并确认优先拦截。
9. 查看 blocked log 和 audit log。
10. 重启容器后数据保留。

## 13. 发布前检查清单

- `.env.example` 完整。
- Docker Compose 只暴露前端端口。
- 后端未向宿主暴露非必要端口。
- SQLite WAL 开启。
- 上传目录可持久化。
- 日志目录可持久化。
- 所有 admin 写操作有 audit。
- 所有用户可见文案已 i18n。
- SVG 没有不安全允许状态。
- 错误响应不泄露内部信息。
- 访问控制决策链顺序正确。
- 默认 blocklist 可编辑。
- 文档说明默认账号初始化规则。

## 14. 完成标准

- English 和 Simplified Chinese UI 均可用。
- Settings UI 覆盖第一版配置。
- SVG 策略安全闭环。
- 安全 headers 和 CSRF 完成。
- API error code 稳定。
- Docker 文档可指导首次部署。
- 全流程回归通过。
- 没有已知发布阻断问题。

