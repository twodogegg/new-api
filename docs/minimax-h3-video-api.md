# MiniMax H3 视频生成接口

MiniMax H3 通过 New API 的统一视频入口调用；调用方不直接请求 MiniMax 的 `/v2/video_generation` 或查询接口。本文只说明 MiniMax H3 的模型配置、参数范围和素材组合约束；Seedance 的规则见 [Seedance 统一视频生成接口](./unified-video-api.md)。

## 接口与鉴权

```text
POST /v1/videos
GET  /v1/videos/{id}
GET  /v1/videos/{id}/content
```

所有请求使用 `Authorization: Bearer <token>` 鉴权。创建任务仅接受 `application/json`。任务状态统一为 `queued`、`processing`、`succeeded` 和 `failed`；成功后从查询响应的 `content.video_url` 获取中转站下载地址。

## 配置渠道

在后台新建渠道时选择 `MiniMax` 类型，模型填写 `MiniMax-H3`，Base URL 填写 H3 服务实际监听的地址，并填写该服务要求的 API Key。模型映射可选；使用映射时，映射后的上游模型必须为 `MiniMax-H3`。

上游 OpenAPI 导出地址不是服务地址。New API 与 H3 服务不在同一台机器时，Base URL 不能使用 `127.0.0.1`，必须填写 New API 服务器可访问的地址。

## 创建任务

请求中的 `model` 使用已配置的公开模型名；该模型解析到上游后必须为 `MiniMax-H3`。

```json
{
  "model": "MiniMax-H3",
  "content": [
    {
      "type": "text",
      "text": "一只橘猫从窗台轻快跳下，镜头跟随，午后自然光。"
    },
    {
      "type": "image_url",
      "role": "first_frame",
      "image_url": {
        "url": "https://media.example.com/cat.png"
      }
    }
  ],
  "duration": 5,
  "ratio": "adaptive",
  "resolution": "2K",
  "watermark": false
}
```

| 字段 | 必填 | MiniMax H3 规则 |
|---|---:|---|
| `model` | 是 | 公开模型名解析后必须为 `MiniMax-H3` |
| `content` | 是 | 至少一个非空 `text`，单个文本最多 7,000 个字符 |
| `duration` | 是 | 整数，4–15 秒 |
| `ratio` | 是 | 可为 `adaptive`、`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`；纯文生不能为 `adaptive` |
| `resolution` | 是 | 仅支持 `2K` |
| `watermark` | 否 | 映射为 H3 上游的 `aigc_watermark` |

不支持 `generate_audio`、`seed`、`guidance_scale`，显式传入会返回 `400 unsupported_parameter`。`callback_url` 也不属于 New API 的公开视频格式，不能传入。

## 素材组合

素材 URL 必须是可从公网下载的 `http`/`https` 地址或 Data URI。也可以先用平台文件接口上传，查询文件后使用返回的 `url`。不要传 `asset://`。

| `type` | `role` | 上限 |
|---|---|---:|
| `image_url` | `first_frame`（或省略 role） | 1 张 |
| `image_url` | `last_frame` | 1 张 |
| `image_url` | `reference_image` | 9 张 |
| `video_url` | `reference_video` | 3 段 |
| `audio_url` | `reference_audio` | 3 段 |

- 必须有文本项。
- 首帧、尾帧模式不能与任何参考素材模式混用。
- 参考音频不能单独使用，必须同时有参考图片或参考视频。
- 纯文生必须使用非 `adaptive` 的比例；首帧或尾帧模式可使用 `adaptive`。
- H3 上游约束：请求体总大小不超过 64 MB。图片格式为 JPG/JPEG/PNG/WEBP/HEIC/HEIF，单文件不超过 30 MB，边长 256–5760 px，长宽比 0.4–2.5。参考视频格式为 MP4/MOV、单段 2–15 秒、总时长不超过 15 秒、单文件不超过 50 MB。参考音频格式为 WAV/MP3、单段 2–15 秒、总时长不超过 15 秒、单文件不超过 15 MB。上游还限制视频的编码、尺寸和帧率。

## 响应示例

创建成功：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "queued"
}
```

生成成功后查询：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "succeeded",
  "content": {
    "video_url": "https://api.darl.cn/v1/videos/task_xxxxxxxxx/content"
  }
}
```

## 来源

- New API MiniMax H3 适配器：`relay/channel/task/hailuo_v2`
- MiniMax H3 上游 OpenAPI：`http://127.0.0.1:4523/export/openapi/3?version=3.0`
