# MiniMax H3 视频生成接口

MiniMax H3 通过 New API 的统一视频入口调用，实际生成由本地部署的 H3 上游完成，并非 MiniMax 官方服务。New API 负责鉴权、模型映射、任务归属和计费安全；本页参数约束以本地 H3 上游协议为准。

RunningHub 工作流接入使用独立模型 `runninghub-minimax-h3`，见 [RunningHub MiniMax H3](./runninghub) 与 [素材上传接口](./runninghub-uploads)。

新的 RunningHub 工作流使用 `minimax-h3-flash`，见 [MiniMax H3 Flash](./runninghub-flash)。

## 接口说明

```text
POST /v1/videos
GET  /v1/videos/{id}
DELETE /v1/videos/{id}
GET  /v1/videos/{id}/content
POST /v1/videos/{id}/continue
POST /v1/videos/{id}/second-sampling
GET  /api/task/token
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

### 查询 API key 的任务日志

使用创建任务时的同一个 API key，可以分页获取该 key 创建的任务记录。此接口不需要登录态，只返回当前 key 的任务，不会返回同一用户其他 key 的任务：

```bash
curl 'https://your-api-domain.example/api/task/token?status=succeeded&p=1&page_size=20' \
  -H 'Authorization: Bearer YOUR_API_KEY'
```

支持的筛选参数：`status`、`platform`、`action`、`task_id`、`start_timestamp`、`end_timestamp`。响应使用标准分页结构，任务项中的 `id` 是数据库记录 ID，`task_id` 是可用于 `/v1/videos/{id}` 查询的公开任务 ID。

## 模型能力

- `MiniMax-H3`（默认）：本地部署的 H3 原版底模 + FirstBlockCache 加速 + Sage Attention。
- `h3-goldfish`（金鱼模型）：固定 8 步部署；采用文生视频与参数生视频融合的混合底模，结合 Sage Attention、MysticXXX LoRA（去油腻感 + NSFW）、8 步加速和去油腻感 LoRA。客户端传入的任何步数都会被忽略并强制为 8；`turbo=true` 不支持。
- `h3-singularity`（奇异模型）：底模为 `WarmBloodAban/Minimax-h3_Singularity`（微调融合底模；支持 Ref2VA / I2V / T2V / V2V；改善远景脸、动态、运镜和清晰度），叠加 Motion Repair LoRA（强度 `0.7`）改善动作连贯性。

## 创建任务

请求中的 `model` 填写 `MiniMax-H3`、`h3-goldfish` 或 `h3-singularity`。三者使用同一套公开请求参数；`h3-goldfish` 固定 8 步，`h3-singularity` 使用奇异模型部署。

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
  "lora_strength": 0.8
}
```

| 字段 | 必填 | 本地 H3 上游规则 |
|---|---:|---|
| `model` | 是 | `MiniMax-H3`、`h3-goldfish` 或 `h3-singularity` |
| `content` | 是 | 至少一个非空 `text`，单个文本最多 7,000 个字符 |
| `duration` | 是 | 整数，4–15 秒 |
| `ratio` | 是 | 可为 `adaptive`、`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`；纯文生不能为 `adaptive`；首帧/尾帧模式必须为 `adaptive` |
| `resolution` | 否 | `384P`、`480P` 或 `768P`；省略时为 `384P` |
| `num_inference_steps` | 否 | H3 系列支持，整数 `1`–`50`；`h3-goldfish` 始终强制为 `8`，忽略客户端传值 |
| `turbo` | 否 | 仅 H3 支持；设为 `true` 时步数必须为 `4`，未传步数时本地上游使用 `4` |
| `lora_preset` | 否 | 可选 `none`、`momo_face`、`aftermidnight`、`hearmeman_hmcumshot` |
| `lora_strength` | 否 | 范围 `0`–`2`；当前 `momo_face` 默认值为 `0.8` |
| `watermark` | 否 | 当前本地 H3 上游不接受此字段，必须省略。 |

兼容 H3 原生客户端的 `sampling` 对象：`num_inference_steps`、`turbo`、`momo_face` 和 `momo_face_strength` 分别等价于顶层的 `num_inference_steps`、`turbo`、`lora_preset: "momo_face"` 和 `lora_strength`。同一参数同时在顶层和 `sampling` 中提供且值不同会被本地上游拒绝。

`generate_audio`、`seed`、`guidance_scale`、`negative_prompt`、`cfg_scale`、`callback_url` 和 `aigc_watermark: true` 不受本地 H3 上游支持。

## 素材组合

素材 URL 必须是可从公网下载的 `http`/`https` 地址或 Data URI。也可以先用平台文件接口上传，查询文件后使用返回的 `url`。本地 H3 上游不接受 `asset://` 或 `mm_file://` 地址。

- 首帧、尾帧模式不能与任何参考素材模式混用。
- 参考音频不能单独使用，必须同时有参考图片或参考视频。
- 每段参考视频或音频为 2–15 秒；同类型素材总时长不超过 15 秒。

## 输出规格

输出固定为 MP4、24 FPS、32 kHz 立体声音频。请使用 New API 返回的公开任务 ID 查询任务。

## 二次采样

```text
POST /v1/videos/{id}/second-sampling
```

`id` 是首遍生成返回的 New API 公开任务 ID。二次采样固定复用原任务的模型和首遍生成结果，并创建新的公开任务 ID。请求体使用下列四个字段；不需要传入 `model`。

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

## 视频续接

视频续接使用首段任务保存的 Motion Context latent，不会将成片 MP4 重新作为参考视频。首段仅支持 `MiniMax-H3`，创建时必须带有参考图片、参考视频或与其配对的参考音频，并传入 `"enable_continuation": true`。首段任务成功后，可使用其公开任务 ID 创建下一段：

```text
POST /v1/videos/{id}/continue
```

```json
{
  "content": [
    {"type": "text", "text": "参考人物走进咖啡馆。"},
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": {"url": "https://media.example.com/cafe.png"}
    }
  ],
  "duration": 6,
  "reference_mode": "append",
  "num_inference_steps": 20
}
```

续接请求不需要 `model`、`resolution` 或 `ratio`，这些参数会继承首段。`duration` 必填，范围为 4–15 秒；`num_inference_steps` 可选，范围为 1–50。`reference_mode` 可选，默认 `inherit`：

| 值 | 行为 |
|---|---|
| `inherit` | 仅继承首段参考素材，适合同人物、同场景。 |
| `append` | 保留首段参考并加入本段素材，适合新增人物或场景。 |
| `replace` | 仅使用本段素材，适合明显切换人物或场景。 |

每次续接都会创建新的公开任务 ID，并保存新的运动上下文，可继续使用该 ID 发起下一段续接。

## 响应示例

创建成功：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "queued"
}
```

查询任务：

```bash
curl 'https://your-api-domain.example/v1/videos/task_xxxxxxxxx' \
  -H 'Authorization: Bearer YOUR_API_KEY'
```

```json
{
  "id": "task_xxxxxxxxx",
  "status": "processing",
  "progress": "50%"
}
```

生成成功：

```json
{
  "id": "task_xxxxxxxxx",
  "status": "succeeded",
  "progress": "100%",
  "content": {
    "video_url": "https://your-api-domain.example/v1/videos/task_xxxxxxxxx/content"
  }
}
```

查询任务时，`progress` 是带百分号的字符串，与任务日志中保存的进度一致，例如 `"0%"`、`"50%"`、`"100%"`。历史任务未保存进度时省略该字段。

有上游有效百分比时使用该进度；上游未提供时使用任务状态对应的默认进度。进度随后台轮询更新，判断任务是否成功应以 `status` 为准：成功和失败的任务进度均为 `"100%"`。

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
