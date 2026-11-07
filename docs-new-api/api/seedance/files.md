# Seedance 素材文件 API

素材文件 API 用于上传视频生成所需的图片、视频或音频。上传成功后会获得 `file_*` ID；查询该文件可取得生成接口能够访问的 `url`。

创建和查询视频任务请参阅 [Seedance 视频 API](./)。

## 接口一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/v1/files` | 上传素材文件 |
| `GET` | `/v1/files/{file_id}` | 查询素材信息和访问 URL |
| `GET` | `/v1/files/{file_id}/content` | 通过 `307` 重定向下载素材 |
| `POST` | `/api/v3/files/uploads` | 兼容格式上传 |
| `GET` | `/api/v3/files/{file_id}` | 兼容格式查询 |

文件查询和下载接口按 API Key 所属用户校验权限。查询返回的 `url` 可能公开可访问，或携带临时签名；持有该 URL 的人可能直接访问素材，请勿公开分享私有素材地址。

关闭 COS 时，新上传的素材保存在服务器本地，默认目录为进程工作目录下的 `uploads`；可使用环境变量 `LOCAL_UPLOAD_DIR` 指定目录。Docker 部署应将该目录挂载到持久化存储。查询返回的本地素材 URL 使用系统设置中的服务器地址，需确保该地址能被视频生成服务访问。本地素材 URL 包含随机访问令牌，长期有效；本地文件不会自动清理，请自行管理磁盘空间。已有 COS 素材仍需启用并正确配置 COS 才能读取。

## 上传素材

```text
POST /v1/files
Content-Type: multipart/form-data
```

### 表单字段

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | ---: | --- |
| `file` | file | 是 | 图片、视频或音频，最大 100 MiB |
| `purpose` | string | 否 | 文件用途，默认 `vision`，最长 64 个字符 |

服务端会根据文件内容识别类型，不仅依赖扩展名。支持图片、视频、音频和 OGG 媒体内容；空文件、无法识别的文件或超过大小限制的文件会被拒绝。

```bash
curl -X POST "https://your-api-domain.example/v1/files" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -F "file=@./person.png" \
  -F "purpose=vision"
```

上传成功：

```json
{
  "id": "file_a1b2c3d4",
  "object": "file",
  "filename": "person.png",
  "purpose": "vision",
  "bytes": 248102,
  "created_at": 1781180000
}
```

| 响应字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 文件 ID，后续查询时使用 |
| `object` | string | 固定为 `file` |
| `filename` | string | 文件名 |
| `purpose` | string | 文件用途 |
| `bytes` | integer | 文件字节数 |
| `created_at` | integer | Unix 秒级时间戳 |

## 查询素材

```text
GET /v1/files/{file_id}
```

```bash
curl "https://your-api-domain.example/v1/files/file_a1b2c3d4" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

查询成功：

```json
{
  "id": "file_a1b2c3d4",
  "object": "file",
  "filename": "person.png",
  "purpose": "vision",
  "bytes": 248102,
  "created_at": 1781180000,
  "url": "https://media.example.com/media/uploads/2026/08/file_a1b2c3d4.png"
}
```

`url` 可能是公共地址，也可能是有有效期的临时地址。临时地址失效后，可通过本查询接口重新获取；使用新地址前应确认文件仍然可访问。接口当前不返回统一的到期时间字段。

::: warning
不要把 `file_id` 直接写入视频请求的 `image_url.url`、`video_url.url` 或 `audio_url.url`。应先查询文件，再使用响应中的 `url`。
:::

在视频请求中使用查询结果：

```json
{
  "type": "image_url",
  "role": "reference_image",
  "image_url": {
    "url": "https://media.example.com/media/uploads/2026/08/file_a1b2c3d4.png"
  }
}
```

## 下载素材

```text
GET /v1/files/{file_id}/content
```

接口验证文件归属后返回 `307 Temporary Redirect`，重定向到文件的可下载地址。客户端需要允许跟随重定向：

```bash
curl -L "https://your-api-domain.example/v1/files/file_a1b2c3d4/content" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  --output person.png
```

## 兼容接口

兼容上传接口只接受 `file` 字段：

```bash
curl -X POST "https://your-api-domain.example/api/v3/files/uploads" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -F "file=@./person.png"
```

兼容上传响应不包含 `purpose` 和 `url`：

```json
{
  "id": "file_a1b2c3d4",
  "object": "file",
  "filename": "person.png",
  "bytes": 248102,
  "created_at": 1781180000
}
```

上传完成后查询文件，取得访问地址：

```bash
curl 'https://your-api-domain.example/api/v3/files/file_a1b2c3d4' \
  -H 'Authorization: Bearer YOUR_API_KEY'
```

兼容查询响应包含 `url`，不包含 `purpose`：

```json
{
  "id": "file_a1b2c3d4",
  "object": "file",
  "filename": "person.png",
  "bytes": 248102,
  "created_at": 1781180000,
  "url": "https://media.example.com/media/uploads/2026/08/file_a1b2c3d4.png"
}
```

查询路径：

```text
GET /api/v3/files/{file_id}
```

## 错误处理

错误响应格式：

```json
{
  "error": {
    "message": "文件不能超过 100 MiB",
    "type": "invalid_request_error",
    "param": "file"
  }
}
```

| HTTP 状态码 | 说明 |
| ---: | --- |
| `400` | 缺少文件、文件为空、类型不支持或 `purpose` 无效 |
| `401` | API Key 缺失或无效 |
| `404` | 文件不存在，或文件不属于当前用户 |
| `413` | 文件超过 100 MiB |
| `502` | 上传失败或无法生成文件访问地址 |
| `503` | 文件存储服务未配置或暂时不可用 |

## 推荐调用流程

1. 调用 `POST /v1/files` 上传素材并保存 `id`。
2. 调用 `GET /v1/files/{file_id}` 获取 `url`。
3. 将 `url` 放入视频请求对应的媒体元素中。
4. 在提示词中使用 `@image1`、`@video1` 或 `@audio1` 引用素材。
5. 创建视频任务并保存任务 ID。
