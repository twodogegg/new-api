# GPT 与 Google 图像 API

## 服务地址

基础地址：`https://<API_BASE_URL>`

## 鉴权

所有接口使用 Bearer Token：

```yaml
Authorization: Bearer {{api_key}}
Content-Type: application/json
```

不要把真实 API Key 写入接口示例或文档。

## GPT Image 2

### 生成图像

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

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `model` | string | 是 | 固定为 `gpt-image-2`。 |
| `prompt` | string | 是 | 图像描述。 |
| `size` | string | 否 | `auto` 或 `WIDTHxHEIGHT`；宽高均为 16 的倍数，最长边不超过 3840px，宽高比不超过 3:1。 |
| `quality` | string | 否 | `low`、`medium`、`high` 或 `auto`。 |
| `n` | integer | 否 | 生成数量，`1`–`10`。 |
| `output_format` | string | 否 | `png`、`jpeg` 或 `webp`。 |
| `output_compression` | integer | 否 | JPEG/WebP 压缩级别，`0`–`100`。 |
| `background` | string | 否 | `opaque` 或 `auto`；不支持 `transparent`。 |
| `stream` | boolean | 否 | 是否使用流式返回。 |
| `partial_images` | integer | 否 | 流式响应中的中间图数量，`0`–`3`。 |

GPT Image 2 始终返回 Base64 图像数据，不要传入 `response_format`。成功响应中的图像位于 `data[].b64_json`。

### 编辑图像

`POST /v1/images/edits`

请求使用 `multipart/form-data`，`model`、`prompt` 和 `image` 必填：

```text
model=gpt-image-2
prompt=保留主体不变，将背景替换为浅灰色摄影棚。
image[]=@/path/to/image.png
```

- `image` 支持一张或多张 PNG、JPEG、WEBP 或非动画 GIF；多张图片可重复传入 `image[]`。
- 可选 `mask` 用于局部编辑，必须与第一张输入图像的格式和尺寸相同，并且包含 alpha 通道。
- 每张输入图像和 mask 均应小于 50MB。

### 成功响应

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

## Google Gemini 图像

### 接口与模型

`POST /v1beta/models/{model}:generateContent`

| 模型 ID | 输出尺寸 | 参考图上限 |
|---|---|---|
| `gemini-3.1-flash-image-preview` | `0.5K`、`1K`、`2K`、`4K` | 最多 10 张物体图、4 张人物图，总数不超过 14 张 |
| `gemini-3-pro-image-preview` | `1K`、`2K`、`4K` | 最多 6 张物体图、5 张人物图、3 张风格图，总数不超过 14 张 |
| `gemini-3.1-flash-image` | `0.5K`、`1K`、`2K`、`4K` | 与 Flash Image 对应限制一致 |
| `gemini-3-pro-image` | `1K`、`2K`、`4K` | 与 Pro Image 对应限制一致 |

### 文生图

```json
{
  "contents": [
    {
      "role": "user",
      "parts": [
        {"text": "生成一张高端产品广告图，主体是白色香水瓶，棚拍光线。"}
      ]
    }
  ],
  "generationConfig": {
    "responseModalities": ["IMAGE"],
    "imageConfig": {
      "aspectRatio": "16:9",
      "imageSize": "2K"
    }
  }
}
```

### 图像编辑与参考图

将编辑说明和参考图放在同一个 `contents[].parts[]` 中，顺序为“文本说明 → 图像”：

```json
{
  "contents": [
    {
      "role": "user",
      "parts": [
        {"text": "保留主体、材质和光影不变，把背景替换成浅灰色摄影棚。"},
        {
          "inlineData": {
            "mimeType": "image/png",
            "data": "<BASE64_IMAGE_DATA>"
          }
        }
      ]
    }
  ],
  "generationConfig": {
    "responseModalities": ["IMAGE"],
    "imageConfig": {
      "aspectRatio": "1:1",
      "imageSize": "1K"
    }
  }
}
```

- `inlineData.data` 只填写纯 Base64，不要带 `data:image/png;base64,` 前缀。
- `inlineData.mimeType` 应填写真实 MIME 类型，例如 `image/png`、`image/jpeg` 或 `image/webp`。
- 也可以使用 `fileData.fileUri` 引用已上传的文件；文件 URI 必须对上游服务可访问。
- 多张参考图继续追加 `inlineData` 或 `fileData` part，并在提示词中说明每张图的用途。

### 参数

- `generationConfig.responseModalities`：使用 `["IMAGE"]` 只返回图像；使用 `["TEXT", "IMAGE"]` 返回文字和图像。
- `generationConfig.imageConfig.aspectRatio`：常用比例包括 `1:1`、`2:3`、`3:2`、`3:4`、`4:3`、`4:5`、`5:4`、`9:16`、`16:9` 和 `21:9`；Flash 还支持 `1:4`、`4:1`、`1:8`、`8:1`。
- `generationConfig.imageConfig.imageSize`：Flash 支持 `0.5K`、`1K`、`2K`、`4K`；Pro 支持 `1K`、`2K`、`4K`。必须使用大写 `K`。
- `tools` 可设置 `[{"googleSearch": {}}]` 请求搜索 grounding；响应可能包含 `groundingMetadata` 和引用信息。

### 成功响应

```text
candidates[].content.parts[].inlineData.data      Base64 图像
candidates[].content.parts[].inlineData.mimeType  图像 MIME 类型
candidates[].content.parts[].text                 文本输出
candidates[].finishReason                         停止或拦截原因
usageMetadata                                     token 用量
```

需要继续多轮编辑时，按上游要求原样回传响应中的 `thoughtSignature`。

## 错误

- `400`：模型、请求参数、参考图、图像配置或工具配置无效。
- `401`：Bearer Token 缺失或无效。
- Gemini 安全策略拦截时，检查 `promptFeedback`、`finishReason` 和 `safetyRatings`。
