# 网关 H3 视频 API 参考

所有请求使用 `Authorization: Bearer $NEWAPI_VIDEO_KEY`（网关 `sk-` 令牌）。`NEWAPI_BASE_URL` 是网关根地址。当前对外文档：<https://5efxw3glih.apifox.cn/>（基础地址 `https://newapi.myaigf.cfd`）；换站先回读文档与 `GET /v1/models`。

## 端点

| 操作 | 方法与路径 |
| --- | --- |
| 创建任务 | `POST /v1/videos`，仅 `application/json` |
| 查询任务 | `GET /v1/videos/{id}`，`{id}` 为网关返回的任务 ID |
| 下载 MP4 | `GET /v1/videos/{id}/content` |
| 取消任务 | `DELETE /v1/videos/{id}`，仅本地 H3 的排队中/生成中任务 |
| 视频续接 | `POST /local-h3/v1/videos/{id}/continue`，创建新的公开任务 ID |
| 独立二次采样 | `POST /local-h3/v1/videos/{id}/second-sampling`，创建新的公开任务 ID |
| RunningHub 素材上传 | `POST /runninghub/v1/h3/assets`，multipart 字段 `file` |

续接和二采也接受不带插件前缀的 `/v1/videos/{id}/continue`、`/v1/videos/{id}/second-sampling`；同一部署两种写法都注册在路由上。CLI 默认用带前缀的插件路径。

## 模型

| 模型 | 上游 | 分组 | 时长 | 首采分辨率 | 画幅 | 续接 / 二采 / 取消 |
| --- | --- | --- | --- | --- | --- | --- |
| `h3-nsfw` | 本地部署 H3 | vip | 4–15 秒，默认 10 | `480P`、`768P` | `16:9`、`9:16` | 支持 |
| `h3-nsfw-opt` | 本地部署 H3（提交前优化提示词） | vip | 同上 | 同上 | 同上 | 支持 |
| `minimax-h3-flash` | RunningHub Flash | default、vip | 4–15 秒，默认 5 | `480P`、`768P` | `16:9`、`9:16`；有参考素材时可 `adaptive`，另支持 `21:9`、`4:3`、`1:1`、`3:4` | 不支持 |

- 都不接受首帧/尾帧；本地 H3 把图片一律当作参考素材。
- `h3-nsfw-opt` 优化时会处理参考图片，视频和音频只统计数量；优化失败时沿用原提示词继续生成。
- 其他部署可能启用别的 H3 模型名（例如 `minimax-h3-standard`），以该站 `GET /v1/models` 和文档为准；模型名不可跨站套用。

## 创建任务

```json
{
  "model": "h3-nsfw",
  "prompt": "<Picture 1> 中的人物自然转头，镜头缓慢推进。",
  "seconds": 5,
  "size": "768P",
  "ratio": "9:16",
  "images": ["https://media.example.com/reference.jpg"],
  "metadata": {
    "reference_video": ["https://media.example.com/clip.mp4"],
    "reference_audio": ["https://media.example.com/voice.mp3"]
  }
}
```

| 字段 | 必填 | 规则 |
| --- | --- | --- |
| `model` | 是 | 上表中的模型名 |
| `prompt` | 是 | 非空字符串 |
| `seconds` | 否 | 整数 4–15；省略时本地 H3 按 10、RunningHub 按 5 |
| `size` | 否 | `480P` / `768P`（也接受 `480` / `768`）；本地 H3 默认 480、RunningHub 默认 480P；`1080P` 首采不可用 |
| `ratio` | 否 | 本地 H3 仅 `16:9` / `9:16`，默认 `16:9`；RunningHub 另支持 `21:9`、`4:3`、`1:1`、`3:4`、`adaptive`。纯文生不能用 `adaptive` |
| `images` | 否 | 参考图片，最多 9 个；本地 H3 只能公网 URL，RunningHub 还接受 `api/…` 文件名 |
| `metadata.reference_video` | 否 | 参考视频，最多 3 个 |
| `metadata.reference_audio` | 否 | 参考音频，最多 3 个，且不能作为唯一素材 |
| `enable_continuation` | 否 | 仅本地 H3；默认 `true`，显式 `false` 后该任务不能续接 |

同义字段（任选一种，不要混用）：

| 统一文档写法 | 同义字段 |
| --- | --- |
| `seconds` | `duration`（数值必须相同，不能与 `seconds` 冲突） |
| `size` | `resolution` |
| `ratio` | `aspect_ratio` |
| `images` | `reference_images` |
| `metadata.reference_video` / `metadata.reference_audio` | `reference_video`（单个）/ `reference_videos`（数组）/ `reference_audio` |

也支持 H3 原生 `content` 数组（`{"type":"text","text":...}`、`image_url`、`video_url`、`audio_url`，媒体项需要 `role: reference_image|reference_video|reference_audio`）；`content` 不能与其他参考素材字段同时使用。

## 参考素材

- 本地 H3：上游自行下载，只接受公网 `http(s)` URL；不接受本地路径、`file_*` ID、`mm_file://`、`asset://`、Base64。
- RunningHub：公网 URL 或 `POST /runninghub/v1/h3/assets` 返回的 `fileName`。

上传：

```bash
curl -X POST "$NEWAPI_BASE_URL/runninghub/v1/h3/assets" \
  -H "Authorization: Bearer $NEWAPI_VIDEO_KEY" \
  -F 'file=@./reference.jpg'
```

响应含 `id`（等于 `fileName`，形如 `api/…`）、`fileName`、`type`、`size`、`expires_in: 86400`；有效期 86400 秒，过期后需重新上传。上传句柄只对 RunningHub 模型有效。

若部署也开放平台文件接口（`POST /v1/files` + `GET /v1/files/{file_id}` 取 `url`），可用于生成公网地址；当前对外文档不把它当作通用上传接口，使用前先确认该站是否支持。

## 视频续接

首段必须是**已成功的本地 H3 任务**，模型与原任务一致，且首段没有关闭续接。请求体只接受下列字段：

```json
{
  "model": "h3-nsfw",
  "prompt": "紧接上一段，人物继续微笑，目光转向镜头。",
  "seconds": 4,
  "reference_mode": "inherit",
  "images": [],
  "metadata": {"reference_video": [], "reference_audio": []}
}
```

| 字段 | 必填 | 规则 |
| --- | --- | --- |
| `model` | 是 | 必须与原任务一致 |
| `prompt` | 是 | 本段提示词 |
| `seconds` | 是 | 整数 4–30 |
| `reference_mode` | 否 | `inherit`（默认）/ `append` / `replace` |
| `images` | 否 | 最多 9 个，仅公网 URL |
| `metadata.reference_video` / `metadata.reference_audio` | 否 | 各最多 3 个；音频需与图片或视频配对 |

`reference_mode` 行为：

| 值 | 参考素材 |
| --- | --- |
| `inherit` | 继承上一段素材；本段新提供的素材不会加入 |
| `append` | 保留上一段素材并追加本段素材 |
| `replace` | 只用本段素材；不提供素材时不再保留原素材 |

续接不接受首尾帧。返回新任务 ID，查询与下载方式与首采相同；各段是独立视频文件。

## 独立二次采样

只接受已成功的本地 H3 任务，`latent` 必须仍保留；目标分辨率不能低于首采。

```json
{"model": "h3-nsfw", "size": "1080P", "dit_steps": 4, "redraw": "保真"}
```

| 字段 | 默认 | 规则 |
| --- | --- | --- |
| `model` | — | 必填，与原任务一致 |
| `size` | `768P` | `480P` / `720P` / `768P` / `1080P` |
| `dit_steps` | `4` | 整数 1–8 |
| `scale` | 自动计算 | 1–4；显式提供会覆盖按目标尺寸计算的倍率 |
| `redraw` | `保真` | `保真` 或 `标准` |

## 取消

`DELETE /v1/videos/{id}` 只对本地 H3 的 `queued` / `processing` 任务有效，成功返回 `{"id":"task_…","status":"cancelled"}`。**主动取消不退款**；已结束任务不能取消。取消状态未确认时先查询，避免重复提交。

## 状态与排错

`GET /v1/videos/{id}` 关键字段：`id`、`model`、`status`、`progress`（0–100）、`video_url`（成功后为 `/v1/videos/{id}/content`）、失败时的 `error`。

| 状态 | 说明 |
| --- | --- |
| `queued` | 排队 |
| `processing` | 生成中；进度可能停在 99 直到成功 |
| `succeeded` | 成功，可下载 |
| `failed` / `cancelled` | 结束但不成功，读 `error` |

| HTTP | 检查项 |
| --- | --- |
| 401 / 403 | 令牌、分组、模型权限 |
| 400 / 422 | 模型名、字段拼写、素材 URL、时长/分辨率/画幅取值、素材数量 |
| 404 | 任务或文件 ID 是否存在且属于当前账号 |
| 409 | 首段是否成功、是否开启续接、latent 是否仍存在 |
| 503 | `system_memory_overloaded`，内存限流，稍后重试 |

常见请求级错误：`prompt is required`、`seconds must be an integer between 4 and 15`、`resolution 1080P is not supported`、`aspect_ratio must be 16:9 or 9:16`、`Use size or resolution, not both`、`Use content or images, not both`、`The model must match the origin task`。异步任务失败读查询结果的 `error.message`。

## 与直连部署的对照

| 项目 | 直连 H3（h3-local-video） | 网关（本 Skill） |
| --- | --- | --- |
| 基址 / 鉴权 | `H3_API_BASE_URL` + `H3_API_KEY` | `NEWAPI_BASE_URL` + `NEWAPI_VIDEO_KEY` |
| 创建 | `POST /v2/video_generation` | `POST /v1/videos` |
| 查询 | `GET /v2/query/video_generation/{task_id}` | `GET /v1/videos/{id}` |
| 素材引用 | `mm_file://{file_id}` 可用 | 必须公网 URL（RunningHub 另可用上传 `fileName`） |
| 任务 ID | 上游任务 ID | 网关任务 ID，续接/二采返回新 ID |
| 多分镜聚合 | `POST /v2/video_generation/storyboard-chain` | 无对应路由 |
