# GPT Image 2 图片 API

## 生成图像

`POST /v1/images/generations`

请求体使用 `application/json`，`model` 和 `prompt` 必填：

```json
{
  "model": "gpt-image-2",
  "prompt": "一只橘猫坐在窗边，午后阳光，写实摄影风格。",
  "size": "1024x1024",
  "quality": "high",
  "n": 1,
  "output_format": "png"
}
```

完整调用命令：

```bash
curl 'https://your-api-domain.example/v1/images/generations' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "gpt-image-2",
    "prompt": "一只橘猫坐在窗边，午后阳光，写实摄影风格。",
    "size": "1024x1024",
    "quality": "high",
    "n": 1,
    "output_format": "png"
  }'
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `model` | string | 是 | 固定为 `gpt-image-2`。 |
| `prompt` | string | 是 | 图像描述。 |
| `size` | string | 否 | `auto` 或 `WIDTHxHEIGHT`；宽高均为 16 的倍数，最长边不超过 3840px，宽高比不超过 3:1。 |
| `quality` | string | 否 | `low`、`medium`、`high` 或 `auto`；生成接口省略时使用 `auto`。 |
| `n` | integer | 否 | 生成数量，`1`–`10`，默认 `1`。 |
| `output_format` | string | 否 | `png`（默认）、`jpeg` 或 `webp`；透明背景仅支持 `png` 和 `webp`。 |
| `output_compression` | integer | 否 | JPEG/WebP 压缩级别，`0`–`100`。 |
| `background` | string | 否 | `transparent`、`opaque` 或 `auto`；透明背景目前为预览功能。 |

GPT Image 2 始终返回 Base64 图像数据，不要传入 `response_format`。成功响应中的图像位于 `data[].b64_json`。

如需透明 PNG，将 `background` 设为 `transparent`，并将 `output_format` 设为 `png`：

```json
{
  "model": "gpt-image-2",
  "prompt": "一只橘猫的写实全身照，主体边缘清晰，无阴影",
  "background": "transparent",
  "output_format": "png"
}
```

透明背景也支持 `webp`，但不支持 `jpeg`。

## 编辑图像

`POST /v1/images/edits`

请求使用 `multipart/form-data`，`model`、`prompt` 和 `image` 必填：

```bash
curl 'https://your-api-domain.example/v1/images/edits' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -F 'model=gpt-image-2' \
  -F 'prompt=保留主体不变，将背景替换为浅灰色摄影棚。' \
  -F 'image[]=@./image.png' \
  -F 'quality=high' \
  -F 'output_format=png'
```

将 `./image.png` 替换为本地图片路径。cURL 会自动设置 multipart boundary，不要手动加 `Content-Type: application/json`。

- `image` 支持一张或多张 PNG、JPEG、WEBP 或非动画 GIF；多张图片可重复传入 `image[]`。
- 可选 `mask` 用于局部编辑，必须与第一张输入图像的格式和尺寸相同，并且包含 alpha 通道。
- 编辑结果同样可以通过 `background=transparent` 与 `output_format=png` 输出透明 PNG。
- 每张输入图像和 mask 均应小于 50MB。

## 成功响应

```json
{
  "created": 1787539200,
  "data": [
    {
      "b64_json": "<BASE64_IMAGE_DATA>",
      "revised_prompt": "<REVISED_PROMPT>"
    }
  ],
  "usage": {}
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `created` | integer | Unix 秒级时间戳 |
| `data` | array | 生成的图像列表 |
| `data[].b64_json` | string | Base64 编码的图像；解码后按 `output_format` 保存为文件 |
| `data[].revised_prompt` | string | 调整后的提示词；仅在模型返回时出现 |
| `usage` | object | 模型返回的用量信息；具体字段以响应为准 |

## 错误

- `400`：模型或请求参数无效。
- `401`：Bearer Token 缺失或无效。
- `502`：图片服务暂时不可用或返回了无效响应。

完整错误结构见[错误说明](./errors)。
