# Phase 2: Upload And Image Serving 开发指导

## 1. 阶段目标

本阶段实现图片从上传到访问的核心闭环。完成后，登录用户可以通过 Web UI 或 API 上传单图、多图和文件夹式批量上传，后端完成文件校验和本地存储，数据库记录图片元数据，并通过 `/i/{id}` 提供图片访问。

本阶段默认按 public mode 处理图片访问，但要为后续 private mode、referer allowlist、rate limit 和 blocklist 留出清晰的检查链路。

## 2. 前置条件

- Phase 1 已完成。
- 后端有可用认证上下文。
- SQLite 迁移框架可用。
- 前端可以完成登录状态识别。
- Docker volume 已包含 `/app/uploads`。

## 3. 交付物

- storage 接口与 local filesystem 实现。
- 上传 API。
- 批量上传 API。
- 文件校验模块。
- 图片元数据、上传批次元数据与查询逻辑。
- `/i/{id}` 与 `HEAD /i/{id}`。
- 上传工作台页面。
- 最近上传结果面板。
- Library 图库页面。
- 上传失败的 per-file 反馈。
- 对应测试。

## 4. 实施顺序

1. 创建 `storage` 接口和 `localfs` 实现。
2. 补齐 `images`、`upload_batches`、`upload_batch_items` 迁移，包括 Library 需要的批次展示字段。
3. 实现 filename sanitize 与 stored filename 生成。
4. 实现上传临时文件处理。
5. 实现 MIME、magic bytes 和 executable detection。
6. 实现单文件上传 API。
7. 实现批量上传 API 与 per-file 结果。
8. 实现图片元数据查询、最近上传查询、Library 分组查询。
9. 实现 `/i/{id}` 访问。
10. 实现上传工作台 UI 与独立 Library UI。
11. 做上传、删除临时文件和访问链路验收。

## 5. 后端开发指导

### 5.1 Storage 接口

业务逻辑必须依赖接口，不直接操作最终存储路径：

```go
type Backend interface {
    Save(ctx context.Context, object Object, r io.Reader) (StoredObject, error)
    Open(ctx context.Context, path string) (io.ReadCloser, ObjectInfo, error)
    Delete(ctx context.Context, path string) error
}
```

本阶段只实现 `localfs`。接口设计要保留未来 S3、R2、MinIO 后端扩展空间。

### 5.2 本地存储布局

最终路径按日期分层：

```text
/app/uploads/
  yyyy/
    mm/
      dd/
        sanitized_original_uuid.ext
```

数据库保存：

- 原始文件名。
- 存储文件名。
- 内部存储路径。
- storage backend 名称。
- 对外 URL path，即 `/i/{id}`。

对外 URL 不得暴露 `/app/uploads` 或日期目录。

### 5.3 文件命名

格式：

```text
{sanitized_original_base_name}_{uuid}.{normalized_extension}
```

要求：

- 保留安全的原始 base name。
- 替换或移除危险字符。
- 归一化扩展名。
- 使用 UUID 保证唯一。
- 防止空文件名，空 base name 使用稳定 fallback，例如 `image`。

### 5.4 上传临时文件

上传流程必须先写入临时位置，校验通过后再保存到正式存储。

失败时必须清理临时文件：

- 校验失败。
- 存储失败。
- 数据库写入失败。
- 请求取消。
- panic recovery 后的清理路径。

不要把整个文件读入内存。只读取必要头部用于检测，然后继续流式处理。

### 5.5 文件校验顺序

按以下顺序实现：

1. 限制 HTTP request body 最大值。
2. 解析 multipart stream。
3. 清理原始文件名。
4. 拒绝 path traversal。
5. 读取初始字节进行签名检测。
6. 拒绝 executable signatures。
7. 校验允许的 image MIME type。
8. 应用 SVG policy。
9. 生成 stored filename。
10. 保存文件。

### 5.6 支持格式

第一版建议支持：

- JPEG
- PNG
- GIF
- WebP
- AVIF，如果所选检测库可靠支持

SVG 默认禁用。可以先实现 `svg_disabled` 错误和配置开关，完整 sanitize 可放在 Phase 6 完成，但本阶段必须确保默认不能上传 SVG。

### 5.7 可执行文件拒绝

必须拒绝：

- Windows PE。
- ELF。
- Mach-O。
- Shell shebang。
- Batch 和 PowerShell 脚本。
- Java archive 和 class。
- MSI 或常见 installer 签名。

扩展名只作为附加信号，不能只靠扩展名判断。

### 5.8 数据库写入

单文件上传：

- 文件存储成功后写入 `images`。
- 返回完整上传结果。

批量上传：

- 创建 `upload_batches`。
- 每个文件写入 `upload_batch_items`。
- 成功文件写入 `images`。
- 返回 per-file success/failure。

批量上传不要因为一个文件失败就让整个批次不可用。除非请求结构整体无效，否则应尽量返回逐文件结果。

### 5.9 图片访问

路由：

```text
GET /i/{id}
HEAD /i/{id}
```

本阶段检查顺序可以先实现为：

1. 图片存在且未删除。
2. 当前全局访问模式为 public 时允许访问。
3. 打开 storage path。
4. 返回正确 `Content-Type`、`Content-Length` 和缓存相关头。

代码结构上要预留完整检查链：

```text
blocklist -> image exists -> access mode -> referer -> rate limit -> serve
```

后续阶段只往链路中补规则，不重写 serving handler。

## 6. API 指导

### 6.1 单文件上传

```text
POST /api/v1/upload
```

权限：Upload。

请求：multipart form，字段名建议为 `file`。

成功返回：

```json
{
  "data": {
    "image_id": "uuid",
    "original_filename": "cat photo.jpg",
    "stored_filename": "cat_photo_uuid.jpg",
    "url": "http://localhost:7651/i/uuid",
    "file_size": 12345,
    "mime_type": "image/jpeg",
    "uploaded_at": "2026-06-14T03:30:00Z"
  },
  "request_id": "req_..."
}
```

### 6.2 批量上传

```text
POST /api/v1/upload/batch
```

权限：Upload。

支持：

- 多个文件字段。
- relative path 元数据。
- upload kind 元数据：`single`、`multi`、`folder`。
- folder upload 的 root folder name 元数据。
- 部分成功。
- 每个失败文件返回 stable error code。

文件夹上传时，后端必须保存批次级展示名：

```text
{sanitized_root_folder_name}_{yyyyMMddHHmmss}
```

时间来自批次创建时间，精确到秒。这个展示名用于 Library 分组，不影响图片公开 URL。

### 6.3 图片列表

```text
GET /api/v1/images
GET /api/v1/images/{id}
```

本阶段普通用户只需要查看自己可见图片。管理员跨用户管理可在 Phase 3 完成。

`GET /api/v1/images` 必须支持 `limit`，用于默认上传工作台右侧的最近上传面板。未传 limit 时可保留默认上限，但前端默认页应显式请求较小数量，例如 24。

### 6.4 Library 分组列表

```text
GET /api/v1/library
```

权限：Authenticated + View own images。

返回当前用户可见图片的分组视图：

- 首先按上传时间聚合，支持 `group_scale=day` 和 `group_scale=month`，默认 `day`。
- 时间桶按时间倒序返回。
- 每个时间桶内先返回文件夹上传批次，再返回非文件夹上传图片集合。
- 文件夹上传批次只展示一行摘要，由前端提供展开按钮。
- 文件夹上传批次不按同名文件夹合并。
- 文件夹上传分组展示 `display_name`，格式为 `{文件夹名}_{yyyyMMddHHmmss}`。
- 文件夹上传分组内默认按文件名升序。
- 文件夹上传分组内支持 `created_desc` 和 `filename_asc`。
- 前端可以提供全局文件夹排序控件，覆盖当前页面上所有文件夹组的独立排序，但该选择不写入数据库。
- 非文件夹上传不再按每次上传批次单独显示，而是聚合为时间桶内的散图集合，默认按创建时间倒序。
- 删除图片后，空文件夹批次和空时间桶默认不返回。

## 7. 前端开发指导

### 7.1 上传工作台

必须支持：

- 单文件选择。
- 多文件选择。
- 拖拽上传。
- 文件夹选择。
- 上传进度。
- 失败文件展示。
- 成功文件 URL 展示和复制。

文件夹上传时，前端需要保留 relative path，并随请求提交给后端。

默认登录入口进入上传工作台。页面右侧不展示完整图库，只展示最近上传：

- 本次上传完成后，右侧展示本次成功上传的图片；本次上传多少张就展示多少张。
- 再次上传后，右侧替换为新的本次上传结果，而不是追加成完整图库。
- 用户下次打开页面时，右侧最多展示有限数量的最新图片，建议 24 张。
- 最近上传面板可提供复制链接、打开图片、预览等轻量操作。
- 完整历史浏览、分组和排序进入 Library 页面。

### 7.2 上传结果

结果应按文件展示：

- 原始文件名。
- 状态。
- 生成 URL。
- 文件大小。
- 错误原因。

错误原因使用后端 stable code 映射为 UI 文案，不要直接依赖英文错误字符串。

### 7.3 Library 图库

Library 是独立页面，至少支持：

- 顶部导航入口。
- 按日或月聚合时间桶展示，默认按日。
- 每个时间桶内优先展示文件夹上传，再展示单个上传聚合结果。
- 文件夹上传只显示一行摘要，支持展开查看。
- 文件夹上传不合并同名批次。
- 文件夹上传分组显示 `{文件夹名}_{yyyyMMddHHmmss}`。
- 文件夹上传组内默认按文件名排序。
- 每个文件夹组可独立切换组内排序。
- 页面顶部可提供统一文件夹排序控件，临时覆盖当前页全部文件夹组排序，不持久化。
- 单个上传在时间桶内默认按时间倒序。
- 列表或网格展示。
- 文件名。
- 上传时间。
- 文件大小。
- MIME 类型。
- 图片 URL 复制。
- 打开图片。

搜索、筛选、管理员全局管理可后续扩展。

## 8. 权限要求

上传必须要求登录用户拥有 Upload 权限。

本阶段至少保证：

- `super_admin` 可上传。
- `admin` 可上传。
- `uploader` 可上传。
- `readonly` 不可上传。
- `disabled` 不可通过 session 或 token 上传。

不要只在前端隐藏上传入口。后端必须检查权限。

## 9. 日志与审计

本阶段建议写入：

- 上传成功 audit。
- 上传失败应用日志。
- 删除临时文件失败应用日志。
- 存储失败应用日志。

成功图片访问日志暂不写入 SQLite。是否写 daily access log 留到 Phase 5。

## 10. 测试建议

后端单元测试：

- filename sanitize。
- path traversal 拒绝。
- MIME 检测。
- executable detection。
- SVG 默认拒绝。
- localfs save/open/delete。
- upload batch 部分成功。

接口测试：

- 未登录上传返回 `unauthorized`。
- readonly 上传返回 `forbidden`。
- JPEG/PNG 上传成功。
- 改名为 `.jpg` 的可执行文件被拒绝。
- 不存在图片访问返回 `not_found`。
- `HEAD /i/{id}` 不返回 body。
- Library 按日返回时间桶，时间桶内文件夹批次排在散图前。
- Library 同名文件夹不同批次不合并。
- Library 单个上传聚合为时间桶散图，不再按批次拆组。
- Library 支持按月时间桶返回。
- Library 文件夹分组默认按文件名排序，传入排序覆盖时可按时间倒序。

前端验收：

- 拖拽上传可用。
- 批量上传部分失败时，成功项仍可复制 URL。
- 失败原因可读。
- 图片库刷新后能看到刚上传图片。
- Library 可以在日/月之间切换。
- Library 文件夹行默认折叠，展开后显示图片。
- Library 每个文件夹行可独立切换排序。
- Library 顶部统一排序只影响当前页面状态，刷新后回到默认。

## 11. 完成标准

- 登录用户可上传单图、多图和文件夹。
- 文件校验按设计规则执行。
- 上传文件存储在日期分层目录。
- 数据库记录完整图片元数据。
- 数据库记录上传批次、文件夹上传展示名和 relative path。
- `/i/{id}` 可访问 public 图片。
- 上传结果返回完整 URL。
- 默认上传工作台右侧只展示本次上传成功图片，刷新后最多展示有限数量最新图片。
- Library 独立页面可按日/月时间桶展示，整体按时间倒序。
- Library 时间桶内文件夹上传优先展示，单个上传聚合为散图集合。
- Library 文件夹上传分组名称使用 `{文件夹名}_{yyyyMMddHHmmss}`。
- Library 文件夹组支持展开、独立排序和页面级临时排序覆盖。
- readonly 和 disabled 用户不能上传。
- 临时文件失败路径可清理。
- 相关测试通过或有明确验收记录。

## 12. 本阶段不做

- 用户管理后台。
- API token 管理。
- private mode 完整授权。
- signed URL。
- referer allowlist。
- anonymous rate limit。
- blocklist。
- 完整 SVG sanitize。
- 完整中英文 UI 文案。
