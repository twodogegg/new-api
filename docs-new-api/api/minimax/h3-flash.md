# MiniMax H3 Flash

模型名称：`minimax-h3-flash`。与 [MiniMax H3](./h3.md) 共用统一视频接口及 [H3 素材上传接口](./h3-video-assets.md)。原模型继续提供。

## 上传与创建

```bash
curl 'https://api.darl.cn/v1/h3-video-assets' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -F 'model=minimax-h3-flash' \
  -F 'file=@./角色参考图.jpg'
```

上传返回 `{"id":"task_EXAMPLE_UPLOAD","object":"video.asset","filename":"角色参考图.jpg","media_type":"image"}`。把返回的 `id` 放入下面的参考数组。

```bash
curl 'https://api.darl.cn/v1/videos' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "minimax-h3-flash",
    "prompt": "<Picture 1> 中的人物在花园散步。",
    "seconds": 4,
    "resolution": "768",
    "aspect_ratio": "9:16",
    "reference_images": ["task_EXAMPLE_UPLOAD"]
  }'
```

| 字段 | 默认值 | 约束 |
| --- | --- | --- |
| `model` | — | 必填，`minimax-h3-flash` |
| `prompt` | — | 必填，非空字符串 |
| `seconds` | `10` | 整数，4–15 秒；也接受数字字符串 |
| `resolution` | `"768"` | 字符串，只能为 `"480"` 或 `"768"`，表示最终视频短边像素 |
| `aspect_ratio` | `9:16` | 只支持 `16:9`、`9:16` |
| `reference_images` | `[]` | 最多 9 个图片素材 ID，按顺序对应提示词中的 `<Picture N>` |
| `reference_audio` | `[]` | 最多 3 个音频素材 ID |
| `reference_videos` | `[]` | 最多 3 个视频素材 ID |
| `reference_video` | 空 | 兼容单个视频素材 ID，与 `reference_videos` 互斥 |
| `instance_type` | `default` | 可选，`default`、`plus`、`ultra` |
| `use_personal_queue` | `false` | 可选，布尔值 |

创建仅接受 JSON。素材须先上传，不支持参考 URL 或本地路径。不接受 `megapixels`、`upscale` 或其他未列出的字段。

## 查询、下载与价格

使用创建返回的网关任务 ID：

```bash
curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY'
curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID/content' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -o result.mp4
```

状态为 `queued`、`in_progress`、`completed` 或 `failed`。建议每 5 秒查询一次。完成后 `video_url` 为网关相对下载路径，下载同样需要 API key。

价格 **0.06 美元/秒**，4 秒 **0.24 美元**，再应用分组倍率。按提交的视频时长预扣并结算，失败走退款流程。上传不计视频秒数。
