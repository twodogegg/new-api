# H3 视频素材上传

适用于 `minimax-h3-standard` 和 `minimax-h3-flash`。上传图片、音频或视频后，用返回的素材 ID 创建视频。

## 请求

`POST https://api.darl.cn/v1/h3-video-assets`

鉴权：`Authorization: Bearer YOUR_GATEWAY_API_KEY`。请求体为 `multipart/form-data`，每次一个非空文件。不要手动设置 Content-Type，由客户端生成 boundary。

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `model` | 是 | `minimax-h3-standard` 或 `minimax-h3-flash`，用于模型权限校验和渠道选择 |
| `file` | 是 | 本地图片、音频或视频文件内容 |

不接受其他表单字段。单文件大小受 `MAX_FILE_DOWNLOAD_MB` 配置限制（默认 64 MiB），同时受请求体上限、反向代理及实际媒体格式校验限制。

```bash
curl 'https://api.darl.cn/v1/h3-video-assets' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -F 'model=minimax-h3-standard' \
  -F 'file=@./角色参考图.jpg'
```

音频与视频使用同一接口，把文件路径替换为 `./参考音频.mp3` 或 `./参考视频.mp4`。

## 成功响应

```json
{
  "id": "task_EXAMPLE_UPLOAD",
  "object": "video.asset",
  "filename": "角色参考图.jpg",
  "media_type": "image"
}
```

保存 `id` 原样使用。`media_type` 为 `image`、`audio` 或 `video`。

| 视频参数 | 类型 | minimax-h3-standard | minimax-h3-flash |
| --- | --- | --- | --- |
| `reference_images` | 图片 ID 数组 | 最多 6 个 | 最多 9 个 |
| `reference_audio` | 音频 ID 数组 | 最多 3 个 | 最多 3 个 |
| `reference_video` | 单个视频 ID | 最多 1 个 | 兼容单个，与数组互斥 |
| `reference_videos` | 视频 ID 数组 | 不支持 | 最多 3 个 |

## 素材约束与费用

- 仅允许上传用户本人引用素材，类型须与字段匹配。
- 多个素材须来自同一渠道；渠道不可用或密钥变更后须重新上传。
- 同一用户在同一渠道上传的素材可用于上述两个模型。
- 不支持把 URL 或本地路径直接放入创建视频的参考字段。
- 上传不产生视频秒数；当前 0.06 美元/秒价格配置下生成费用为 0。

无效参数、空文件、未知字段或素材类型/归属不匹配会被拒绝；未鉴权返回 401，非 multipart 请求返回 415，上游上传失败不返回可用素材 ID。视频创建的完整参数和错误状态见 [MiniMax H3](./h3.md) 与 [Flash](./h3-flash.md)。
