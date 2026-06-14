# Phase 5: Blocklist And Logs 开发指导

## 1. 阶段目标

本阶段实现请求拦截与运维可见性。完成后，系统可以加载默认 blocklist，管理员可以增删改查 block rules，被拦截请求按配置返回 `404`、`403` 或 `301`，并写入每日日志文件；管理员可以在后台查看审计事件和近期日志。

本阶段尤其要注意：blocklist 数据必须是配置和数据库数据，不能硬编码在请求匹配逻辑中。

## 2. 前置条件

- Phase 4 图片访问决策链已固定。
- settings 管理可用。
- admin 后台和 audit log 可用。
- `/app/logs` volume 可用。
- `block_rules` 表已存在或可迁移创建。

## 3. 交付物

- 默认 block rules seed。
- `backend/config/default_block_rules.yaml`。
- YAML 导入或加载逻辑。
- blocklist 匹配模块。
- admin blocklist CRUD API。
- block response mode 设置。
- 每日日志 writer。
- blocked request log。
- admin log viewer。
- 相关测试。

## 4. 实施顺序

1. 创建默认 blocklist seed SQL。
2. 创建 editable YAML 默认配置。
3. 实现 block rules repository。
4. 实现 rule matcher。
5. 将 blocklist 检查接入 `/i/{id}` 决策链首位。
6. 实现 block response mode。
7. 实现 daily file logger。
8. 实现 blocked request log。
9. 实现 admin block rules API 和页面。
10. 实现 admin logs API 和页面。
11. 做拦截、日志和配置验收。

## 5. Block Rules 数据

### 5.1 表结构

字段按设计文档：

- id。
- type。
- value。
- organization。
- description。
- source。
- enabled。
- created_by_user_id。
- created_at。
- updated_at。

索引：

- `idx_block_rules_type_enabled`
- `idx_block_rules_organization`

### 5.2 Rule Types

Version 1 支持：

```text
domain
domain_suffix
ip
cidr
user_agent
```

ASN 和 reverse DNS 暂不实现，除非后续另行确认。

### 5.3 Source

`source` 取值：

```text
seed
config
admin
```

seed 表示随迁移写入的默认规则。config 表示从 YAML 导入。admin 表示管理员手动创建。

## 6. 默认 Blocklist

### 6.1 文件

必须提供：

```text
backend/seeds/default_block_rules.sql
backend/config/default_block_rules.yaml
```

SQL 用于首装 seed。YAML 用于文档化、审查和后续可编辑导入。

### 6.2 内容范围

默认数据应包括可识别的：

- Tencent。
- Alibaba。
- Baidu。
- 常见 crawler。
- 常见 scanner。
- 常见 SNS 或内容审核基础设施。

因为 IP 归属会变化，默认 IP/CIDR 必须作为数据存在，并在文档中提醒维护者定期复核。

### 6.3 禁止事项

不要：

- 在 Go 代码中写死 IP 段。
- 在 matcher 中写死组织名。
- 把默认规则做成不可删除常量。
- 假设 blocklist 永远正确。

管理员必须可以禁用、修改或删除默认规则。

## 7. Matcher 指导

### 7.1 输入

matcher 接收：

- source IP。
- request host 或 referer host，如规则需要。
- user agent。
- path。
- method。

本阶段主要用于图片访问请求，但模块不应绑定 `/i/{id}`。

### 7.2 匹配规则

`ip`：

- source IP 完全匹配。

`cidr`：

- source IP 落在 CIDR 范围内。

`domain`：

- host 完全匹配。

`domain_suffix`：

- host 等于 suffix 或以 `.` + suffix 结尾。

`user_agent`：

- substring 匹配，建议大小写不敏感。

### 7.3 性能

规则数量预计不大。第一版可以内存缓存启用规则，并在 CRUD 后刷新。

需要注意：

- CIDR 解析应在加载时完成，避免每个请求重复 parse。
- disabled 规则不参与匹配。
- matcher 返回第一条命中规则即可，但日志要包含 rule id 和 type。

## 8. Block Response

默认：

```text
404
```

可配置：

- `404`
- `403`
- `301`

如果配置为 `301` 但没有 `block_redirect_url`：

- fallback 到 `404`。
- 写 application warning。

被 blocklist 命中的请求不应继续执行 access mode、referer 或 rate limit 逻辑。

## 9. Daily File Logs

### 9.1 文件命名

日志目录：

```text
/app/logs
```

文件：

```text
app-YYYY-MM-DD.log
auth-YYYY-MM-DD.log
upload-YYYY-MM-DD.log
blocked-YYYY-MM-DD.log
audit-YYYY-MM-DD.log
access-YYYY-MM-DD.log
```

本阶段必须实现 blocked、app、audit。auth 和 upload 可以接入已有事件。

成功图片访问日志默认建议关闭，只在配置打开时写 `access-YYYY-MM-DD.log`。

### 9.2 日志格式

建议使用 JSON Lines，便于后台分页和后续机器处理。

blocked log 每条必须包含：

- timestamp。
- source_ip。
- method。
- path。
- user_agent。
- referer。
- matched_rule_id。
- matched_rule_type。
- response_behavior。

不要写入 cookie、完整 token、密码、签名密钥等秘密。

### 9.3 写入策略

第一版可以按日期打开文件并追加。日期变化时切换文件。

要处理：

- 日志目录不存在时创建。
- 写入失败时不要导致图片请求 panic。
- 并发写入安全。

## 10. Admin API

### 10.1 Block Rules

```text
GET    /api/v1/admin/block-rules
POST   /api/v1/admin/block-rules
PATCH  /api/v1/admin/block-rules/{id}
DELETE /api/v1/admin/block-rules/{id}
```

支持过滤：

- type。
- organization。
- enabled。
- source。

写操作必须 audit。

### 10.2 Logs

```text
GET /api/v1/admin/logs
```

建议参数：

- `type`
- `date`
- `cursor` 或 `offset`
- `limit`

读取日志时必须限制最大行数，避免一次加载大文件。

### 10.3 Settings

补充设置：

- `block_response_mode`
- `block_redirect_url`
- `access_log_enabled`

## 11. 前端开发指导

### 11.1 Block Rules 页面

路由：

```text
/admin/block-rules
```

功能：

- 规则列表。
- 过滤 type、organization、enabled。
- 新建规则。
- 编辑规则。
- 启用/禁用。
- 删除。
- 显示 source。

对 seed 规则不要做成不可编辑，只需提示其来源。

### 11.2 Logs 页面

路由：

```text
/admin/logs
```

功能：

- 选择日志类型。
- 选择日期。
- 分页查看。
- 查看 blocked request 详情。
- 显示读取失败或文件不存在状态。

不要把日志页面做成一次性全文下载。

### 11.3 Settings 补充

在 `/admin/settings` 增加：

- block response mode。
- redirect URL。
- access log enabled。

当 mode 为 `301` 时，UI 要要求 redirect URL。

## 12. 测试建议

后端单元测试：

- IP 匹配。
- CIDR 匹配。
- domain 精确匹配。
- domain suffix 匹配。
- user agent substring 匹配。
- disabled 规则不匹配。
- `301` 缺 redirect URL fallback 到 `404`。
- JSONL 日志写入。

接口测试：

- 命中 blocklist 返回默认 `404`。
- 配置 `403` 后返回 forbidden。
- 配置 `301` 且 URL 存在后重定向。
- 被 blocked 请求写入日志。
- Admin 可以 CRUD block rules。
- 非 admin 不能访问 blocklist API。

前端验收：

- 新增 user agent 规则后立即生效。
- 禁用规则后不再拦截。
- 日志页面能看到 blocked request。
- 删除规则写入 audit log。

## 13. 完成标准

- 默认 blocklist 随系统提供。
- blocklist 数据可由管理员编辑。
- matcher 覆盖所有 version 1 rule types。
- blocklist 位于访问决策链第一位。
- block response mode 生效。
- blocked request 写入 daily log。
- admin log viewer 可分页查看日志。
- 相关 audit log 完整。

## 14. 本阶段不做

- ASN 匹配。
- reverse DNS 匹配。
- 自动更新 blocklist。
- 高级日志搜索引擎。
- 日志写入 SQLite。

