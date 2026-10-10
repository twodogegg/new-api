# RunningHub 素材上传接口

适用于 `runninghub-h3@1.2.1`，同时支持 `runninghub-minimax-h3` 与 `minimax-h3-flash`。网关须支持任务插件原生路由的 `bodyTypes` 声明。

## 调用流程

1. 使用网关 API key 上传图片、音频或视频，取得网关素材 `id`。
2. 把素材 `id` 填入创建视频的 `reference_images`、`reference_audio` 或 `reference_video`。
3. 使用现有 `/v1/videos` 查询与下载生成结果。

供应商密钥由网关渠道保管。平台只需要网关 API key，无需保存 RunningHub 密钥。

## 上传素材

`POST https://api.darl.cn/runninghub/v1/uploads`

鉴权：`Authorization: Bearer YOUR_GATEWAY_API_KEY`。请求体：`multipart/form-data`。每次上传一个文件，不手动设置 multipart 的 `Content-Type`。

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `model` | 是 | `runninghub-minimax-h3` 或 `minimax-h3-flash`，用于校验模型权限与选择 RunningHub 渠道 |
| `file` | 是 | 图片、音频或视频的本地文件内容 |

不接受客户端供应商密钥、上游地址、渠道 ID 或 `webappId`。单文件大小受 `MAX_FILE_DOWNLOAD_MB` 限制（默认 64 MiB），同时受网关请求体和反向代理限制，上游支持的格式与限制仍由 RunningHub 校验。

```bash
curl 'https://api.darl.cn/runninghub/v1/uploads' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -F 'model=runninghub-minimax-h3' \
  -F 'file=@./角色参考图.jpg'
```

音频和视频使用同一接口，将文件路径替换为 `./参考音频.mp3` 或 `./参考视频.mp4`。

### 成功响应

```json
{
  "id": "task_EXAMPLE_IMAGE_UPLOAD",
  "object": "runninghub.upload",
  "filename": "角色参考图.jpg",
  "media_type": "image"
}
```

`id` 是网关素材引用，不是 RunningHub 内部文件名；调用方原样保存并传入下一步。`media_type` 为 `image`、`audio` 或 `video`。HTTP 成功且返回有效 `id` 后，才创建视频。

## 使用上传素材创建视频

```bash
curl 'https://api.darl.cn/v1/videos' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "runninghub-minimax-h3",
    "prompt": "<Picture 1> 中的人物走进 <Picture 2> 中的场景",
    "seconds": 4,
    "megapixels": 0.2,
    "aspect_ratio": "16:9",
    "upscale": 1,
    "reference_images": ["task_EXAMPLE_PERSON_UPLOAD", "task_EXAMPLE_SCENE_UPLOAD"],
    "reference_audio": ["task_EXAMPLE_AUDIO_UPLOAD"],
    "reference_video": "task_EXAMPLE_VIDEO_UPLOAD"
  }'
```

| 参数 | 对应素材 | 数量 |
| --- | --- | --- |
| `reference_images` | 图片上传返回的 `id` | 最多 6 个，依次对应 `<Picture 1>` 至 `<Picture 6>` |
| `reference_audio` | 音频上传返回的 `id` | 最多 3 个 |
| `reference_video` | 视频上传返回的 `id` | 最多 1 个 |

`minimax-h3-flash` 支持最多 9 张图片，并通过 `reference_videos` 数组接收最多 3 段视频；音频仍最多 3 段，详见 [Flash 模型说明](./runninghub-flash.md)。

不需要的素材参数可以省略。原有直接传 RunningHub `fileName` 的调用继续支持；使用网关素材 `id` 才能由网关核对素材归属并固定上传渠道。

## 渠道与素材归属

- 素材只允许上传用户本人使用，不能使用其他用户的素材 `id`。
- 网关根据素材记录固定生成渠道，多个素材必须来自同一渠道。
- 素材类型须与引用字段一致，图片引用不能使用音频上传的 `id`。
- 上传渠道停用或供应商密钥变更后，不能把旧素材自动转到其他账号；应重新上传。
- 多密钥渠道必须保证素材上传与生成使用相同密钥；无法满足时拒绝，不跨账号重试。素材调用推荐单密钥渠道。

## 计费与错误

素材上传不产生视频生成秒数，按当前 `0.06 美元/秒` 配置收取的视频生成费用为 0。创建视频仍按提交时长收费：4 秒为 0.24 美元，再应用分组倍率。

无效请求、缺少文件、空文件、未知字段或类型不匹配应在发送生成请求前拒绝。未鉴权或令牌无效由现有网关鉴权拒绝；无模型权限、无可用渠道、素材归属错误或跨渠道混用均不得调用供应商生成接口。上游上传失败不返回可用素材 `id`，错误响应不包含供应商密钥。

视频生成的完整参数、查询与下载接口见 [RunningHub MiniMax H3](./runninghub.md)。
