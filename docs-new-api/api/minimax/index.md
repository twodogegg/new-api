# MiniMax H3 视频生成接口

MiniMax H3 通过 New API 的统一视频入口调用。本文说明 MiniMax H3 的模型配置、参数范围和素材组合约束；Seedance 的规则见 [Seedance 视频 API](../seedance/)。

## 接口说明

```text
POST /v1/videos
GET  /v1/videos/{id}
DELETE /v1/videos/{id}
GET  /v1/videos/{id}/content
POST /v1/videos/{id}/second-sampling
```

二次采样会沿用原任务的模型和首遍生成结果，请求体不需要 `model`。`target_resolution`、`dit_steps`、`scale` 和 `redraw` 都可以省略，省略时使用下表默认值。

```json
{
  "target_resolution": "768P",
  "dit_steps": 4,
  "scale": 2.0,
  "redraw": "保真"
}
```

所有请求的鉴权方式见 [API 文档概览](../)。创建任务仅接受 `application/json`。任务状态统一为 `queued`、`processing`、`succeeded` 和 `failed`；成功后从查询响应的 `content.video_url` 获取下载地址。

`{id}` 始终是 New API 公开任务 ID。查询、下载、取消和二次采样均使用该 ID。

## 创建任务

请求中的 `model` 必须填写 `MiniMax-H3`。

### 文生视频

```bash
curl 'https://your-api-domain.example/v1/videos' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "MiniMax-H3",
    "content": [{"type": "text", "text": "一只橘猫在窗台上伸懒腰，午后自然光。"}],
    "duration": 5,
    "ratio": "16:9",
    "resolution": "480P"
  }'
```

### 首帧生成视频

以下请求体使用相同的创建接口，将示例 URL 替换为真实图片地址：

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
| `model` | 是 | 公开模型名解析后必须为 `MiniMax-H3` |
| `content` | 是 | 至少一个非空 `text`，单个文本最多 7,000 个字符 |
| `duration` | 是 | 整数，4–15 秒 |
| `ratio` | 是 | 可为 `adaptive`、`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`；纯文生不能为 `adaptive`；首帧/尾帧模式必须为 `adaptive` |
| `resolution` | 否 | `384P`、`480P` 或 `768P`；省略时为 `384P` |
| `num_inference_steps` | 否 | 仅 H3 支持，整数 `1`–`100` |
| `turbo` | 否 | 仅 H3 支持，文生、首尾帧和参考生视频均可使用；设为 `true` 时步数必须为 `4`，未传步数时 New API 会自动使用 `4` |
| `lora_preset` | 否 | 仅 H3 支持。可选 `none`、`momo_face`、`aftermidnight`、`hearmeman_hmcumshot`；省略或 `none` 表示不加载 LoRA |
| `lora_strength` | 否 | 仅 H3 支持，范围 `0`–`2`。省略时使用对应 LoRA 的默认强度；当前 `momo_face` 默认值为 `0.8` |
| `watermark` | 否 | 仅接受 `false`；传 `true` 返回 `400 unsupported_parameter` |

兼容 H3 原生客户端的 `sampling` 对象：`num_inference_steps`、`turbo`、`momo_face` 和 `momo_face_strength` 分别等价于顶层的 `num_inference_steps`、`turbo`、`lora_preset: "momo_face"` 和 `lora_strength`。同一参数同时在顶层和 `sampling` 中提供且值不同会返回 `400 invalid_sampling`。

不支持 `generate_audio`、`seed`、`guidance_scale`、`negative_prompt`、`cfg_scale`，显式传入会返回 `400 unsupported_parameter`。`callback_url` 也不属于 New API 的公开视频格式，不能传入。

## 素材组合

素材 URL 必须是可从公网下载的 `http`/`https` 地址或 Data URI。也可以先用平台文件接口上传，查询文件后使用返回的 `url`。New API 统一入口不接受 `asset://` 或 `mm_file://` 地址。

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
- New API 统一入口只接受公网 URL 或 Data URI；平台文件接口返回的 `url` 可以直接作为素材地址。

## 输出规格

输出固定为 MP4、24 FPS、32 kHz 立体声音频；不支持 `callback_url` 或 `aigc_watermark: true`。Turbo 固定使用 4 步，并支持文生、首尾帧和参考生视频。请使用 New API 返回的公开任务 ID 查询任务。

## 二次采样

```text
POST /v1/videos/{id}/second-sampling
```

`id` 是首遍生成返回的 New API 公开任务 ID。二次采样固定复用原任务的模型和首遍生成结果，并创建新的公开任务 ID。请求体使用下列四个字段；不需要传入 `model`。

| 字段 | 必填 | 规则 |
|---|---:|---|
| `target_resolution` | 否 | `480P` 或 `768P`，默认 `768P` |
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

```bash
curl 'https://your-api-domain.example/v1/videos/task_xxxxxxxxx' \
  -H 'Authorization: Bearer YOUR_API_KEY'
```

```json
{
  "id": "task_xxxxxxxxx",
  "status": "succeeded",
  "progress": {
    "stage": "completed",
    "current_step": 20,
    "total_steps": 20,
    "percent": 100,
    "elapsed_seconds": null,
    "estimated_remaining_seconds": 0
  },
  "content": {
    "video_url": "https://your-api-domain.example/v1/videos/task_xxxxxxxxx/content"
  }
}
```

查询任务时，响应中的 `progress` 表示生成进度：

| 字段 | 类型 | 说明 |
|---|---|---|
| `stage` | string | 当前生成阶段；任务完成时为 `completed` |
| `current_step` | integer | 当前推理步数 |
| `total_steps` | integer | 推理总步数 |
| `percent` | integer | 完成百分比，范围为 `0`–`100` |
| `elapsed_seconds` | `number \| null` | 已耗时秒数；暂不可用时为 `null` |
| `estimated_remaining_seconds` | `number \| null` | 预计剩余秒数；任务完成时为 `0` |

将 `task_xxxxxxxxx` 替换为创建响应中的 `id`。状态为 `succeeded` 时下载：

```bash
curl -L 'https://your-api-domain.example/v1/videos/task_xxxxxxxxx/content' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  --output result.mp4
```

## 取消或删除任务

```text
DELETE /v1/videos/{id}
```

`id` 是创建任务时返回的 New API 公开任务 ID。此接口当前仅支持 MiniMax H3：

- 任务仍为 `queued` 或运行中时，取消生成并返回 `action: "cancel"` 与 `status: "cancelled"`。
- 任务已经结束时，删除生成记录并返回 `action: "delete"`；New API 保留任务和用量记录，方便继续查询历史。
- 当前状态不允许操作时，返回对应的错误响应。
- 任务在请求期间发生状态变化时，返回 `409 task_state_changed`。

成功取消示例：

```json
{
  "id": "task_xxxxxxxxx",
  "action": "cancel",
  "status": "cancelled"
}
```

随后 `GET /v1/videos/{id}` 会返回本地统一状态 `failed`。任务不属于 MiniMax H3 时，接口返回 `501 task_cancellation_not_supported`。

失败响应见[错误说明](../errors#视频任务接口)。
