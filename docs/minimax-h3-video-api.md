# MiniMax H3 视频生成接口

MiniMax H3 通过 New API 的统一视频入口调用；调用方不直接请求 H3 本地服务的原生 V2 接口。Darl 正式环境基础地址为 `https://api.darl.cn`。本文只说明 MiniMax H3 的模型配置、参数范围和素材组合约束；Seedance 的规则见 [Seedance 统一视频生成接口](./unified-video-api.md)。

## 接口与鉴权

```text
POST /v1/videos
GET  /v1/videos/{id}
DELETE /v1/videos/{id}
GET  /v1/videos/{id}/content
POST /v1/videos/{id}/second-sampling
```

二采会沿用原任务的模型、渠道和首遍 latent，请求体不需要 `model`。`target_resolution`、`dit_steps`、`scale` 和 `redraw` 都可以省略，省略时使用下表默认值。

```json
{
  "target_resolution": "768P",
  "dit_steps": 4,
  "scale": 2.0,
  "redraw": "保真"
}
```

所有请求使用 `Authorization: Bearer <token>` 鉴权。创建任务仅接受 `application/json`。任务状态统一为 `queued`、`processing`、`succeeded` 和 `failed`；成功后从查询响应的 `content.video_url` 获取中转站下载地址。

New API 在 H3 渠道内会转换为本地服务的原生接口：

| New API 对外接口 | H3 本地服务内部接口 |
|---|---|
| `POST /v1/videos` | `POST /v2/video_generation` |
| `GET /v1/videos/{id}` | `GET /v2/query/video_generation/{task_id}` |
| `DELETE /v1/videos/{id}` | `DELETE /v2/video_generation/{task_id}` |
| `GET /v1/videos/{id}/content` | `GET /v1/videos/{task_id}/content`，携带 H3 Bearer 鉴权 |
| `POST /v1/videos/{id}/second-sampling` | `POST /v2/video_generation/{task_id}/second-sampling`，复用首遍 latent |

`{id}` 始终是 New API 公开任务 ID；`{task_id}` 是内部保存的 H3 上游任务 ID，不会返回给调用方。

## 配置渠道

在后台新建渠道时选择 `MiniMax` 类型，模型填写 `MiniMax-H3`、`h3-goldfish` 或 `h3-singularity`，Base URL 填写 H3 服务实际监听的地址（例如 `http://<H3_HOST>:8000`），并填写该服务要求的 API Key。模型映射可选；使用映射时，映射后的上游模型也必须是这三个 H3 模型名之一。

上游 OpenAPI 导出地址不是服务地址。New API 与 H3 服务不在同一台机器时，Base URL 不能使用 `127.0.0.1`，必须填写 New API 服务器可访问的地址。

## 创建任务

请求中的 `model` 使用已配置的公开模型名；该模型解析到上游后必须为 `MiniMax-H3`、`h3-goldfish` 或 `h3-singularity`。

模型能力：`MiniMax-H3`（默认）使用官方量化原版底模、FirstBlockCache 加速和 Sage Attention；`h3-goldfish`（金鱼模型）使用融合文生视频与参数生视频的混合底模、Sage Attention、MysticXXX/去油腻感 LoRA 和固定 8 步加速，客户端传入的任何步数都会被忽略并强制为 `8`；`h3-singularity`（奇异模型）使用 `WarmBloodAban/Minimax-h3_Singularity` 微调融合底模，支持 Ref2VA / I2V / T2V / V2V，并使用强度 `0.7` 的 Motion Repair LoRA 改善动作连贯性、远景脸、动态、运镜和清晰度。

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
  "resolution": "480P",
  "num_inference_steps": 4,
  "turbo": true,
  "lora_preset": "momo_face",
  "lora_strength": 0.8,
  "watermark": false
}
```

| 字段 | 必填 | MiniMax H3 规则 |
|---|---:|---|
| `model` | 是 | 公开模型名解析后必须为 `MiniMax-H3`、`h3-goldfish` 或 `h3-singularity` |
| `content` | 是 | 至少一个非空 `text`，单个文本最多 7,000 个字符 |
| `duration` | 是 | 整数，4–15 秒 |
| `ratio` | 是 | 可为 `adaptive`、`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`；纯文生不能为 `adaptive`；首帧/尾帧模式必须为 `adaptive` |
| `resolution` | 否 | `384P`、`480P` 或 `768P`；省略时为 `384P` |
| `num_inference_steps` | 否 | 仅 H3 支持，整数 `1`–`50`，会原样转为本地 H3 参数；`h3-goldfish` 始终强制为 `8`，忽略客户端传值 |
| `turbo` | 否 | 仅 H3 支持，文生、首尾帧和参考生视频均可使用；设为 `true` 时步数必须为 `4`，未传步数时 New API 会自动传 `4` |
| `lora_preset` | 否 | 仅 H3 支持。可选 `none`、`momo_face`、`aftermidnight`、`hearmeman_hmcumshot`；省略或 `none` 表示不加载 LoRA |
| `lora_strength` | 否 | 仅 H3 支持，范围 `0`–`2`。省略时使用对应 LoRA 的默认强度；当前 `momo_face` 默认值为 `0.8` |
| `watermark` | 否 | 仅接受 `false`，会转换为 H3 上游 `aigc_watermark: false`；传 `true` 返回 `400 unsupported_parameter` |

兼容 H3 原生客户端的 `sampling` 对象：`num_inference_steps`、`turbo`、`momo_face` 和 `momo_face_strength` 分别等价于顶层的 `num_inference_steps`、`turbo`、`lora_preset: "momo_face"` 和 `lora_strength`。同一参数同时在顶层和 `sampling` 中提供且值不同会返回 `400 invalid_sampling`。

不支持 `generate_audio`、`seed`、`guidance_scale`、`negative_prompt`、`cfg_scale`，显式传入会返回 `400 unsupported_parameter`。`callback_url` 也不属于 New API 的公开视频格式，不能传入。

### 人物 LoRA

使用 `momo_face` 时，LoRA 文件必须已经放在 H3 服务的 ComfyUI LoRA 目录中，并且文件名为 `momo_h3_face.safetensors`。建议先从 `0.5`、`0.7`、`0.8`、`1.0` 逐级测试；提示词中同时加入触发词 `sylvface01`。LoRA 参数只对 MiniMax-H3 渠道生效，其他统一视频渠道会返回 `unsupported_parameter`。

## 素材组合

素材 URL 必须是可从公网下载的 `http`/`https` 地址或 Data URI。也可以先用平台文件接口上传，查询文件后使用返回的 `url`。不要传 `asset://` 或 H3 原生 `mm_file://`：后者只能由同一 H3 服务的原生 `/v1/files` 上传接口创建，不是 New API 的公开视频协议。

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
- 纯文生必须使用非 `adaptive` 的比例；首帧或尾帧模式必须使用 `adaptive`。
- 每段参考视频或音频为 2–15 秒；同类型素材总时长不超过 15 秒。参考音频不能单独使用。
- H3 原生服务也支持 `mm_file://{file_id}`、公网 HTTP(S) URL 和 Data URI。New API 统一入口只接受公网 URL 或 Data URI；平台文件接口返回的 `url` 就是可复用的公网素材地址。

## H3 本地服务差异

本渠道按 H3 本地 V2 规则执行：输出固定为 MP4、24 FPS、32 kHz 立体声音频；不支持 `callback_url` 或 `aigc_watermark: true`。Turbo 固定使用 4 步，并支持文生、首尾帧和参考生视频。可使用创建任务时的同一个 API key 调用 `GET /api/task/token` 分页查询该 key 创建的任务。

## 二次采样

```text
POST /v1/videos/{id}/second-sampling
```

`id` 是首遍生成返回的 New API 公开任务 ID。二采固定复用原任务的模型、渠道和 latent，创建一个新的公开任务 ID。请求体使用下列四个字段；`model` 不是必需字段，也不会转发给 H3 上游。

| 字段 | 必填 | 规则 |
|---|---:|---|
| `target_resolution` | 否 | `480P`、`768P`、`1080P` 或 `2K`，默认 `768P` |
| `dit_steps` | 否 | 整数 `1`–`8`，默认 `4` |
| `scale` | 否 | 数值 `1`–`4`，默认 `2` |
| `redraw` | 否 | 重绘策略字符串，默认 `保真` |

成功响应与首次创建任务一致：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "queued"
}
```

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

## 取消或删除任务

```text
DELETE /v1/videos/{id}
```

`id` 是创建任务时返回的 New API 公开任务 ID，不是 MiniMax 上游任务 ID。此接口当前仅支持 MiniMax H3：

- 上游仍为 `queued` 或运行中时，H3 会取消生成，返回 `action: "cancel"` 与 `status: "cancelled"`；本地任务会变为 `failed`，并按原任务的预扣费逻辑退款。
- 上游已经是 `succeeded`、`failed` 或 `expired` 时，删除上游任务记录，返回 `action: "delete"`；New API 保留本地任务和用量记录，方便继续查询历史与审计。
- 上游已取消或当前状态不允许操作时，返回 H3 上游的错误响应。
- 本地任务在请求期间被其他轮询或操作改变状态时，返回 `409 task_state_changed`；请重新查询任务后再决定是否重试。

成功取消示例：

```json
{
  "id": "task_xxxxxxxxx",
  "action": "cancel",
  "status": "cancelled"
}
```

随后 `GET /v1/videos/{id}` 会返回本地统一状态 `failed`。任务不属于 MiniMax H3 时，接口返回 `501 task_cancellation_not_supported`。

失败响应遵循任务接口通用格式：

```json
{
  "code": "cancel_task_failed",
  "message": "upstream task cancellation failed",
  "data": null
}
```

## 来源

- Darl 网关当前 MiniMax H3 适配实现与回归测试（2026-09-02）
- MiniMax H3 本地服务 V2 创建、查询、下载、删除与二次采样协议
