# Seedance 统一视频生成接口

New API 对外使用火山式 `content` 多模态请求格式接入 Seedance。不同 Seedance 渠道在内部完成字段、任务状态和结果地址的转换，不向调用方暴露其他上游协议。

## 接口

```text
POST /v1/videos
GET  /v1/videos/{id}
GET  /v1/videos/{id}/content
```

所有接口使用 `Authorization: Bearer <token>` 鉴权。创建任务只接受 `application/json`；不支持 `multipart/form-data`。

当前接入 NoToken、MAI Token、VP 三种 Seedance 上游以及 MiniMax H3；其他渠道不会使用本接口。MiniMax H3 的模型专用限制见 [MiniMax H3 视频生成接口](./minimax-h3-video-api.md)。

## 素材文件

平台提供 COS 托管的素材文件服务。上传成功会生成平台自己的 `file_*` ID；该 ID 只用于查询和下载，不会直接透传给视频上游。先查询文件获得可从公网访问的 `url`，再放入 `content[].image_url.url`、`content[].video_url.url` 或 `content[].audio_url.url`。

```text
POST /v1/files
GET  /v1/files/{file_id}
GET  /v1/files/{file_id}/content

POST /api/v3/files/uploads       # NoToken 路径兼容
GET  /api/v3/files/{file_id}     # NoToken 路径兼容
```

上传使用 `multipart/form-data`，必填字段为 `file`；`/v1/files` 可选字段 `purpose`，省略时为 `vision`，最长 64 个字符。单个文件最大 100 MiB，服务端根据内容识别并只接受图片、视频或音频。文件记录按 API Token 所属用户隔离，不能用其他用户的 `file_id` 查询或下载。

`GET /v1/files/{file_id}` 和 NoToken 兼容查询都会返回 `url`。配置腾讯云 COS 的公开访问基础 URL 时，`url` 是该公共地址；未配置时，服务会返回按 COS 预签名有效期生成的临时地址。预签名有效期必须覆盖上游的排队和生成时间。`GET /v1/files/{file_id}/content` 会以 `307` 重定向到同一个可下载地址。

标准上传示例：

```bash
curl -X POST "http://192.168.0.8:3000/v1/files" \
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

NoToken 兼容上传只需传递 `file`，上传和查询响应均不包含 `purpose`。上游所要求的 `asset://<素材编号>` 仍是上游内部能力；平台会在需要时自行处理，不会暴露给调用方。

## 创建任务

```json
{
  "model": "seedance-2.0-mini",
  "content": [
    {
      "type": "text",
      "text": "让 @image1 中的人物自然转身，背景有微风，镜头稳定。"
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

顶层字段：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `model` | string | 是 | 对外公开模型名，可通过渠道模型映射转换为上游模型名 |
| `content` | array | 是 | 文本与参考素材的完整序列，至少包含一项 `text` |
| `duration` | integer | 是 | 视频时长，单位为秒；具体范围由模型校验 |
| `ratio` | string | 是 | 画面比例，例如 `16:9`、`9:16`、`1:1` |
| `resolution` | string | 条件必填 | 输出分辨率，例如 `480p`、`720p`、`1080p`；MiniMax H3 可省略，默认 `384P` |
| `generate_audio` | boolean | 否 | 是否生成同步音频 |
| `watermark` | boolean | 否 | 是否添加水印；不支持该参数的渠道返回 `400 unsupported_parameter` |
| `guidance_scale` | number | 否 | 提示词引导强度；当前仅 NoToken 渠道支持 |
| `num_inference_steps` | integer | 否 | 仅 MiniMax H3 支持，范围 `1`–`100` |
| `turbo` | boolean | 否 | 仅 MiniMax H3 支持；启用时固定为 4 步，文生、首尾帧和参考生视频均可使用 |
| `lora_preset` | string | 否 | 仅 MiniMax H3 支持，选择 LoRA 预设 |
| `lora_strength` | number | 否 | 仅 MiniMax H3 支持，范围 `0`–`2` |
| `sampling` | object | 否 | 仅 MiniMax H3 支持，兼容原生 `num_inference_steps`、`turbo`、`momo_face`、`momo_face_strength` |

除上表外，`POST /v1/videos` 不接受其他顶层字段，会返回 `400 unsupported_parameter`。MiniMax H3 的专用字段发送到其他渠道仍会被拒绝。例如：`prompt`、`seconds`、`size`、`aspect_ratio`、`input_reference`、`seed`、`reference_images`、`reference_videos`、`reference_audios`、`first_frame_url` 和 `last_frame_url`。

### content 元素

| `type` | 必填字段 | `role` |
|---|---|---|
| `text` | `text` | 不填写 |
| `image_url` | `image_url.url` | `reference_image`、`first_frame`、`last_frame` |
| `video_url` | `video_url.url` | `reference_video` |
| `audio_url` | `audio_url.url` | `reference_audio` |

素材 URL 必须是能从公网直接下载的 `http`/`https` 地址，也可以使用 Data URI。大素材建议先通过文件接口上传再引用 `url`。不接受客户端传入 `asset://`，平台会在内部完成上游素材登记和审核。素材按出现顺序编号：第一个图片、视频、音频分别可在文本中用 `@image1`、`@video1`、`@audio1` 引用。

一个渠道无法映射的显式参数或素材角色会返回 `400 unsupported_parameter`，不会静默丢弃。例如 VP 当前不支持 `first_frame`、`last_frame` 和 `guidance_scale`。

## 任务响应

创建成功返回中转站生成的公开任务 ID 和排队状态，不暴露上游任务 ID：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "queued"
}
```

状态统一为：

```text
queued -> processing -> succeeded
                     -> failed
```

成功后查询结果包含中转站下载地址：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "succeeded",
  "content": {
    "video_url": "http://192.168.0.8:3000/v1/videos/task_xxxxxxxxx/content"
  }
}
```

## 渠道转换

| 渠道 | 对外格式 | 内部处理 |
|---|---|---|
| NoToken | 本文格式 | 原样使用 `content`、`duration`、`ratio`、`resolution` 等字段；当前仅支持文本和图片素材，不支持 `generate_audio` |
| MAI Token | 本文格式 | 从 `content` 的文本项生成其内部 `prompt`，将 `duration` 转为其 `seconds` |
| VP | 本文格式 | 下载并登记素材，内部使用 `asset://<素材编号>` 后创建任务 |
| MiniMax H3 | 本文格式 | 转换为本地 H3 的 V2 创建、查询、取消与下载接口；H3 专用参数与限制见独立文档 |

各渠道支持的模型与素材上限由渠道适配器校验。MAI Token 和 VP 最多支持 9 张图片、3 段视频、3 段音频；MAI Token 的视频或音频参考需要至少一张图片。
