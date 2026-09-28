# 本地 MiniMax H3 网关 API 参考

所有请求使用 `Authorization: Bearer $NEWAPI_VIDEO_KEY`（网关 `sk-` 令牌）。`NEWAPI_BASE_URL` 是网关根地址，路径如下。与直连本地部署的差异以本文件为准。

## 端点

| 操作 | 方法与路径 |
| --- | --- |
| 上传素材 | `POST /v1/files`（multipart 字段 `file`，`purpose=vision`） |
| 查询素材 url | `GET /v1/files/{file_id}`，取响应 `url` |
| 创建任务 | `POST /v1/videos`，仅 `application/json` |
| 查询任务 | `GET /v1/videos/{id}`，`{id}` 为网关公开任务 ID |
| 取消/删除 | `DELETE /v1/videos/{id}`，仅 H3 支持 |
| 下载 MP4 | `GET /v1/videos/{id}/content`，成功后才能下载 |
| 视频续接 | `POST /v1/videos/{id}/continue`，创建新的公开任务 ID |
| 二次采样 | `POST /v1/videos/{id}/second-sampling`，创建新的公开任务 ID |
| 当前 API key 的任务列表 | `GET /api/task/token` |

任务列表请求同样使用 `Authorization: Bearer $NEWAPI_VIDEO_KEY`，返回由该 API key 创建的任务；支持 `status`、`platform`、`action`、`p`/`page_size`（或 `page`/`size`）查询参数。

## 模型与参数

- `MiniMax-H3`（默认）：本地部署的 H3 原版底模 + FirstBlockCache 加速 + Sage Attention。
- `MiniMax-H3`、`h3-goldfish`、`h3-singularity` 可使用 `speed_mode=full|normal|fast`。奇异三档都采用 Singularity 双采放大流程：满血用 Mem Eff，正常加 SolAttnMiniMax，极速再叠 Turbo v4 LoRA；首采 8 步、二采 4 步，不叠 FirstBlockCache。
- `h3-goldfish`（金鱼模型）：混合 H3 底模，固定保留 MysticXXX LoRA。旧请求不传 `speed_mode` 时为完整 8 步；使用 `speed_mode` 时满血/正常档可设总步数，极速档用 Turbo LoRA 与 12 取 8 首采。
- `h3-singularity`（奇异模型）：使用 `WarmBloodAban/Minimax-h3_Singularity` 微调融合底模，支持 Ref2VA / I2V / T2V / V2V，改善远景脸、动态、运镜和清晰度；使用 Motion Repair LoRA，强度 `0.7`，提升动作连贯性。
- `h3-singularity-quality`（奇异质量版）：仅 Ref2VA；Singularity v1.3 + SageAttention + FirstBlockCache Fast，并叠加自然人脸（0.55）、镜头运动（0.30）、动作连续性（0.20）和动作修复（0.15）四层 LoRA。`num_inference_steps` 可选 1–50，省略时为 20；不支持 `turbo`。
- `h3-singularity-fast`（奇异快速版）：仅 Ref2VA；与 `h3-singularity` 的 `speed_mode=fast` 共用 Singularity 双采放大流程。首采用 `euler + beta` 总 12 步 sigma 取前 8 步；二采放大 AV latent 后使用剩余 4 步。客户端不应传 `turbo`。
- `h3-singularity-combat`（奇异战斗版）：仅 Ref2VA；Singularity v1.3 + SageAttention + FirstBlockCache Fast + `H3_Combat_V2`（1.0），采样器为 `res_multistep`、调度器为 `simple`。`num_inference_steps` 可选 1–50，省略时为 20；不支持 `turbo`。

## 创建任务

模型为 `MiniMax-H3`、`h3-goldfish`、`h3-singularity`、`h3-singularity-quality`、`h3-singularity-fast` 或 `h3-singularity-combat`。它们使用同一套公开请求协议；请求至少包含一个非空 text 项：

```json
{
  "model": "MiniMax-H3",
  "content": [{"type": "text", "text": "描述视频内容"}],
  "resolution": "480P",
  "duration": 6,
  "ratio": "16:9",
  "num_inference_steps": 20,
  "turbo": false,
  "lora_preset": "none"
}
```

- `model`、`content`、`duration`、`ratio` 必填；`resolution` 省略时网关按 `384P` 计费，脚本默认显式传 `480P`。
- `resolution`：仅 `384P` / `480P` / `768P`，不要传 `1080P` / `2K`。
- `duration`：整数 4–15 秒。
- `ratio`：`adaptive`、`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`；文生必须非 `adaptive`，首帧/尾帧必须 `adaptive`。
- `num_inference_steps`：普通 H3 模型为 1–50；`h3-singularity-quality` 和 `h3-singularity-combat` 默认 20 且允许 1–50；奇异基础模型三档及 `h3-singularity-fast` 首采均固定 8 步，二采固定 4 步；`h3-goldfish` 无论传入何值都强制为 8；其他模型的 `turbo=true` 时必须为 `4`（脚本省略步数时自动填 `4`）。
- `lora_preset`：`none` / `momo_face` / `aftermidnight` / `hearmeman_hmcumshot`；`lora_strength` 0–2，`momo_face` 默认约 0.8。
- 兼容原生 `sampling` 对象：`num_inference_steps`、`turbo`、`momo_face`、`momo_face_strength` 分别等价于顶层字段；两侧同名值冲突返回 `400 invalid_sampling`。
- 媒体项地址只接受公网 `http(s)` URL、Data URI，或经 `/v1/files` 上传后查询到的 `url`；不接受 `mm_file://`、`asset://`、`file_*` ID。
- 首帧/尾帧用 `image_url` + `first_frame` / `last_frame`；多模态参考用 `reference_image` / `reference_video` / `reference_audio`。
- 首尾帧与多模态参考不能混用；参考图/视频/音频上限 9/3/3，音频不能单独作为参考。
- `h3-singularity-quality`、`h3-singularity-fast` 与 `h3-singularity-combat` 必须使用 Ref2VA：传入至少一项 `reference_image` 或 `reference_video`，不得使用 `first_frame` / `last_frame` 或纯文本请求。
- 要继续视频，首段必须是 `MiniMax-H3`，带有参考图片、参考视频或与其配对的参考音频，并显式设置 `enable_continuation: true`。当前本地 H3 V2 API 会用它保存 Motion Context；`h3-goldfish` 与 `h3-singularity` 不支持续接。

## 素材上传流程

1. `upload <本地文件>` 上传到 `/v1/files`，保存返回 `id`（`file_*`）。
2. `file-url <file_id>` 查询，取 `url`。
3. 把 `url` 放入 `create --media ROLE=URL`；提示词可用 `@image1` / `@video1` / `@audio1` 引用。

## 二次采样

`{id}` 是首遍成功的网关公开任务 ID。请求体只接受四个字段，不需要 `model`：

```json
{
  "target_resolution": "768P",
  "dit_steps": 4,
  "scale": 2.0,
  "redraw": "保真"
}
```

| 字段 | 规则 |
| --- | --- |
| `target_resolution` | `480P` / `768P` / `1080P` / `2K`，默认 `768P` |
| `dit_steps` | 整数 1–8，默认 `4` |
| `scale` | 数值 1–4，默认 `2` |
| `redraw` | 默认 `保真` |

## 视频续接

首段成功后，向其网关公开任务 ID 发起续接。请求不携带 `model`、`resolution` 或 `ratio`，这些值继承首段：

```json
{
  "content": [
    {"type": "text", "text": "参考人物走进咖啡馆。"},
    {"type": "image_url", "role": "reference_image", "image_url": {"url": "https://media.example.com/cafe.png"}}
  ],
  "duration": 6,
  "reference_mode": "append",
  "num_inference_steps": 20
}
```

`duration` 必填，范围 4–15 秒；`num_inference_steps` 可选，范围 1–50。`reference_mode` 默认为 `inherit`，可选值如下：

| 值 | 参考素材行为 |
| --- | --- |
| `inherit` | 只保留首段素材。 |
| `append` | 保留首段素材并加入本段素材。 |
| `replace` | 只使用本段素材。 |

续接请求中的 `content` 必须有非空文本项，可以不加新素材。每一段成功后都会保存新的运动上下文，可使用其新任务 ID 再次续接。

## 状态与排错

任务状态统一为 `queued`、`processing`、`succeeded`、`failed`；成功后读 `content.video_url`（网关下载地址），或直接调下载端点。取消成功返回 `action: cancel/delete` + `status`；非 H3 任务取消返回 `501`。常见 `400`：`missing_model`、`missing_content`、`missing_duration`、`missing_ratio`、`invalid_duration`、`invalid_content`、`unsupported_parameter`、`invalid_sampling`、`invalid_turbo`。

## 与本地直连部署的对照

| 项目 | 本地直连（h3-local-video） | 网关（本 Skill） |
| --- | --- | --- |
| 基址/鉴权 | `H3_API_BASE_URL` + `H3_API_KEY` | `NEWAPI_BASE_URL` + `NEWAPI_VIDEO_KEY`（`sk-`） |
| 创建路径 | `POST /v2/video_generation` | `POST /v1/videos` |
| 查询路径 | `GET /v2/query/video_generation/{task_id}` | `GET /v1/videos/{id}` |
| 素材引用 | `mm_file://{file_id}` 可用 | 必须用上传后查询的 `url`，拒收 `mm_file://` |
| 首遍分辨率 | `384P`–`2K` | 仅 `384P` / `480P` / `768P` |
| 二采目标 | `480P`–`2K` | `480P` / `768P` / `1080P` / `2K`，默认 `768P`/`4`/`2`/`保真` |
| 任务 ID | 上游任务 ID | 网关公开任务 ID，续接/二采返回新 ID |
