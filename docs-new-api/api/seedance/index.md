# Seedance 视频 API

New API 使用统一的 `content` 多模态格式提供 Seedance 视频生成能力。任务采用异步模式：先创建任务，再使用返回的任务 ID 查询状态，成功后下载视频。

## 接口一览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/v1/videos` | 创建视频生成任务 |
| `GET` | `/v1/videos/{id}` | 查询任务状态与结果 |
| `GET` | `/v1/videos/{id}/content` | 下载生成完成的视频 |
| `GET` | `/api/task/token` | 查询当前 API key 创建的任务 |

## 快速开始

创建一个文生视频任务：

```bash
curl -X POST "https://your-api-domain.example/v1/videos" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "seedance-2.0-mini",
    "content": [
      {
        "type": "text",
        "text": "一只橘猫从窗台轻快跳下，镜头平稳跟随，午后自然光。"
      }
    ],
    "duration": 5,
    "ratio": "16:9",
    "resolution": "720p"
  }'
```

成功时返回：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "queued"
}
```

保存 `id`，后续查询和下载都需要使用该值。

## 查询 API key 的任务日志

使用创建任务时的同一个 API key 调用任务列表接口。接口不需要登录态，只返回当前 key 创建的任务：

```bash
curl "https://your-api-domain.example/api/task/token?status=succeeded&p=1&page_size=20" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

支持 `status`、`platform`、`action`、`task_id`、`start_timestamp` 和 `end_timestamp` 筛选，并返回标准分页结构。

## 创建视频任务

```text
POST /v1/videos
Content-Type: application/json
```

创建接口只接受 JSON，不支持 `multipart/form-data`。

豆包视频模型通过任务插件渠道、已绑定豆包插件的 New API 渠道或对应厂商渠道调用时，仍可使用本文的 `content` 请求格式。豆包插件会保留文本、素材角色、时长、比例、分辨率和显式布尔参数。查询结果统一使用 `queued`、`processing`、`succeeded`、`failed`；成功任务的 `content.video_url` 指向网关下载接口。

### 顶层参数

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | ---: | --- |
| `model` | string | 是 | 模型名称。可通过 `GET /v1/models` 查询当前可用模型 |
| `content` | array | 是 | 文本与媒体素材序列，不能为空，并且至少包含一个非空文本项 |
| `duration` | integer | 是 | 视频时长，单位为秒，必须为正整数；模型范围见下表 |
| `ratio` | string | 是 | 画面比例，例如 `16:9`、`9:16`、`1:1`、`4:3`、`3:4`、`21:9` |
| `resolution` | string | 是 | 输出分辨率，例如 `480p`、`720p`、`1080p` |
| `generate_audio` | boolean | 否 | 是否生成同步音频，取决于模型是否支持 |
| `watermark` | boolean | 否 | 是否添加水印，取决于模型是否支持 |
| `guidance_scale` | number | 否 | 提示词引导强度，取决于模型是否支持 |

未在表中列出的顶层字段会返回 `400 unsupported_parameter`。例如 `prompt`、`seconds`、`size`、`aspect_ratio`、`seed`、`input_reference`、`reference_images`、`reference_videos`、`reference_audios`、`first_frame_url` 和 `last_frame_url` 都不是本接口字段。

::: tip 模型能力
不同模型支持的时长、分辨率、素材类型和可选参数可能不同。如果请求包含模型不支持的显式参数，接口会返回 `400`，不会静默忽略。
:::

### 模型与素材支持

以下列出当前接入方式已明确的限制。模型是否开放以[模型查询](../models)为准；若服务为模型配置了别名，请使用返回的实际 ID。

| 模型 ID | 素材支持 | 已明确的限制 |
| --- | --- | --- |
| `seedance-2.0-mini`、`seedance-2.0-fast` | 文本、参考图片 | 不支持首尾帧、参考视频、参考音频和 `generate_audio`（包括 `false`） |
| `dreamina-seedance-2-0-mini-hc`、`dreamina-seedance-2-0-fast-hc`、`dreamina-seedance-2-0-hc` | 文本、参考图片、参考视频、参考音频 | 时长 `4`–`15` 秒；最多 9 张图片、3 段视频、3 段音频；不支持首尾帧和 `guidance_scale` |

其他 Seedance 模型的能力不能由上述名称推断。未列出精确时长或分辨率枚举的模型，本文不承诺所有正整数时长或所有分辨率都可用。

### content 元素

`content` 按数组顺序组织提示词和素材。支持四种元素：

| `type` | 内容字段 | 可用 `role` | 用途 |
| --- | --- | --- | --- |
| `text` | `text` | 不填写 | 提示词；至少需要一个非空文本项 |
| `image_url` | `image_url.url` | `reference_image`、`first_frame`、`last_frame` | 参考图、首帧或尾帧 |
| `video_url` | `video_url.url` | `reference_video` | 参考视频 |
| `audio_url` | `audio_url.url` | `reference_audio` | 参考音频 |

文本元素只能包含 `type` 和 `text`：

```json
{
  "type": "text",
  "text": "让 @image1 中的人物自然转身，镜头缓慢推进。"
}
```

媒体元素只能包含 `type`、对应的 URL 对象和可选的 `role`：

```json
{
  "type": "image_url",
  "role": "reference_image",
  "image_url": {
    "url": "https://media.example.com/person.png"
  }
}
```

媒体 URL 必须是可直接访问的 `http`、`https` 地址或有效的 Data URI。不能传入 `asset://`、文件 ID 或只有本机才能访问的路径。大文件可先通过[素材文件 API](./files)上传，再使用查询响应中的 `url`。

素材按类型和出现顺序编号，可以在提示词中使用 `@image1`、`@image2`、`@video1`、`@audio1` 引用。

### content 校验规则

- `content` 必须是非空数组，并至少包含一个非空 `text` 元素。
- 每个元素必须是对象，并包含合法的 `type`。
- `text` 元素不能携带 `role` 或媒体字段。
- `image_url`、`video_url`、`audio_url` 必须携带与类型一致的 URL 字段。
- 媒体 URL 对象中只能包含 `url`。
- `role` 必须与媒体类型匹配。
- 素材数量限制按模型区分，见上方模型表。
- 视频或音频参考可能要求同时提供至少一张参考图片。
- 首帧、尾帧以及多素材组合是否可用，由具体模型决定。

## 请求示例

### 文生视频

```json
{
  "model": "seedance-2.0-mini",
  "content": [
    {
      "type": "text",
      "text": "雨后的城市街道，霓虹灯映在积水中，镜头缓慢向前移动。"
    }
  ],
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

### 单图生成视频

```json
{
  "model": "seedance-2.0-mini",
  "content": [
    {
      "type": "text",
      "text": "让 @image1 中的人物自然回头，头发被微风轻轻吹动，镜头保持稳定。"
    },
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": {
        "url": "https://media.example.com/person.png"
      }
    }
  ],
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "watermark": false
}
```

### 首尾帧生成视频

以下为支持首尾帧模型的请求结构，`<SEEDANCE_MODEL>` 需要替换为已确认支持此能力的模型 ID。上方模型表中的模型均不支持此模式。尾帧不能脱离首帧单独使用。

```json
{
  "model": "<SEEDANCE_MODEL>",
  "content": [
    {
      "type": "text",
      "text": "从清晨平滑过渡到黄昏，保持建筑结构和镜头位置一致。"
    },
    {
      "type": "image_url",
      "role": "first_frame",
      "image_url": {
        "url": "https://media.example.com/first-frame.png"
      }
    },
    {
      "type": "image_url",
      "role": "last_frame",
      "image_url": {
        "url": "https://media.example.com/last-frame.png"
      }
    }
  ],
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

### 多素材参考

以下使用支持多素材的模型，请先确认当前密钥可访问该模型，并替换所有素材 URL：

```json
{
  "model": "dreamina-seedance-2-0-hc",
  "content": [
    {
      "type": "text",
      "text": "使用 @image1 的人物和 @image2 的场景，参考 @video1 的动作节奏，并配合 @audio1。"
    },
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": { "url": "https://media.example.com/character.png" }
    },
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": { "url": "https://media.example.com/location.png" }
    },
    {
      "type": "video_url",
      "role": "reference_video",
      "video_url": { "url": "https://media.example.com/motion.mp4" }
    },
    {
      "type": "audio_url",
      "role": "reference_audio",
      "audio_url": { "url": "https://media.example.com/music.mp3" }
    }
  ],
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "generate_audio": true
}
```

## 查询任务

```text
GET /v1/videos/{id}
```

```bash
curl "https://your-api-domain.example/v1/videos/task_xxxxxxxxx" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

任务状态只有以下四种：

| 状态 | 说明 |
| --- | --- |
| `queued` | 已进入队列，等待处理 |
| `processing` | 正在生成 |
| `succeeded` | 生成成功，可读取 `content.video_url` |
| `failed` | 生成失败，可读取 `error` |

处理中：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "processing"
}
```

生成成功：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "succeeded",
  "content": {
    "video_url": "https://your-api-domain.example/v1/videos/task_xxxxxxxxx/content"
  }
}
```

生成失败：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "failed",
  "error": {
    "code": "generation_failed",
    "message": "Video generation failed"
  }
}
```

状态变为 `succeeded` 或 `failed` 表示任务已结束。

## 下载视频

```text
GET /v1/videos/{id}/content
```

只有任务状态为 `succeeded` 时才能下载。使用 `content.video_url`，或直接请求下载接口：

```bash
curl -L "https://your-api-domain.example/v1/videos/task_xxxxxxxxx/content" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  --output result.mp4
```

响应的视频 MIME 类型和文件大小由生成结果决定。

## 错误处理

创建和查询任务失败时，响应通常为以下格式；鉴权阶段的错误结构另见[错误说明](../errors)：

```json
{
  "code": "invalid_content",
  "message": "content must contain a non-empty text item",
  "data": null
}
```

常见错误：

| HTTP 状态码 | 错误代码 | 说明 |
| ---: | --- | --- |
| `400` | `missing_model` | 缺少 `model` |
| `400` | `missing_content` | 缺少 `content` |
| `400` | `missing_duration` | 缺少 `duration` |
| `400` | `missing_ratio` | 缺少 `ratio` |
| `400` | `missing_resolution` | 缺少 `resolution` |
| `400` | `invalid_duration` | 时长不是正整数或不在模型允许范围内 |
| `400` | `invalid_content` | `content` 类型、字段、角色或素材组合无效 |
| `400` | `unsupported_parameter` | 请求包含不支持的字段或模型不支持的显式参数 |
| `401` | — | API Key 缺失或无效 |
| `415` | `unsupported_media_type` | 创建任务未使用 `application/json` |
| `429` | — | 请求频率过高或当前服务繁忙 |
| `500`、`502` | — | 服务暂时不可用 |

下载接口的错误采用以下结构：

```json
{
  "error": {
    "message": "Task is not completed yet, current status: processing",
    "type": "invalid_request_error"
  }
}
```

## 完整调用流程

1. 调用 `GET /v1/models` 确认可用的 Seedance 模型名。
2. 准备提示词；如需媒体素材，确保 URL 可公开访问，或先通过[素材文件 API](./files)上传。
3. 调用 `POST /v1/videos` 创建任务并保存返回的 `id`。
4. 定期调用 `GET /v1/videos/{id}` 查询状态。
5. 状态变为 `succeeded` 后，从 `content.video_url` 下载视频。
6. 状态变为 `failed` 时停止轮询，并记录 `error.code` 和 `error.message`。
