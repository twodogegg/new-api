# MiniMax H3 中转统一接口对接指南

本文面向通过 New API 中转站调用 MiniMax H3 的开发者，覆盖素材上传、视频生成、查询、下载、续接和二次采样。视频由自托管 H3 上游生成，客户端统一使用中转站地址、API Key 和公开任务 ID。

文档整理日期：2026-10-03。接口路径、文件上传和响应结构以当前中转代码为依据；模型能力结合本地部署版接口说明补充。**H3 全模型均支持二次采样**，以服务维护者此次确认的最新规则为准。本文未执行线上生成或二采实测；不同环境的模型配置和上游发布版本可能不同。

## 服务地址和鉴权

| 环境 | 基础地址 |
| --- | --- |
| 本地局域网 | `http://192.168.0.8:3000` |
| 本机开发 | `http://localhost:3000` |
| 线上 | `https://api.darl.cn` |

下文用 `BASE_URL` 表示基础地址，末尾不带 `/`。所有请求使用中转站签发的 API Key：

```http
Authorization: Bearer <API_KEY>
```

示例使用 Shell 环境变量；请在运行前设置 `API_KEY`，不要将真实密钥写入文档或提交到代码仓库。

```bash
export BASE_URL='https://api.darl.cn'
# 在运行环境中设置 API_KEY，值为你的中转站 API Key。
```

上传使用 `multipart/form-data`；创建、续接和二采使用 `application/json`。

## 接口一览

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/v1/models` | 查询当前 API Key 可访问的公开模型名 |
| `POST` | `/v1/files` | 上传图片、视频或音频 |
| `GET` | `/v1/files/{file_id}` | 查询素材信息，取得可用于生成的 `url` |
| `GET` | `/v1/files/{file_id}/content` | 下载上传的素材 |
| `POST` | `/v1/videos` | 创建视频任务 |
| `GET` | `/v1/videos/{id}` | 查询视频任务 |
| `GET` | `/v1/videos/{id}/content` | 下载生成的视频 |
| `POST` | `/v1/videos/{id}/continue` | 根据已有任务续接下一段 |
| `POST` | `/v1/videos/{id}/second-sampling` | 根据已有任务二次采样 |
| `DELETE` | `/v1/videos/{id}` | 取消进行中的任务或删除上游终态记录 |
| `GET` | `/api/task/token` | 分页查询当前 API Key 创建的任务记录 |

`file_id` 是中转上传接口返回的 `file_*`。视频路径中的 `{id}` 是中转创建、续接或二采接口返回的公开任务 ID，通常为 `task_*`。不要将文件 ID、上游任务 ID 和公开任务 ID 混用。

## 上传和使用素材

完整顺序为：**上传文件 → 查询文件取得 URL → 将 URL 放入视频请求 → 保存返回的任务 ID → 轮询并下载**。

### 上传文件

```bash
curl --fail-with-body "$BASE_URL/v1/files" \
  -H "Authorization: Bearer $API_KEY" \
  -F 'file=@./person.png' \
  -F 'purpose=vision'
```

不要手动设置 multipart 的 `Content-Type`，由 curl 自动生成 boundary。

| 表单字段 | 必填 | 规则 |
| --- | --- | --- |
| `file` | 是 | 图片、视频或音频；单文件最大 100 MiB；按文件内容识别类型 |
| `purpose` | 否 | 默认 `vision`，最长 64 个字符 |

上传响应示例：

```json
{
  "id": "file_example",
  "object": "file",
  "filename": "person.png",
  "purpose": "vision",
  "bytes": 248102,
  "created_at": 1790985600
}
```

上传响应不包含可直接用于生成的 URL，继续查询文件：

```bash
curl --fail-with-body "$BASE_URL/v1/files/file_example" \
  -H "Authorization: Bearer $API_KEY"
```

```json
{
  "id": "file_example",
  "object": "file",
  "filename": "person.png",
  "purpose": "vision",
  "bytes": 248102,
  "created_at": 1790985600,
  "url": "https://media.example.com/uploads/person.png"
}
```

将返回的 `url` 原样写入 `image_url.url`、`video_url.url` 或 `audio_url.url`。下文的 `media.example.com` 均为占位地址，必须替换为实际查询结果。

图片、视频、音频使用相同上传流程。`file_example`、本地文件路径和上游的 `mm_file://...` 都不能代替本流程取得的 URL；也不要将需要 Bearer 鉴权的 `/v1/files/{file_id}/content` 地址作为参考素材 URL。

素材查询返回的 URL 可能是公开地址或临时签名地址，必须能被 H3 上游直接下载。不要改成 `localhost` 或局域网地址；临时 URL 失效后重新查询文件获取新地址。文件查询按 API Key 所属用户校验权限，但持有下载 URL 的人可能直接访问素材。

### 下载上传的素材

```bash
curl --fail-with-body -L "$BASE_URL/v1/files/file_example/content" \
  -H "Authorization: Bearer $API_KEY" \
  --output person.png
```

该接口返回 `307` 重定向，所以需要 `-L`。这是素材下载，与生成结果的 `/v1/videos/{id}/content` 不同。

## 选择模型

```bash
curl --fail-with-body "$BASE_URL/v1/models" \
  -H "Authorization: Bearer $API_KEY"
```

使用返回的 `data[].id` 作为请求 `model`。公开模型名可由中转映射到上游模型；上游存在某个模型，不代表当前 API Key 已开通它。当前适配器不将模型名固定为三个，实际可用模型由渠道配置和上游共同决定。

下表列出补充资料中的主要 H3 模型，能力以对应上游部署为前提：

| 上游模型名 | 生成方式和主要差异 |
| --- | --- |
| `MiniMax-H3` | 支持文生视频、首尾帧、多模态参考 |
| `h3-goldfish` | 多模态参考模型；旧默认路径固定 8 步，显式速度档行为取决于部署版本 |
| `h3-singularity` | 当前部署按多模态参考模式使用，必须提供参考素材 |
| `h3-test-model` | 多模态参考固定工作流，12 步并进行 latent 放大；不额外指定速度档、Turbo 或 LoRA |
| `h3-goldfish-dualpass` | 多模态参考，一次生成内完成一采 8 步、放大、二采 4 步 |
| `h3-singularity-dualpass` | 多模态参考，一次生成内完成一采 8 步、放大、二采 4 步 |

**上述模型均可调用独立二次采样接口，包括测试模型和一键双采模型。** 一键双采描述的是首次生成的内部流程，不构成独立二采的模型限制。

## 创建视频任务

### 基础参数

```text
POST /v1/videos
Content-Type: application/json
```

| 字段 | 必填 | 规则 |
| --- | --- | --- |
| `model` | 是 | 当前 API Key 可访问的公开模型名 |
| `content` | 是 | 非空数组，至少包含一个非空 `text` 项；媒体结构见下文 |
| `duration` | 是 | 整数秒；当前本地上游定义为 4–30 秒，实际部署须支持所选时长 |
| `ratio` | 建议显式传入 | `adaptive`、`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`；纯文生不能为 `adaptive`，首尾帧必须为 `adaptive` |
| `resolution` | 建议显式传入 | 当前上游定义支持 `384P`、`480P`、`576P`、`720P`、`768P`、`1080P`、`2K`；普通模型默认 `384P`，测试和一键双采模型默认 `720P` |
| `enable_continuation` | 否 | 计划续接时，首段设为 `true`；模型和首段输入须满足续接条件 |

中转保留 JSON 请求体并映射模型名，上游负责具体能力校验。不要把旧文档中的 15 秒、三种分辨率或 7,000 字提示词上限继续当作当前 H3 的固定限制。当前本地上游未设置提示词字符上限，但请求仍受服务器整体请求体大小等限制。

测试模型和一键双采模型的 `resolution` 表示其内置放大后的成片档位；实际宽高按 32 像素对齐，可能与档位名略有差别。创建任务的分辨率范围与独立二采的 `target_resolution` 范围分别定义。

### 文生视频示例

```bash
curl --fail-with-body "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary '{
    "model": "MiniMax-H3",
    "content": [{"type": "text", "text": "一只橘猫在窗台上伸懒腰，午后自然光，镜头缓慢靠近。"}],
    "duration": 5,
    "ratio": "16:9",
    "resolution": "480P"
  }'
```

### 首尾帧示例

将以下 JSON 保存为 `request.json`，替换媒体 URL 后提交。只需要首帧时，删除 `last_frame` 项。

```json
{
  "model": "MiniMax-H3",
  "content": [
    {"type": "text", "text": "人物从门口走到窗边，动作自然连续。"},
    {"type": "image_url", "role": "first_frame", "image_url": {"url": "https://media.example.com/first.png"}},
    {"type": "image_url", "role": "last_frame", "image_url": {"url": "https://media.example.com/last.png"}}
  ],
  "duration": 5,
  "ratio": "adaptive",
  "resolution": "480P"
}
```

```bash
curl --fail-with-body "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @request.json
```

### 多模态参考示例

以下 JSON 同样通过 `POST /v1/videos` 提交。各素材分别上传、查询，取得各自 URL；无需视频或音频参考时删除对应项。

```json
{
  "model": "MiniMax-H3",
  "content": [
    {"type": "text", "text": "参考图片中的人物沿走廊向前走，参考视频中的镜头运动，保留参考音频的环境氛围。"},
    {"type": "image_url", "role": "reference_image", "image_url": {"url": "https://media.example.com/person.png"}},
    {"type": "video_url", "role": "reference_video", "video_url": {"url": "https://media.example.com/motion.mp4"}},
    {"type": "audio_url", "role": "reference_audio", "audio_url": {"url": "https://media.example.com/ambient.wav"}}
  ],
  "duration": 5,
  "ratio": "16:9",
  "resolution": "480P"
}
```

| 媒体类型 | `role` | 数量限制 |
| --- | --- | --- |
| `image_url` | `first_frame` | 最多 1 张 |
| `image_url` | `last_frame` | 最多 1 张 |
| `image_url` | `reference_image` | 最多 9 张 |
| `video_url` | `reference_video` | 最多 3 段 |
| `audio_url` | `reference_audio` | 最多 3 段 |

首尾帧模式不能与任何参考素材模式混用。参考音频须同时搭配参考图片或参考视频。每段参考视频、音频为 2–15 秒，同类型素材总时长不超过 15 秒；这与输出视频时长是两组限制。明确填写 `role`，避免参考图片被解释为首帧。

### 采样参数和兼容性

基础对接可先省略以下高级参数，使用对应模型工作流默认值。

| 字段 | 使用规则 |
| --- | --- |
| `num_inference_steps` | 普通可调工作流为 1–50；固定工作流使用其固定值。测试模型固定 12 步，一键双采固定一采 8 步、二采 4 步 |
| `speed_mode` | 支持该功能的 `MiniMax-H3`、`h3-goldfish`、`h3-singularity` 部署可用 `full`、`normal`、`fast`；各服务器发布状态可能不同 |
| `turbo` | 旧 Turbo 参数依任务模式和部署版本约束步数；不要与显式 `speed_mode` 同时使用，也不要用于固定工作流覆盖 |
| `lora_preset` | 当前本地请求定义列出 `none`、`momo_face`；不要假定旧文档的其他预设仍然可用 |
| `lora_strength` | `0`–`2`，配合已支持的预设使用；默认强度取决于部署，不固定假设为旧版的 `0.8` |

当前本地上游不支持非空 `callback_url` 或 `aigc_watermark: true`。不要加入 `watermark`、`generate_audio`、`seed`、`guidance_scale`、`negative_prompt`、`cfg_scale` 等当前创建请求未定义的字段；不要依赖旧版 `sampling` 对象别名，优先使用上表顶层字段。

## 查询和下载生成结果

创建、续接、二采均返回新的公开任务 ID：

```json
{
  "id": "task_example",
  "status": "queued"
}
```

保存实际返回的 `id`，随后查询：

```bash
curl --fail-with-body "$BASE_URL/v1/videos/task_example" \
  -H "Authorization: Bearer $API_KEY"
```

```json
{
  "id": "task_example",
  "status": "processing",
  "progress": "50%"
}
```

| `status` | 客户端处理 |
| --- | --- |
| `queued` | 排队中，继续轮询 |
| `processing` | 生成中，继续轮询 |
| `succeeded` | 成功，下载结果 |
| `failed` | 失败，停止轮询并读取可用的错误信息 |

建议每 3–5 秒查询一次，并设置客户端等待期限。`progress` 是百分比字符串，历史记录可能省略；失败任务也可能为 `100%`，必须以 `status` 判断结果。上游的 `running` 转为 `processing`，`cancelled` 和 `expired` 转为 `failed`。

成功响应示例：

```json
{
  "id": "task_example",
  "status": "succeeded",
  "progress": "100%",
  "content": {
    "video_url": "https://api.darl.cn/v1/videos/task_example/content"
  }
}
```

使用中转下载接口并携带鉴权：

```bash
curl --fail-with-body -L "$BASE_URL/v1/videos/task_example/content" \
  -H "Authorization: Bearer $API_KEY" \
  --output result.mp4
```

不要按上游格式读取 `task.content.url`。上游新增的 `started_at`、`completed_at`、`progress.elapsed_seconds` 等字段不等于统一查询接口已经输出这些字段；当前中转转换主要提供公开 ID、状态、百分比进度、成片链接和错误。

## 二次采样

**H3 全模型支持二采，包括 `h3-test-model`、`h3-goldfish-dualpass` 和 `h3-singularity-dualpass`。** 目标任务须已成功，且上游仍保留二采所需的 latent 中间数据。模型支持二采与某个历史任务的中间数据是否仍可用是两个条件。

```text
POST /v1/videos/{id}/second-sampling
```

使用目标任务的中转公开 ID。中转锁定原任务渠道，并将其转换为上游任务 ID；请求不需要 `model`，也不需要重新上传生成的 MP4。

```bash
curl --fail-with-body "$BASE_URL/v1/videos/task_example/second-sampling" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary '{
    "target_resolution": "768P",
    "dit_steps": 4,
    "scale": 2.0,
    "redraw": "保真"
  }'
```

| 字段 | 中转统一接口规则 |
| --- | --- |
| `target_resolution` | `480P`、`768P`、`1080P`、`2K`；默认 `768P` |
| `dit_steps` | 整数 1–8；默认 `4`；固定工作流可能进一步要求 4 步 |
| `scale` | 数值 1–4；默认 `2` |
| `redraw` | 默认 `保真`；上游普通二采还定义了 `标准`，具体效果由工作流决定 |

四个字段均可省略，请求体发送 `{}` 即可使用中转默认值。**当前中转会将省略的 `scale` 补为 `2`，不等同于上游的自动计算倍率。** 上游文档虽还列有 `576P`、`720P` 二采目标档位，当前中转二采校验尚不接受这两个值。

成功后返回新的 `id` 和 `status`，对新 ID 使用相同的查询、下载流程。旧资料中“测试模型或一键双采模型不支持独立二采”的限制已被本次全模型支持规则替代。任务未完成或中间数据已清理时，上游可能返回状态冲突，客户端应读取完整错误响应。

## 续接下一段视频

续接复用原任务保存的运动上下文。`h3-nsfw` 和 `h3-nsfw-opt` 的首段默认开启续接准备，无需添加字段；显式传 `false` 会关闭，关闭后无法续接。其他支持续接的模型按各自的首段接口要求设置，例如：

```json
{
  "enable_continuation": true
}
```

上述字段用于其他需要显式开启的模型，添加到完整创建请求中，不能单独作为创建请求提交。补充资料列出的续接模型为 `MiniMax-H3`、`h3-goldfish`、`h3-singularity`、`h3-test-model`。可靠的对接起点是带参考素材的首段；首尾帧模式不用于续接首段。

首段成功后：

```bash
curl --fail-with-body "$BASE_URL/v1/videos/task_example/continue" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary '{
    "content": [{"type": "text", "text": "人物继续向前走，在窗边停下，转头看向窗外。"}],
    "duration": 5,
    "reference_mode": "inherit"
  }'
```

`duration` 在中转续接接口中必须显式提供，按当前上游使用 4–30 秒。`content` 包含本段提示词，可按需要加入新的参考素材；新增素材仍通过中转上传、查询 URL。默认同模型续接，不传 `model`、`resolution` 或 `ratio`。

| `reference_mode` | 行为 |
| --- | --- |
| `inherit` | 默认，继承上一段参考素材；本段新增参考素材不会加入 |
| `append` | 保留已有参考素材并追加本段素材 |
| `replace` | 使用本段素材替换上一段全部参考素材；不提供素材时不保留原素材 |

续接返回新的公开任务 ID，可继续轮询、下载、二采，也可用该 ID 再续接下一段。

本地上游代码另定义了纯文生首段续接、跨模型续接和多分镜自动链等扩展；现有发布记录对这些能力仍有未上线说明，本文不将它们作为已验证的中转能力。全模型二采不意味着所有模型都支持续接。

## 取消任务和查看历史

```bash
curl --fail-with-body -X DELETE "$BASE_URL/v1/videos/task_example" \
  -H "Authorization: Bearer $API_KEY"
```

进行中的任务由上游取消，成功响应示例：

```json
{
  "id": "task_example",
  "action": "cancel",
  "status": "cancelled"
}
```

随后统一查询状态为 `failed`。对已结束任务调用删除，会删除上游任务记录，中转仍保留本地任务和用量记录；后续下载、二采或续接可能因此不可用。任务状态在操作中发生变化时可能返回 `409 task_state_changed`，应先重新查询。

使用创建任务时的同一个 API Key 查询任务记录：

```bash
curl --fail-with-body "$BASE_URL/api/task/token?p=1&page_size=20&status=succeeded" \
  -H "Authorization: Bearer $API_KEY"
```

支持 `status`、`platform`、`action`、`task_id`、`start_timestamp`、`end_timestamp` 筛选。分页记录中的 `id` 是数据库记录 ID，`task_id` 才是用于 `/v1/videos/{id}` 的公开任务 ID。该接口只列出当前 Key 创建的任务。

## 错误处理

文件接口常见错误结构：

```json
{
  "error": {
    "message": "文件不能超过 100 MiB",
    "type": "invalid_request_error",
    "param": "file"
  }
}
```

视频任务处理错误通常为：

```json
{
  "code": "invalid_target_resolution",
  "message": "target_resolution must be 480P, 768P, 1080P, or 2K",
  "data": null
}
```

公共鉴权等错误也可能使用 `error` 对象。查询 HTTP 成功但任务 `status` 为 `failed`，表示生成失败，与查询请求失败不同。

| 情况 | 检查项 |
| --- | --- |
| `400` 或上游参数校验错误 | 模型名、字段类型、素材组合、工作流固定参数 |
| `401`、`403` | 中转 API Key 及其权限 |
| `404` 或 `task_not_exist` | 公开任务 ID、文件 ID、所属账号是否正确 |
| `409` | 任务状态、中间数据是否满足二采或其他操作条件 |
| `413` | 文件是否超过 100 MiB，整体请求是否超过服务限制 |
| `415` | 上传使用 multipart；视频创建、续接和二采用 JSON |
| `429` | 降低频率，稍后重试 |
| `500`、`502`、`503` | 上游可用性、模型依赖或素材存储配置 |

记录请求时间、模型名、公开任务 ID 和完整错误响应，隐去密钥。创建、续接和二采均会新建任务，网络超时后不要无条件重复提交；优先核对任务记录，避免重复生成。

## 与上游原生协议的对应关系

| 客户端使用的中转协议 | 上游原生协议或差异 |
| --- | --- |
| 中转 `/v1/files` 上传后查询 `url` | 上游同名上传接口的 `mm_file://` 机制不用于本对接流程 |
| `POST /v1/videos` | 中转转发到 `/v2/video_generation` |
| 创建响应 `id` | 上游返回 `task_id`，由中转保存映射 |
| `GET /v1/videos/{id}` | 中转查询 `/v2/query/video_generation/{task_id}` 并转换响应 |
| `content.video_url` | 中转生成自己的下载地址，客户端不解析上游 `task.content.url` |
| `POST /v1/videos/{id}/continue` | 中转绑定原渠道并调用上游对应 `/continue` |
| `POST /v1/videos/{id}/second-sampling` | 中转校验参数、绑定原渠道并调用上游对应 `/second-sampling` |
| `GET /api/task/token` | 中转任务记录；不用上游 `/v2/query/video_generation` 列表 |

客户端只保存中转的文件 ID 和公开任务 ID，不需要上游地址或上游 API Key。

## 依据和补充资料

- [中转 MiniMax H3 接口文档](./index.md) 与仓库内的 `docs/minimax-h3-video-api.md`：用于路径和基本流程，旧模型限制及参数差异已按当前代码核对。
- [中转素材文件 API](../seedance/files.md)：素材上传、查询、下载和错误结构的依据；H3 复用同一文件接口。
- 本地补充资料：`/Users/goudan/Documents/minimax-h3/docs/apifox/MiniMax-H3-本地部署版本-接口说明.md`。
- 实现核对：中转的 `controller/file.go`、`router/video-router.go`、`relay/common/relay_utils.go`、`relay/relay_task.go`、`relay/channel/task/hailuo_v2/adaptor.go`；上游的 `api/app.py` 与 `docs/H3-Cross-Model-Continuation.md`。
- 全模型二采依据：服务维护者于 2026-10-03 的最新确认，优先于旧补充资料中的模型排除项；本文未据此声称各环境均已实测。

## H3 NSFW 视频模型

调用说明与示例见 [H3 NSFW 视频生成 API](./h3-nsfw.md)。

提供 `h3-nsfw` 和 `h3-nsfw-opt`：前者保留原提示词，后者自动优化提示词；优化时会处理参考图片，音频和视频仅提供数量，优化失败时沿用原提示词。 优化规则采用 Ref2VA 六段结构，图片作为参考素材处理。 查询的 `progress` 表示采样步数百分比；采样结束时可显示 99，任务成功后显示 100。无法获取新进度时可能保留已有值，应以 `status` 判断任务是否完成。

创建参数接受 `prompt`、`seconds` / `duration`、`resolution` / `size`、`aspect_ratio` / `ratio`、`reference_images` / `images`、`reference_video` / `reference_videos`、`reference_audio`、`metadata` 或原生 `content`；`enable_continuation` 默认开启；显式传 `false` 可关闭。支持 768P 多参考首采、查询、下载、二采和续接。下载时使用查询结果的相对路径 `video_url` 并拼接当前网关地址；返回的绝对地址取决于网关的对外地址配置。

二采与续接分别使用 `POST /v1/videos/{id}/second-sampling` 和 `POST /v1/videos/{id}/continue`。每次生成、二采和续接各返回独立任务。续接只支持首段相同模型；二采必须等首段成功并保留所需数据。

二采省略 `scale` 时，按源与目标尺寸自动计算。768P 首采后二采默认目标仍为 768P，自动倍率为 1；要提升分辨率可将 `target_resolution` 设为 `1080P` 或 `2K`。显式指定 `scale` 会覆盖自动倍率。上文通用默认 `scale=2` 的说明适用于其他渠道。
