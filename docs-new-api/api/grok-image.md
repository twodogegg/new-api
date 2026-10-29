# Grok Imagine Image 2.0 图片 API

本文仅介绍当前最新图片模型 `grok-imagine-image-2.0`。接口兼容 OpenAI Images API，请先通过[模型查询](./models)确认当前 API Key 可访问此模型。

## 生成图像

`POST /v1/images/generations`

请求体使用 `application/json`，`model` 和 `prompt` 必填：

```json
{
  "model": "grok-imagine-image-2.0",
  "prompt": "一张复古未来主义音乐节海报，醒目的中文标题，清晰的小号文字。",
  "aspect_ratio": "16:9",
  "resolution": "2k",
  "quality": "medium",
  "n": 1,
  "response_format": "url"
}
```

完整调用命令：

```bash
curl 'https://your-api-domain.example/v1/images/generations' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "grok-imagine-image-2.0",
    "prompt": "一张复古未来主义音乐节海报，醒目的中文标题，清晰的小号文字。",
    "aspect_ratio": "16:9",
    "resolution": "2k",
    "quality": "medium",
    "n": 1,
    "response_format": "url"
  }'
```

## OpenAI SDK 示例

```python
from openai import OpenAI

client = OpenAI(
    api_key="YOUR_API_KEY",
    base_url="https://your-api-domain.example/v1",
)

response = client.images.generate(
    model="grok-imagine-image-2.0",
    prompt="一张复古未来主义音乐节海报，醒目的中文标题，清晰的小号文字。",
    n=1,
    response_format="url",
    extra_body={
        "aspect_ratio": "16:9",
        "resolution": "2k",
        "quality": "medium",
    },
)

print(response.data[0].url)
```

## 参数

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `model` | string | 是 | 固定为 `grok-imagine-image-2.0`。 |
| `prompt` | string | 是 | 图像描述。 |
| `aspect_ratio` | string | 否 | 图片比例，默认 `auto`，支持的取值见下表。 |
| `resolution` | string | 否 | 输出分辨率，可选 `1k` 或 `2k`，默认 `1k`。 |
| `quality` | string | 否 | 生成质量，可选 `low`、`medium` 或 `auto`，默认 `auto`；当前生成请求的 `auto` 使用 `low`。 |
| `n` | integer | 否 | 生成数量，`1`–`10`，默认 `1`。 |
| `response_format` | string | 否 | `url`（默认）或 `b64_json`。 |

`aspect_ratio`、`resolution` 和 `quality` 是 Grok 在 OpenAI 兼容图片接口上的扩展参数。使用 OpenAI Python SDK 时，请通过 `extra_body` 传入；不要使用 OpenAI 图片模型的 `size` 参数代替。

### 支持的图片比例

| 比例 | 常见用途 |
|---|---|
| `1:1` | 方形图片、头像、缩略图 |
| `16:9`、`9:16` | 横屏、竖屏、移动端内容 |
| `4:3`、`3:4` | 演示文稿、人像 |
| `3:2`、`2:3` | 摄影图片 |
| `2:1`、`1:2` | 横幅、长图 |
| `19.5:9`、`9:19.5` | iPhone 屏幕比例 |
| `20:9`、`9:20` | Android 屏幕比例 |
| `21:9` | 电影宽屏 |
| `5:2` | 宽幅横图 |
| `auto` | 由模型根据提示词自动选择，默认值 |

`url` 返回的是临时图片地址，请及时下载或处理。需要直接保存图像数据时，将 `response_format` 设为 `b64_json`。

如果管理员为渠道开启了图片链接代理，`data[].url` 指向本站，由服务器向上游取图并转发。图片不会因此保存，上游地址失效后代理链接也将失效；持有链接的人可以访问图片，请妥善保管。

## 成功响应

URL 格式：

```json
{
  "data": [
    {
      "url": "https://example.com/generated-image.jpeg",
      "mime_type": "image/jpeg",
      "revised_prompt": ""
    }
  ],
  "usage": {}
}
```

Base64 格式：

```json
{
  "data": [
    {
      "b64_json": "<BASE64_IMAGE_DATA>",
      "mime_type": "image/jpeg",
      "revised_prompt": ""
    }
  ],
  "usage": {}
}
```

| 字段 | 类型 | 说明 |
|---|---|---|
| `data` | array | 生成的图像列表。 |
| `data[].url` | string | 临时图片地址，仅在 URL 格式响应中出现。 |
| `data[].b64_json` | string | Base64 图像数据，仅在 Base64 格式响应中出现。 |
| `data[].mime_type` | string | 图像 MIME 类型。 |
| `data[].revised_prompt` | string | 调整后的提示词；没有调整内容时可能为空字符串。 |
| `usage` | object | 模型返回的用量信息；具体字段以响应为准。 |

## 错误

- `400`：模型、请求参数、生成数量或提示词无效。
- `401`：Bearer Token 缺失或无效。
- `502`：图片服务暂时不可用或返回了无效响应。

完整错误结构见[错误说明](./errors)。

## 官方参考

- [Image Generation](https://docs.x.ai/developers/model-capabilities/images/generation)
- [Images REST API](https://docs.x.ai/developers/rest-api-reference/inference/images)
- [Imagine Image 2.0](https://x.ai/news/grok-imagine-image-2)
