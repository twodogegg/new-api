# MiniMax H3 Flash

模型名称：`minimax-h3-flash`。与 [MiniMax H3](./h3.md) 共用统一视频接口，参考素材同样使用公网 URL。原模型继续提供。

## 上传与创建

先上传素材并取回公网 URL，字段与限制见 [素材文件 API](../seedance/files.md)：

```bash
curl 'https://api.darl.cn/v1/files' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -F 'file=@./角色参考图.jpg'

curl 'https://api.darl.cn/v1/files/YOUR_FILE_ID' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY'
```

把第二个响应里的 `url` 放入下面的参考数组：

```bash
curl 'https://api.darl.cn/v1/videos' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "minimax-h3-flash",
    "prompt": "<Picture 1> 中的人物在花园散步。",
    "seconds": 4,
    "resolution": "480",
    "aspect_ratio": "9:16",
    "reference_images": ["https://media.example.com/reference.jpg"]
  }'
```

| 字段 | 默认值 | 约束 |
| --- | --- | --- |
| `model` | — | 必填，`minimax-h3-flash` |
| `prompt` | — | 必填，非空字符串 |
| `seconds` | `10` | 整数，4–15 秒；也接受数字字符串 |
| `resolution` | `"480"` | 支持 `"480"`、`"768"` 或 `"480P"`、`"768P"`，短边分别为 480、768 像素 |
| `aspect_ratio` | `9:16` | 只支持 `16:9`、`9:16` |
| `reference_images` | `[]` | 最多 9 个图片 URL，按顺序对应提示词中的 `<Picture N>` |
| `reference_audio` | `[]` | 最多 3 个音频 URL |
| `reference_videos` | `[]` | 最多 3 个视频 URL |
| `reference_video` | 空 | 兼容单个视频 URL，与 `reference_videos` 互斥 |

创建仅接受 JSON。参考 URL 须能被公网直接下载，不支持本地路径或 base64。不接受 `megapixels`、`upscale` 或其他未列出的字段。

视频按 24 帧/秒生成，帧数向上对齐到模型支持的 `17n + 5` 格式，因此实际视频时长可能略长于请求的秒数。计费用量按请求的 `seconds` 记录。

也接受 H3 原生请求体：`content` 数组承载提示词与参考素材，`duration` 代替 `seconds`，`ratio` 代替 `aspect_ratio`，`resolution` 可写 `"480P"`。`content` 与扁平的 `reference_*` 字段不能混用；`first_frame`、`last_frame` 角色不支持。字段对照见 [MiniMax H3](./h3#h3-原生请求体)。

也接受 `size`、`images` 和 `metadata.reference_video` / `metadata.reference_audio` 格式，限制和互斥规则见 [MiniMax H3](./h3#创建视频)。

## 提示词自动优化

将 `model` 改为 `minimax-h3-flash-optimized`，即可使用 Flash 的提示词优化版。它与 `minimax-h3-flash` 共用工作流，提交前由渠道配置的提示词优化器改写 `prompt`。分辨率支持 `480` 或 `768`。

渠道需要同时支持 `minimax-h3-flash-optimized`，并将它加入已启用的提示词优化器的模型名单。优化器可复用 `minimax-h3-optimized` 的对话模型、密钥和系统提示词；仅更换请求模型名不会自动启用优化。

```json
{
  "model": "minimax-h3-flash-optimized",
  "prompt": "<Picture 1> 中的人物在花园散步。",
  "seconds": 4,
  "reference_images": ["https://media.example.com/reference.jpg"]
}
```

优化只改写提示词，参考素材、时长、分辨率和比例保持不变；优化失败时保留原文继续生成。未启用优化或未匹配模型名单时，按普通 Flash 请求处理。只获取优化后的提示词、不创建视频任务时，可使用 [提示词优化接口](./h3)，`model` 同样传 `minimax-h3-flash-optimized`。

## 查询与下载

使用创建返回的网关任务 ID：

```bash
curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY'
curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID/content' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -o result.mp4
```

状态为 `queued`、`in_progress`、`completed` 或 `failed`。建议每 5 秒查询一次。完成后 `video_url` 为网关相对下载路径，下载同样需要 API key。

## 取消生成

排队中或进行中的任务可以取消，取消后预扣额度自动退回：

```bash
curl -X DELETE 'https://api.darl.cn/v1/videos/YOUR_TASK_ID' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY'
```

成功返回 `{"id":"YOUR_TASK_ID","action":"cancel","status":"cancelled"}`，任务状态变为 `cancelled`（查询接口显示 `failed` 且失败原因为 `cancelled by user`）。已结束的任务返回 409 `task_already_finished`。
