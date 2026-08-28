# Dola Seedream 5.0 Pro 图像生成接口

`dola-seedream-5-0-pro-260628-ep` 通过 Darl 的 OpenAI 兼容图片生成入口调用。它与 Seedance 视频接口独立：不使用 `/v1/videos`、`content` 或视频素材角色。

## 接口与鉴权

```text
POST http://192.168.0.8:3000/v1/images/generations
Authorization: Bearer <DARL_API_KEY>
Content-Type: application/json
```

模型当前在默认分组按 `0.65 / 张` 计费；`n` 大于 1 时按实际生成张数累计。其他分组或后续后台倍率会影响最终扣费。

## 文生图

`model` 与 `prompt` 必填；`n` 省略时为 `1`，范围为 `1`–`128`。`size` 和 `aspect_ratio` 可以同时传入；具体可用值及优先级由上游模型决定。

```json
{
  "model": "dola-seedream-5-0-pro-260628-ep",
  "prompt": "一只橘猫坐在窗边，午后阳光，写实摄影风格",
  "n": 1,
  "size": "1024x1024",
  "aspect_ratio": "1:1",
  "response_format": "url"
}
```

## 参数

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `model` | string | 是 | 固定为 `dola-seedream-5-0-pro-260628-ep`。 |
| `prompt` | string | 是 | 图像描述。 |
| `n` | integer | 否 | 生成数量，`1`–`128`，默认 `1`。 |
| `size` | string | 否 | 输出尺寸或分辨率档位。 |
| `aspect_ratio` | string | 否 | 输出宽高比，例如 `1:1`、`16:9`、`9:16`；上游支持的具体值以实际响应为准。 |
| `quality` | string | 否 | 图像质量档位。 |
| `response_format` | string | 否 | `url` 或 `b64_json`。 |
| `images` | array | 否 | 参考图 URL 列表。 |
| `image` | string / array | 否 | 单张或多张参考图 URL。 |
| `mask` | string | 否 | 编辑或局部生成所用的蒙版 URL。 |
| `input_fidelity` | string | 否 | 参考图保真度。 |
| `background` | string | 否 | 背景模式。 |
| `moderation` | string / object | 否 | 内容审核设置。 |
| `output_format` | string | 否 | 输出图像编码格式。 |
| `output_compression` | integer | 否 | 兼容输出格式的压缩级别。 |
| `partial_images` | integer | 否 | 流式响应中的中间图数量。 |
| `watermark` | boolean | 否 | 水印开关。 |
| `stream` | boolean | 否 | 启用图片流式响应。 |

除 `model`、`prompt` 和 `n` 的范围外，表中可选字段是否被模型接受及其具体效果由上游决定；中转站会按 OpenAI 图片请求格式转发已声明的字段。

`input_reference` 不属于本接口参数，也不会向上游传递。参考图请使用 `image` 或 `images`。

## 参考图

参考图使用可由上游直接读取的 URL。单图可使用 `image`：

```json
{
  "model": "dola-seedream-5-0-pro-260628-ep",
  "prompt": "保持参考图人物和服装不变，改为电影感夜景街头肖像",
  "image": "https://media.example.com/person.png",
  "aspect_ratio": "2:3",
  "response_format": "url"
}
```

多图参考使用 `images`：

```json
{
  "model": "dola-seedream-5-0-pro-260628-ep",
  "prompt": "参考第一张的人物、第二张的服装和第三张的光线，生成一张完整的时尚杂志封面图",
  "images": [
    "https://media.example.com/person.png",
    "https://media.example.com/outfit.png",
    "https://media.example.com/lighting.png"
  ],
  "aspect_ratio": "3:4",
  "response_format": "url"
}
```

如果参考图需要由平台托管，可先用 `POST /v1/files` 上传文件，再查询 `GET /v1/files/{file_id}`，将响应中的 `url` 填入 `image` 或 `images`。不要传递视频接口使用的 `content`、`asset://` 或 `input_reference`。

## 成功响应

非流式成功响应兼容 OpenAI Images：

```json
{
  "created": 1787539200,
  "data": [
    {
      "url": "https://example.com/generated-image.png"
    }
  ]
}
```

当 `response_format` 为 `b64_json` 且上游支持时，结果位于 `data[].b64_json`。`stream: true` 时，上游返回的流式图片事件会直接透传；调用方应按 `text/event-stream` 处理。

## 常见问题

- `400`：模型名、请求参数、`n`、提示词或参考图不符合中转站或上游要求。
- `401`：Bearer Token 缺失、无效，或无权使用该模型。
- `502`：上游图片服务不可用或返回了无法转换的响应。

## 来源

- Darl 图片请求 DTO：`relaykit/dto/openai_image.go`
- Darl 路由 OpenAPI：`docs/openapi/relay.json`
- VP 上游图片接口：[https://vp.735678.xyz/docs](https://vp.735678.xyz/docs)
