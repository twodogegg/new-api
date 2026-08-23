# 统一视频生成接口

New API 对外提供稳定的视频任务协议，并通过渠道适配器转换不同上游的请求字段、任务状态和结果地址。

## 接口

```text
POST /v1/videos
GET  /v1/videos/{id}
GET  /v1/videos/{id}/content
```

所有接口使用 `Authorization: Bearer <token>` 鉴权。创建任务推荐使用 `application/json`。

## 素材文件

平台提供 COS 托管的素材文件服务。上传成功会生成平台自己的 `file_*` ID；该 ID 只用于查询和下载，不会直接透传给视频上游。先查询文件获得可从公网访问的 `url`，再把该 URL 放进 `reference_images`、`reference_videos`、`reference_audios` 或 `content[].*_url.url`。

```text
POST /v1/files
GET  /v1/files/{file_id}
GET  /v1/files/{file_id}/content

POST /api/v3/files/uploads       # NoToken 兼容
GET  /api/v3/files/{file_id}     # NoToken 兼容
```

上传使用 `multipart/form-data`，必填字段为 `file`；`/v1/files` 可选字段 `purpose`，省略时为 `vision`，最长 64 个字符。单个文件最大 100 MiB，服务端根据内容识别并只接受图片、视频或音频（包括 MIME 为 `application/ogg` 的 Ogg 音频）。文件记录按 API Token 所属用户隔离，不能用其他用户的 `file_id` 查询或下载。

`GET /v1/files/{file_id}` 和 NoToken 兼容查询都会返回 `url`。配置腾讯云 COS 的公开访问基础 URL 时，`url` 是该公共地址；未配置时，服务会返回按 COS 预签名有效期生成的临时地址。预签名有效期默认 24 小时，必须覆盖上游的排队和生成时间。`GET /v1/files/{file_id}/content` 会以 `307` 重定向到同一个可下载地址。

标准上传示例：

```bash
curl -X POST "https://api.darl.cn/v1/files" \
  -H "Authorization: Bearer $DARL_API_KEY" \
  -F "file=@./person.png" \
  -F "purpose=vision"
```

上传响应：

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

查询后使用返回的 URL：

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

NoToken 兼容上传只需传递 `file`，上传和查询响应均不包含 `purpose`；兼容查询响应包含 `id`、`object`、`filename`、`bytes`、`created_at` 和 `url`。原有上游要求的 `asset://<asset ID>` 仍是上游专属能力，平台文件服务不会替代其审核流程。

## 创建任务

```json
{
  "model": "seedance-2.0-720p",
  "prompt": "让人物按照参考视频的动作自然转身",
  "duration": 5,
  "aspect_ratio": "16:9",
  "resolution": "720p",
  "reference_images": [
    "https://example.com/person.png"
  ],
  "reference_videos": [
    "https://example.com/action.mp4"
  ],
  "reference_audios": [
    "https://example.com/music.mp3"
  ],
  "generate_audio": true,
  "seed": -1
}
```

统一字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `model` | string | 对外公开模型名，可通过渠道模型映射转换为上游模型名 |
| `prompt` | string | 提示词 |
| `duration` | integer | 时长，单位为秒；具体范围由模型校验 |
| `aspect_ratio` | string | 比例，如 `16:9`、`9:16`、`1:1` |
| `resolution` | string | 分辨率，如 `480p`、`720p`、`1080p` |
| `first_frame_url` | string | 首帧图片 URL |
| `last_frame_url` | string | 尾帧图片 URL |
| `reference_images` | string[] | 参考图片 URL |
| `reference_videos` | string[] | 参考视频 URL |
| `reference_audios` | string[] | 参考音频 URL |
| `generate_audio` | boolean | 是否生成同步音频 |
| `watermark` | boolean | 是否添加水印 |
| `seed` | integer | 随机种子 |

`seconds`、`ratio`、`size`、`input_reference` 和 `content[]` 继续作为兼容输入，但新接入方应使用统一字段。传入 `content[]` 时，它会作为完整的多模态素材序列，素材字段不要再在顶层重复传入。不支持某个显式参数的上游必须返回 `400 unsupported_parameter`，不会静默丢弃参数。

## 任务响应

创建成功返回中转站生成的公开任务 ID，不暴露上游任务 ID：

```json
{
  "id": "task_xxxxxxxxx",
  "object": "video",
  "model": "seedance-2.0-720p",
  "status": "queued",
  "progress": 0,
  "created_at": 1781180000,
  "duration": 5,
  "aspect_ratio": "16:9",
  "resolution": "720p"
}
```

状态统一为：

```text
queued -> in_progress -> completed
                      -> failed
```

成功后查询结果包含中转站下载地址：

```json
{
  "id": "task_xxxxxxxxx",
  "object": "video",
  "model": "seedance-2.0-720p",
  "status": "completed",
  "progress": 100,
  "video_url": "https://new-api.example.com/v1/videos/task_xxxxxxxxx/content"
}
```

## 渠道转换

| 统一语义 | NoToken 格式 | MAI Token 格式 |
|---|---|---|
| 创建路径 | `/api/v3/contents/generations/tasks` | `/v1/videos` |
| 时长 | `duration` 整数 | `seconds` 字符串 |
| 比例 | `ratio` | `ratio` |
| 多模态参考 | `content[]`，仅文本和图片 | 顶层 `prompt` + `content[]` |
| 处理中 | `processing` | `in_progress` |
| 成功 | `succeeded` | `completed` |
| 上游结果 | `content.video_url` | 顶层 `video_url` 或 `/content` |

火山 / NoToken 旧调用方放在 `metadata` 中的 `content`、`duration`、`seconds`、`resolution`、`size`、`ratio`、`aspect_ratio`、`generate_audio`、`watermark` 和 `seed` 会先转换为统一字段，再进入同一套校验、计费和上游请求转换。`frames`、`tools`、`service_tier`、`draft` 和 `priority` 无法安全映射到统一计费语义，因此会返回 `400 invalid_metadata`，不会直接透传。

公开模型名与上游模型名通过渠道模型映射配置。例如：

```text
seedance-2.0-720p -> sd-2.0-720p
```

MAI Token 渠道类型的默认地址为 `https://api.mai-token.com`，支持以下上游模型：

```text
sd-2.0-1080p
sd-2.0-720p
sd-2.0-480p
sd-fast-720p
sd-fast-480p
sd-mini-720p
sd-mini-480p
```

MAI Token 限制为最多 9 张图片、3 段视频、3 段音频；视频或音频参考必须同时包含至少一张图片。MAI Token 不支持 `watermark`，显式传入时返回参数错误。

NoToken 渠道类型的默认地址为 `https://notoken.pro`，支持以下上游模型：

```text
seedance-2.0-mini
seedance-2.0-fast
```

NoToken 会把统一请求转换为其 `/api/v3/contents/generations/tasks` 协议，并透传 `duration`、`ratio`、`resolution`、`seed` 和 `watermark`。NoToken 的 `content` 只支持 `text` 与 `image_url`；参考图片应使用平台文件查询接口返回的公网 `url`，不使用平台 `file_*` ID。

VP 渠道类型的默认地址为 `https://vp.735678.xyz`，当前支持以下模型：

```text
dreamina-seedance-2-0-mini-hc
dreamina-seedance-2-0-fast-hc
dreamina-seedance-2-0-hc
```

VP 要求参考素材先进入其素材库。调用方仍只提交统一字段及平台文件查询接口返回的公网 URL；New API 会在内部下载、上传、登记并等待素材可用，再使用 `asset://<素材编号>` 调用 VP。素材编号与 VP 接口不会暴露给调用方。三个模型支持 4–15 秒、最多 9 张图片、3 个视频和 3 个音频参考。
