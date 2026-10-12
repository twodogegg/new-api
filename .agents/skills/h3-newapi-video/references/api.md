# 本地 MiniMax H3 网关 API 参考

## Ultra 默认 / fast 采样与 Sol（2026-10-04）

| 速度档 | 总步数 | 一采 + 二采 | SolAttn |
| --- | --- | --- | --- |
| 默认（省略 speed_mode） | 16 | 12+4 | 关闭，不加载 Sol 节点 |
| fast | 12 | 8+4 | 开启，沿用当前 Sol 节点参数 |

以上适用于 Ultra 的 hybrid、singularity、10eros。10eros 的 fast 按本次要求从 12+4 改为 8+4，专属 Turbo 0.5 和 Res_multistep/simple 保持原配置。其余加速 LoRA 选择、Jev、参考匹配、首采分辨率映射及 LMS 1.5 倍放大保持现有配置。

Ultra 的 `sol_attn` 由速度档归一：默认 false，fast true，旧客户端显式传值不覆盖速度档。内部请求与 V2 请求均如此；创建、首尾帧、多参考与同模型续接共用实际模型链。关闭 Sol 时保留原 Mem Eff SageAttention。

仓库已修改。h35090 在本次核对时为 Stopped，尚未部署这一修订；服务器启动后需同步 18000/18010 并回读实际执行图。两份技能源与全局副本随仓库更新，SkillHub 新版发布等待服务器恢复。没有新增 GPU 成片画质实测。

## Ultra 加速 LoRA 选择（2026-10-04）

创建请求新增顶层 `turbo_lora`，仅用于 `minimax-h3-ultra`；省略时为 `default`，沿用当前底模的加速 LoRA。CLI 对应 `--turbo-lora`。该字段通过 V2、内部 VideoRequest 和 V1 视频兼容入口传入；同模型续接继承父任务选项。分镜链仅在已经支持该路由的部署中适用。

| turbo_lora | 多参考 Ref2VA | 首尾帧 FL2VA | 强度 |
| --- | --- | --- | --- |
| `default` | 当前底模配置 | 当前底模配置 | hybrid/singularity 1.0；10eros 0.5 |
| `lightx2v_8step` | `minimax_h3_ref2v_turbo_8step_v1.0_768p_comfyui_bf16.safetensors` | `minimax_h3_fl2v_turbo_8step_v1.0_768p_comfyui_bf16.safetensors` | 1.0 |
| `lightx2v_4step` | `minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors` | `minimax_h3_fl2v_turbo_4step_v1.2_768p_comfyui_bf16.safetensors` | 1.0 |

10eros 只接受 `default`，继续使用专属 Turbo；singularity 仍只支持多参考。其他模型使用非默认选项、未知枚举或不匹配底模均被拒绝；V2 按现有错误格式返回 400，内部接口返回 422。

本次仅替换加速 LoRA，保留当前双采步数、采样器、分辨率、参考匹配和 Jev 内容 LoRA：所有底模默认 12+4、fast 8+4；默认 Sol 关闭、fast 开启。LightX2V 文件名中的 4step/8step 是蒸馏版本标识，不是此接口执行步数；沿用双采配方属于对比配置，不等同于作者官方单采配方，尚未完成 GPU 成片画质实测。

```json
{"model":"minimax-h3-ultra","base_model":"singularity","turbo_lora":"lightx2v_8step"}
```

服务器 h35090 的 `/root/ComfyUI/models/loras/` 已有上述四份 LightX2V ComfyUI 权重，每份 1,956,193,000 bytes。2026-10-04 已发布到正式接口 18000 与后台 18010，两个端口及公网 OpenAPI 均已回读确认新增枚举和默认值，健康检查为 200。各 22 组离线构图确认默认执行图不变、Ref2V/FL2V 选择及 ASMR 互斥；10 个不存在素材/非法选项的线上请求均在生成前拒绝，没有触发 Jev 或 GPU。New API 网关透传 `turbo_lora` 仍需单独核对，不能把上游字段支持视为网关已支持。

## Ultra 底模选择（2026-10-04）

### 已部署状态

2026-10-04 已核对 h35090 的 18000 正式接口、18010 后台及共享 8000 公网入口：`minimax-h3-ultra` 已支持 `speed_mode=fast`，不能写成“仅 CLI 支持、服务端未部署”。公网校验请求的 fast 已通过模型/速度校验并进入素材 ID 校验；normal 被明确拒绝。该检查没有提交视频生成任务。

Ultra 只接受省略速度档或 fast；不要同时传 `turbo=true` 或手动 LoRA。网关是否透传扩展字段与 H3 上游是否部署是两个独立状态；New API 转发仍应单独核对。

使用 `--model minimax-h3-ultra --base-model hybrid|singularity|10eros`。省略底模时使用 hybrid；该参数只用于 Ultra。

| 底模 | 任务 | Turbo 强度 | 默认双采 | fast 双采 |
| --- | --- | --- | --- | --- |
| hybrid | 多参考、首尾帧 | 通用 v4 pruned 1.0 | 12+4，总 16 | 8+4，总 12 |
| singularity | 仅多参考 Ref2VA | 通用 v4 pruned 1.0 | 12+4，总 16 | 8+4，总 12 |
| 10eros | 多参考、首尾帧 | Eros beta5 专属 rank128 0.5 | 12+4，总 16 | 8+4，总 12 |

Ultra 默认关闭 SolAttn，fast 开启；使用 LMS latent 1.5 倍放大；`resolution` 是最终成片档位。默认参考匹配 max，`--speed-mode fast` 为 match。hybrid 保留 MysticXXX V1 0.5；其他底模不额外加载该金鱼风格 LoRA。10eros 使用 `res_multistep + simple`，不叠通用 Turbo、cache 或 spectrum；其他底模为 Euler + beta。

Jev 判断 POV、讲话、ASMR：POV 加 MMPOV 0.7；普通讲话加自然说话 v2 0.7；只有明确 ASMR 内容才加 ASMR 0.7，且排除自然说话。手持与 realism-people 不自动加载。不要给 Ultra 传 `--turbo`、full/normal、额外 LoRA 或覆盖固定步数；`--steps` 应省略，让服务端按速度档归一。

Ultra 必须带首尾帧或图片/视频参考；singularity 不接受首尾帧，hybrid/10eros 首尾帧必须 `--ratio adaptive`，且不能与参考素材混用。同模型续接继承底模；一个 Ultra 创建任务已经完成二采，不再调用独立 second-sample。

网关请求发送顶层 `base_model`；只有已允许 Ultra 且已透传此字段的目标网关才可使用。直连服务已发布，New API 新字段透传尚未实测。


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

2026-09-29，当前 API 网站的 MiniMax 渠道发布以下 13 个模型。实际可用范围由所选渠道和 API key 权限决定：

`MiniMax-H3`、`h3-goldfish`、`h3-singularity`、`h3-qwen-nfsw-10eros`、`h3-qwen-nfsw-fused`、`h3-fused`、`h3-10eros`、`h3-singularity-quality`、`h3-singularity-fast`、`h3-test-model`、`h3-singularity-combat`、`h3-singularity-dualpass`、`h3-goldfish-dualpass`。

- `MiniMax-H3`（默认）：本地部署的 H3 原版底模 + FirstBlockCache 加速 + Sage Attention。
- `MiniMax-H3`、`h3-goldfish`、`h3-singularity` 可使用 `speed_mode=full|normal|fast`。奇异三档都采用 Singularity 双采放大流程：满血用 Mem Eff，正常加 SolAttnMiniMax，极速再叠 Turbo v4 LoRA；首采 8 步、二采 4 步，不叠 FirstBlockCache。
- `h3-goldfish`（金鱼模型）：仅 Ref2VA；混合 H3 底模，固定保留 MysticXXX LoRA。不传 `speed_mode` 时为完整 8 步；极速档用 Turbo LoRA 与 12 取 8 首采；支持作为视频续接首段模型。
- `h3-singularity`（奇异模型）：仅 Ref2VA；使用 `WarmBloodAban/Minimax-h3_Singularity` 微调融合底模和 Motion Repair LoRA（0.7）；支持作为视频续接首段模型。
- `h3-fused`、`h3-qwen-nfsw-10eros`、`h3-qwen-nfsw-fused`、`h3-10eros`：融合/微调底模变体，仅 Ref2VA。
- `h3-singularity-dualpass`、`h3-goldfish-dualpass`：仅 Ref2VA；固定首采 8 步、latent 放大后再采 4 步。不支持 `speed_mode`、`turbo`、额外 LoRA 或续接；`num_inference_steps` 省略时脚本传 8，传入时也只能是 8。
- `h3-singularity-quality`（奇异质量版）：仅 Ref2VA；Singularity v1.3 + SageAttention + FirstBlockCache Fast，并叠加自然人脸（0.55）、镜头运动（0.30）、动作连续性（0.20）和动作修复（0.15）四层 LoRA。`num_inference_steps` 可选 1–50，省略时为 20；不支持 `turbo`。
- `h3-singularity-fast`（奇异快速版）：仅 Ref2VA；与 `h3-singularity` 的 `speed_mode=fast` 共用 Singularity 双采放大流程。首采用 `euler + beta` 总 12 步 sigma 取前 8 步；二采放大 AV latent 后使用剩余 4 步。客户端不应传 `turbo`。
- `h3-singularity-combat`（奇异战斗版）：仅 Ref2VA；Singularity v1.3 + SageAttention + FirstBlockCache Fast + `H3_Combat_V2`（1.0），采样器为 `res_multistep`、调度器为 `simple`。`num_inference_steps` 可选 1–50，省略时为 20；不支持 `turbo`。
- `h3-test-model`：仅 Ref2VA；固定 12 步（首采 8 步、latent 放大后再采 4 步），按提示词自动选择工作流 LoRA。不支持速度档、Turbo、额外 LoRA 或网关续接。

## 创建任务

上述 13 个渠道模型使用同一套公开请求协议；请求至少包含一个非空 text 项：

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
- `num_inference_steps`：普通 H3 模型为 1–50；`h3-singularity-quality` 和 `h3-singularity-combat` 默认 20 且允许 1–50；`h3-test-model` 固定 12 步；两个 `*-dualpass` 模型固定首采 8 步、二采 4 步；奇异基础模型三档及 `h3-singularity-fast` 首采均固定 8 步、二采固定 4 步；`h3-goldfish` 不传 `speed_mode` 时固定为 8；其他模型的 `turbo=true` 时必须为 `4`（脚本省略步数时自动填 `4`）。
- `lora_preset`：`none` / `momo_face` / `aftermidnight` / `hearmeman_hmcumshot`；`lora_strength` 0–2，`momo_face` 默认约 0.8。
- 兼容原生 `sampling` 对象：`num_inference_steps`、`turbo`、`momo_face`、`momo_face_strength` 分别等价于顶层字段；两侧同名值冲突返回 `400 invalid_sampling`。
- 媒体项地址只接受公网 `http(s)` URL、Data URI，或经 `/v1/files` 上传后查询到的 `url`；不接受 `mm_file://`、`asset://`、`file_*` ID。
- 首帧/尾帧用 `image_url` + `first_frame` / `last_frame`；多模态参考用 `reference_image` / `reference_video` / `reference_audio`。
- 首尾帧与多模态参考不能混用；参考图/视频/音频上限 9/3/3，音频不能单独作为参考。
- 除 `MiniMax-H3` 外，以上已发布模型均为 Ref2VA 变体：至少传一项 `reference_image` 或 `reference_video`，不得使用 `first_frame` / `last_frame` 或纯文本请求。`reference_audio` 需与图片或视频配对。
- 要继续视频，首段模型可为 `MiniMax-H3`、`h3-goldfish` 或 `h3-singularity`，必须带参考图片、参考视频或与其配对的参考音频，并显式设置 `enable_continuation: true`。其他模型不要传该字段。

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

只在用户明确要求使用视频续接时调用此接口，并且仅用于同一场景、同一连续剧情；地点或时间变化、独立镜头应创建新任务。用户只说“剧情连续”或请求普通视频生成，不构成启用续接的指令。首段只能使用 `MiniMax-H3`、`h3-goldfish` 或 `h3-singularity`，并在创建时设置 `enable_continuation: true`、提供参考图片或参考视频。AI 可先写好分段剧情/提示词和顺序执行脚本，再按用户请求生成。首段成功后，向其网关公开任务 ID 发起续接。请求不携带 `model`、`resolution` 或 `ratio`，这些值继承首段：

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

上游 H3 新增的 `POST /v2/video_generation/storyboard-chain` 目前没有对应的 New API `/v1/videos` 聚合路由，也没有 `h3-newapi-video` CLI 子命令。需要一个总任务 ID 串行生成 2～5 个分镜时，改用 `h3-local-video` 技能直接请求已部署该路由的 H3 服务；不要把 `/v2` 路径或上游任务 ID 当作 New API 网关接口使用。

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
