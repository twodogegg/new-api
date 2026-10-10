# MiniMax H3 Flash（RunningHub）

模型名：`minimax-h3-flash`。该模型通过 RunningHub 工作流 `2108950814713798657` 接入，使用供应商 V2 提交协议。原模型 `runninghub-minimax-h3` 继续保留，两者参数与工作流独立。

## 上传素材

使用网关 API key 上传，每次一个文件：

```bash
curl 'https://api.darl.cn/runninghub/v1/uploads' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -F 'model=minimax-h3-flash' \
  -F 'file=@./角色参考图.jpg'
```

音频、视频使用同一接口，替换文件路径即可。支持 FLAC 音频。保存返回的 `id`（例如 `task_EXAMPLE_UPLOAD`）；供应商密钥由网关渠道保管。

```json
{"id":"task_EXAMPLE_UPLOAD","object":"runninghub.upload","filename":"角色参考图.jpg","media_type":"image"}
```

网关上传与素材归属说明见 [RunningHub 素材上传接口](./runninghub-uploads.md)。不同渠道素材不能混用，供应商密钥变更后需重新上传。原模型上传的素材若属于本人、同一渠道及同一供应商密钥，也可以用于本模型。

## 创建视频

```bash
curl 'https://api.darl.cn/v1/videos' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "minimax-h3-flash",
    "prompt": "<Picture 1> 中的人物在咖啡馆内自然转身，镜头固定。",
    "seconds": 4,
    "megapixels": 0.2,
    "aspect_ratio": "9:16",
    "reference_images": ["task_EXAMPLE_IMAGE_UPLOAD"],
    "reference_audio": [],
    "reference_videos": [],
    "instance_type": "default",
    "use_personal_queue": false
  }'
```

| 字段 | 默认值 | 约束与说明 |
| --- | --- | --- |
| `model` | — | 必填，`minimax-h3-flash` |
| `prompt` | — | 必填，非空字符串；插件没有提示词长度上限 |
| `seconds` | `10` | 正整数，也接受数字字符串；网关计费安全范围 1–3600 秒。供应商文档未规定实际时长范围，最终以该工作流校验为准，不能将 3600 秒理解为模型能力 |
| `megapixels` | `1` | 首遍分辨率，网关接入范围 0.1–1 MP |
| `aspect_ratio` | `9:16` | `1:1`、`2:3`、`3:2`、`3:4`、`4:3`、`9:16`、`16:9`、`21:9` |
| `reference_images` | `[]` | 最多 9 个网关图片素材 `id`，顺序对应 `<Picture 1>` 至 `<Picture 9>` |
| `reference_audio` | `[]` | 最多 3 个网关音频素材 `id` |
| `reference_videos` | `[]` | 最多 3 个网关视频素材 `id` |
| `reference_video` | 空 | 单视频输入的兼容字段；非空时不得与 `reference_videos` 同时提供 |
| `instance_type` | `default` | `default`（24G）、`plus`（48G）、`ultra`（84G）；使用哪档须满足供应商账号与工作流要求 |
| `use_personal_queue` | `false` | 布尔值，是否使用个人独占队列；不能传字符串 `"false"` |

仅接受 JSON，拒绝未列出的字段。本工作流没有旧模型的 `upscale` 节点，因此不接受该参数；未传入的参考节点会设置为 `None`，不沿用供应商示例中的角色图、视频或音频。

`reference_*` 也兼容 RunningHub 上传返回的 `fileName`，但直接文件名不提供网关素材归属与上传渠道绑定保障。普通 URL、Base64 data URI、本地文件路径不能直接用于节点引用；供应商文档里的通用 `imageUrls`/`images` 示例不等于这个节点式工作流支持这些字段。

本次接入不开放 `retainSeconds`、`webhookUrl`、`webappId`、`nodeInfoList` 或客户端 `apiKey`。实例保留可能产生供应商额外费用，供应商回调也不替代网关轮询。客户端使用统一的素材与视频参数即可。

## 查询与下载

创建成功返回网关公开视频任务 `id`。同一用户使用网关 API key 查询和下载：

```bash
curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY'

curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID/content' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -o result.mp4
```

任务状态为 `queued`、`in_progress`、`completed` 或 `failed`；完成后查询附带 `video_url`。供应商内部 taskId 不用作网关查询参数。供应商文档说明结果链接有效期仅 24 小时，应及时下载或转存；网关内容接口不会延长供应商链接有效期。上传链接的有效期同样为一天，文档未保证内部 `fileName` 永久可用。

## 计费

**0.06 美元/秒**，4 秒为 **0.24 美元**，再应用分组倍率。上传素材的 `seconds=0`，当前配置下扣费为 0。视频按请求时长预扣，成功后按该时长结算，失败走退款流程。

RunningHub `usage.taskCostTime` 为工作流计算耗时，`consumeMoney`、`consumeCoins`、`thirdPartyConsumeMoney` 为供应商消耗信息，都不替代请求视频秒数。网关价格表达式：

```text
tier("base", u("seconds") * 0.06)
```

## 工作流映射

| 输入 | 节点 |
| --- | --- |
| 提示词 | `138.value` |
| 秒数 | `132.value` |
| 分辨率与画幅 | `115.megapixels`、`115.aspect_ratio` |
| 九张图 | `172/173/139/167/137/171/186/188/187.image` |
| 三段音频 | `174/182/183.audio` |
| 三段视频 | `175/184/185.video` |

供应商创建：`POST /openapi/v2/run/ai-app/2108950814713798657`，Bearer 鉴权，响应 taskId 位于顶层；查询继续使用 `POST /openapi/v2/query`。网关素材上传复用已验证的 RunningHub 上传链路，调用方无需对接供应商接口。
