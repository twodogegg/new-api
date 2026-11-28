# H3 NSFW 视频生成 API

本页描述独立视频服务的接入方式。RunningHub 渠道也可配置 `h3-nsfw` 和 `h3-nsfw-opt`，使用独立的工作流并输出经过插帧的视频；优化版在生成前由渠道提示词优化器改写提示词，优化失败时请求失败，不创建视频任务。创建参数见 [MiniMax H3](./h3.md)。RunningHub 接受 `480`、`768`、`480P`、`768P`，统一按 `480P` 档生成，不支持本页的独立二次采样和视频续接接口。实际能力由所选渠道决定。

使用 `h3-nsfw` 或 `h3-nsfw-opt` 生成视频。两者支持文字和参考图片、视频、音频输入，以及独立二次采样和视频续接。

`h3-nsfw` 原样使用提示词；`h3-nsfw-opt` 在生成前自动优化提示词。优化时会处理参考图片，视频和音频只提供素材数量；优化结果缺少必要字段时会尝试备用服务，均失败时沿用原提示词继续生成。优化规则采用 Ref2VA 六段结构，图片作为参考素材处理；已创建任务不受规则调整影响。

使用 `DELETE /v1/videos/{id}` 取消排队中或正在处理的视频任务，`id` 为创建响应返回的任务 ID。任务已结束时不能按取消处理。

## 接入信息

| 项目 | 值 |
| --- | --- |
| 基础地址 | `http://99.82.217.53:28494` |
| 模型名称 | `h3-nsfw`（原提示词）、`h3-nsfw-opt`（自动优化） |
| 鉴权 | `Authorization: Bearer <NEW_API_KEY>` |
| 请求格式 | 视频任务使用 JSON；本地素材上传使用 multipart/form-data |
| 任务模式 | 异步提交、轮询结果、下载视频 |

以下示例使用环境变量保存密钥，使用前请在自己的环境中设置 `NEW_API_KEY`。任务 ID 是接口返回的 `task_*`，文件 ID 是上传返回的 `file_*`。

```bash
export BASE_URL='http://99.82.217.53:28494'
export NEW_API_KEY='替换为你的 New API 令牌'
```

### 接口一览

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `POST` | `/v1/files` | 上传本地素材 |
| `GET` | `/v1/files/{file_id}` | 查询素材地址 |
| `POST` | `/v1/videos` | 创建视频任务 |
| `GET` | `/v1/videos/{task_id}` | 查询任务 |
| `GET` | `/v1/videos/{task_id}/content` | 下载视频 |
| `POST` | `/v1/videos/{task_id}/second-sampling` | 发起独立二采 |
| `POST` | `/v1/videos/{task_id}/continue` | 发起视频续接 |

## 1. 上传参考素材

如果素材已有上游服务可访问的 HTTP 或 HTTPS 地址，可以直接用于创建请求。本地文件先上传并查询地址：

```bash
curl -X POST "$BASE_URL/v1/files" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'file=@./reference.jpg' \
  -F 'purpose=vision'
```

响应示例：

```json
{
  "id": "file_example",
  "object": "file",
  "filename": "reference.jpg"
}
```

查询文件：

```bash
curl "$BASE_URL/v1/files/file_example" \
  -H "Authorization: Bearer $NEW_API_KEY"
```

将查询结果中的 `url` 填入视频请求，不能直接传 `file_id`、本地路径或 Base64。返回地址必须能被视频服务访问。当前部署如果返回的地址以 `http://localhost:3000` 开头，请将这部分替换为上述 `BASE_URL`，保留原路径和查询参数。素材地址可能允许持有地址的人访问，请妥善保管。

参考素材限制：最多 9 张图片、3 段视频、3 段音频，全部素材合计最多 12 项；参考音频不能作为唯一素材。图片文件不超过 30 MiB，宽高各为 256–5760 像素，宽高比为 0.4–2.5；参考视频不超过 50 MiB、音频不超过 15 MiB，单段时长为 2–15 秒，参考视频总时长及参考音频总时长分别不超过 15 秒。

## 2. 创建视频

```text
POST /v1/videos
```

图生视频示例：

```bash
curl -X POST "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "h3-nsfw",
    "prompt": "<Picture 1> 中的人物自然转头并微笑，镜头缓慢推进。",
    "seconds": 4,
    "resolution": "768",
    "aspect_ratio": "9:16",
    "reference_images": ["https://media.example.com/reference.jpg"]
  }'
```

首段默认开启续接准备，无需填写 `enable_continuation`。如果明确不需要后续续接，可传 `"enable_continuation": false`。把示例 URL 替换成实际素材地址。只传提示词可创建文生视频；使用图片、视频或音频时，可在提示词中按顺序用 `<Picture 1>`、`<Video 1>`、`<Audio 1>` 指代参考素材。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 必填，`h3-nsfw` 或 `h3-nsfw-opt` |
| `prompt` | string | 必填，非空提示词 |
| `seconds` | integer | 视频时长，4–15 秒；默认 10 |
| `resolution` | string | 首采短边档位：`480`、`768`、`1080`；也可写成 `480P`、`768P`、`1080P`；默认 `480` |
| `aspect_ratio` | string | `16:9` 或 `9:16`；默认 `16:9` |
| `reference_images` | string[] | 参考图片 URL，最多 9 个 |
| `reference_videos` | string[] | 参考视频 URL，最多 3 个 |
| `reference_audio` | string[] | 参考音频 URL，最多 3 个 |
| `enable_continuation` | boolean | 默认 `true`，保存后续续接所需数据；显式设为 `false` 可关闭 |

也可用 `duration` 代替 `seconds`、`ratio` 代替 `aspect_ratio`、`size` 代替 `resolution`、`images` 代替 `reference_images`；同义字段不要同时传入。单个视频也可使用 `reference_video`。支持原生 `content` 数组，但不能与上述参考素材字段混用。本模型将图片作为参考素材使用，不提供首帧或尾帧角色。

兼容已有 H3 客户端：`seconds` 和 `duration` 可以同时传入，数值必须相等；可通过 `metadata.reference_video`、`metadata.reference_audio` 传入 URL 数组。

```json
{
  "model": "h3-nsfw",
  "prompt": "<Picture 1> 中的人物缓慢转头。",
  "seconds": 5,
  "duration": 5,
  "size": "768P",
  "ratio": "9:16",
  "images": ["https://media.example.com/reference.jpg"],
  "metadata": {
    "reference_video": ["https://media.example.com/reference.mp4"],
    "reference_audio": ["https://media.example.com/reference.mp3"]
  }
}
```

响应示例：

```json
{
  "id": "task_example",
  "status": "queued"
}
```

保存返回的 `id`，后续查询、二采和续接均使用它。

## 3. 查询和下载

```bash
curl "$BASE_URL/v1/videos/task_example" \
  -H "Authorization: Bearer $NEW_API_KEY"
```

成功响应示例：

```json
{
  "id": "task_example",
  "object": "video",
  "model": "h3-nsfw",
  "status": "succeeded",
  "progress": 100,
  "video_url": "/v1/videos/task_example/content"
}
```

常见状态包括 `queued`（排队）、`processing`（处理中）、`succeeded`（成功）、`failed`（失败）和 `cancelled`（已取消）。建议间隔约 5 秒查询；失败时查看响应中的 `error`。

任务成功后，通过相对 `video_url` 拼接当前基础地址下载，并携带同一个令牌。不要依赖响应中可能出现的 `localhost` 绝对地址。

```bash
curl "$BASE_URL/v1/videos/task_example/content" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -o result.mp4
```

查询响应的 `progress` 是 0–100 的数字。生成中它表示采样步数进度；采样结束后可能显示 99，直到任务成功才显示 100。初始化或暂时无法获取采样进度时，进度可能保持在已有值，判断完成请以 `status` 为准。

## 4. 独立二次采样

首采成功并保留潜变量后，可提交独立二采任务。例如，768P 首采升至 1080P：

```bash
curl -X POST "$BASE_URL/v1/videos/task_example/second-sampling" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "target_resolution": "1080P",
    "dit_steps": 4,
    "redraw": "保真"
  }'
```

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `target_resolution` | `768P` | `480P`、`768P`、`1080P`、`2K`；不能低于首采分辨率 |
| `dit_steps` | `4` | 二采步数，1–8 |
| `redraw` | `保真` | `保真` 或 `标准` |
| `scale` | 自动计算 | 可选，1.0–4.0；显式提供会覆盖按目标尺寸计算的倍率 |

例如首采 768P、二采目标仍为 768P 时，自动倍率为 1，执行重采样；选择 1080P 或 2K 才会提高分辨率。实际尺寸会按模型要求对齐。高分辨率会增加显存和处理时间。

成功提交后返回新的 `id`。使用第 3 节的方法查询并下载二采结果，不要覆盖或替换首采任务 ID。

## 5. 视频续接

首段默认保存续接数据，等待首段成功后，使用首段任务 ID 提交。显式关闭续接的任务无法使用此功能；修改默认值前未保存续接数据的旧任务也无法续接。

```bash
curl -X POST "$BASE_URL/v1/videos/task_example/continue" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "content": [
      {"type": "text", "text": "人物继续微笑，目光转向镜头。"}
    ],
    "duration": 4,
    "reference_mode": "inherit"
  }'
```

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `content` | 是 | 至少一项非空 `text`，也可加入参考素材 |
| `duration` | 是 | 本段目标时长，4–30 秒 |
| `reference_mode` | 否 | `inherit` 继承、`append` 追加、`replace` 替换参考素材；默认 `inherit` |

`reference_mode` 决定本段续接如何使用上一段的参考图片、视频和音频：

- `inherit`（默认）：继承上一段的参考素材，续接时只需提供新的提示词；本次提供的新参考素材不会加入。
- `append`：保留上一段的参考素材，并追加本次 `content` 中提供的新参考素材。
- `replace`：使用本次 `content` 中提供的参考素材替换上一段的全部参考素材；不提供素材时不保留原参考素材。

例如：上一段使用人物参考图，希望续接时加入一张场景图，可使用：

```json
{
  "content": [
    {"type": "text", "text": "人物走入新的场景。"},
    {"type": "image_url", "image_url": {"url": "https://media.example.com/scene.jpg"}, "role": "reference_image"}
  ],
  "duration": 4,
  "reference_mode": "append"
}
```

参考素材的数量、格式和音频限制仍适用。素材管理方式不改变续接使用的上一段运动上下文。

续接沿用首段模型，返回新的任务 `id`。查询和下载方法与首采相同；如需再次续接，使用上一段返回的任务 ID。各段是独立的视频文件。

## 6. 错误处理

请求可能返回 HTTP 错误，或任务在排队后进入 `failed`。根据响应中的错误信息排查：

| 情况 | 检查项 |
| --- | --- |
| 401 / 403 | 令牌、所属分组及模型权限 |
| 400 / 422 | 模型名、字段、素材 URL、时长、分辨率或素材限制 |
| 404 | 文件或任务 ID 是否正确、是否属于当前用户 |
| 409 | 首段是否成功、是否启用续接、所需潜变量是否仍存在 |
| 任务失败 | 查询返回的 `error`；可检查显存、工作流节点与素材是否可访问 |

请求级错误返回非 2xx 状态码。视频任务请求的错误响应包含 `error.message` 和 `error.code`；为兼容已有调用方，部分响应也保留顶层 `code`、`message`。内存限流返回 HTTP 503，错误码为 `system_memory_overloaded`。异步任务的失败原因位于查询结果的 `error.message`。
