# 图像模型接口手册

## 用途

本目录提供图像生成与编辑接口，包含 GPT Image 2、Gemini 3 Pro Image（Nano Banana Pro）和 Gemini 3.1 Flash Image（Nano Banana 2）。

## 服务地址

基础地址：`https://<API_BASE_URL>`

## 鉴权

所有接口使用 Bearer Token：

```http
Authorization: Bearer {{api_key}}
Content-Type: application/json
```

不要把真实 API Key 写入接口示例或文档。

## 接口清单

| 方法 | 路径 | 用途 |
|---|---|---|
| POST | `/v1/images/generations/` | GPT Image 2 文生图 |
| POST | `/v1/images/edits/` | GPT Image 2 图像编辑、参考图生成和遮罩编辑 |
| POST | `/v1beta/models/{model}:generateContent` | Gemini 图像模型文生图和图像编辑 |

## GPT Image 2

模型 ID：`gpt-image-2`。

### 生成图像

`POST /v1/images/generations/` 使用 JSON 请求体。必填字段为 `model`、`prompt`。常用参数包括：

- `size`：`auto` 或 `WIDTHxHEIGHT`。宽高均为 16 的倍数，最长边不超过 3840px，宽高比不超过 3:1，总像素数为 655360-8294400。
- `quality`：`low`、`medium`、`high`、`auto`。
- `output_format`：`png`、`jpeg`、`webp`。
- `output_compression`：JPEG/WebP 压缩级别，0-100。
- `background`：`opaque` 或 `auto`；当前不支持 `transparent`。
- `n`：生成数量，1-10。
- `stream`：是否流式返回；可配合 `partial_images`（0-3）使用。

GPT Image 2 始终返回 Base64 图像数据：`data[].b64_json`。不要发送 `response_format`，也不要按 URL 返回方式处理。

### 编辑图像

`POST /v1/images/edits/` 使用 `multipart/form-data`。必填字段为 `model`、`prompt`、`image`。`image` 支持一张或多张 PNG、JPEG、WEBP 或非动画 GIF；官方 multipart 网络字段可重复为 `image[]`。

可选 `mask` 用于局部编辑：它必须与第一张输入图像格式和尺寸相同、包含 alpha 通道，并且图像和 mask 均应小于 50MB。GPT Image 2 不使用 `input_fidelity` 参数，输入图像按高保真方式处理。

### GPT Image 2 响应

成功响应主要字段：`created`、`data[].b64_json`、`data[].revised_prompt` 和 `usage`。流式响应的事件类型包括 `image_generation.partial_image`、`image_generation.completed`、`image_edit.partial_image`、`image_edit.completed`。

## Gemini 图像模型（Nano Banana）

Darl 的 Gemini 原生兼容路由支持以下模型 ID：

| 模型 ID | 定位 | 输出尺寸 | 参考图能力（官方模型指南） |
|---|---|---|---|
| `gemini-3.1-flash-image-preview` | 速度、并发和成本优先；适合批量草稿与高并发任务 | `0.5K`、`1K`、`2K`、`4K` | 最多 10 张物体图、4 张人物图；总数不超过 14 张 |
| `gemini-3-pro-image-preview` | 复杂推理、精细编辑和专业资产质量优先 | `1K`、`2K`、`4K` | 最多 6 张物体图、5 张人物图、3 张风格图；总数不超过 14 张 |
| `gemini-3.1-flash-image` | 官方当前稳定 ID，对应 Flash Image | `0.5K`、`1K`、`2K`、`4K` | 与 Flash Image 的官方限制一致 |
| `gemini-3-pro-image` | 官方当前稳定 ID，对应 Pro Image | `1K`、`2K`、`4K` | 与 Pro Image 的官方限制一致 |

前两个 `-preview` ID 是 Darl 当前 Gemini 通道暴露的预览模型 ID；上游渠道是否开通、模型是否可用以及具体参数限制以实际渠道为准。Google 当前公开模型页使用不带 `-preview` 的稳定 ID，不能把稳定 ID 或预览 ID 当作所有渠道都可互换。

### 请求路径

```http
POST /v1beta/models/{model}:generateContent
```

`{model}` 填写上表中的模型 ID。Darl 使用 Bearer Token 鉴权；Google 直连 API 的 `x-goog-api-key` 不适用于 Darl：

```http
Authorization: Bearer {{api_key}}
Content-Type: application/json
```

### 文生图

```json
{
  "contents": [
    {
      "role": "user",
      "parts": [
        {"text": "生成一张高端产品广告图，主体是白色香水瓶，棚拍光线，画面中包含清晰的品牌标题。"}
      ]
    }
  ],
  "generationConfig": {
    "responseModalities": ["IMAGE"],
    "imageConfig": {"aspectRatio": "16:9", "imageSize": "2K"}
  }
}
```

### 图像编辑与参考图

在同一个 `contents[].parts[]` 中按“文本说明 → 图像”的顺序放入编辑指令和参考图：

```json
{
  "contents": [
    {
      "role": "user",
      "parts": [
        {"text": "保留主体、材质和光影不变，把背景替换成干净的浅灰色摄影棚。"},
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
    "imageConfig": {"aspectRatio": "1:1", "imageSize": "1K"}
  }
}
```

- `inlineData.data` 是纯 Base64，不要带 `data:image/png;base64,` 前缀。
- `inlineData.mimeType` 应填写真实 MIME 类型，例如 `image/png`、`image/jpeg` 或 `image/webp`。
- 也可以使用 `fileData.fileUri` 引用已上传的文件；文件 URI 必须对上游 Gemini 服务可访问。
- 多张参考图继续追加 `inlineData` 或 `fileData` part，并在提示词中说明每张图的用途；总参考图数不要超过 14 张。
- Darl 原生 Gemini 路由使用 `contents` / `parts` 格式。GEEKAI 等其他兼容服务的 `messages` / `image_url` / `background` 字段不能直接套用到本接口。

### 输出配置

`generationConfig.responseModalities`：

- `["IMAGE"]`：只返回图像。
- `["TEXT", "IMAGE"]`：需要文字和图像交错输出时使用。

`generationConfig.imageConfig`：

- `aspectRatio`：通用比例为 `1:1`、`2:3`、`3:2`、`3:4`、`4:3`、`4:5`、`5:4`、`9:16`、`16:9`、`21:9`；Flash 还支持 `1:4`、`4:1`、`1:8`、`8:1`。非标准比例是否被当前渠道接受，以实际请求为准。
- `imageSize`：Flash 可用 `0.5K`、`1K`、`2K`、`4K`；Pro 可用 `1K`、`2K`、`4K`。必须使用大写 `K`，未设置时通常为 `1K`。

### Google Search grounding

可通过 `tools` 请求实时网页搜索：

```json
{
  "contents": [
    {
      "role": "user",
      "parts": [
        {"text": "根据最新公开资料，生成一张 5 天游览天气信息图，并清晰标注日期和温度。"}
      ]
    }
  ],
  "tools": [{"googleSearch": {}}],
  "generationConfig": {
    "responseModalities": ["TEXT", "IMAGE"],
    "imageConfig": {"aspectRatio": "16:9", "imageSize": "2K"}
  }
}
```

启用后响应可能包含 `groundingMetadata`、搜索查询和引用信息。展示带搜索依据的内容时应保留来源。Flash 的 Image Search 是上游官方能力，但 Darl 原生 `generateContent` 路由是否映射该能力取决于渠道；未实测前不要额外填写其他服务的 `search_types` 字段。

### Thinking、多轮编辑与安全

- 两个 Gemini 3 图像模型均可能使用 Thinking；Thinking 的内部过程不能通过 `includeThoughts: false` 关闭。需要继续多轮对话时，按上游要求原样回传响应中的 `thoughtSignature`。
- 可在 `generationConfig.thinkingConfig` 中传递 `thinkingLevel` 或 `thinkingBudget`，但具体取值和是否生效取决于模型版本与渠道。
- 可选 `safetySettings` 为安全类别设置阈值；同一类别最多传一个设置，未设置的类别使用模型默认阈值。

### 响应结构

成功响应的关键路径：

```text
candidates[].content.parts[].inlineData.data      Base64 图像
candidates[].content.parts[].inlineData.mimeType  图像 MIME 类型
candidates[].content.parts[].text                 文本输出
candidates[].finishReason                         停止/拦截原因
candidates[].safetyRatings                        候选安全评级
candidates[].groundingMetadata                    Search grounding 引用
usageMetadata                                     token 用量
promptFeedback                                    提示词级别拦截反馈
```

图像生成失败或被安全策略拦截时，重点检查 `promptFeedback.blockReason`、`candidates[].finishReason` 和 `safetyRatings`。常见图像相关停止原因包括 `IMAGE_SAFETY`、`IMAGE_PROHIBITED_CONTENT`、`IMAGE_OTHER`、`NO_IMAGE`。生成图像包含 SynthID 水印。

## 主要错误

- `400`：请求参数、图像尺寸、输入图像、模型或生成配置无效。
- `401`：Bearer Token 缺失或无效。
- Gemini 安全策略拦截时，检查响应中的 `promptFeedback`、`finishReason` 和 `safetyRatings`。

## 官方来源

- [OpenAI 图像生成指南](https://developers.openai.com/api/docs/guides/image-generation)
- [OpenAI GPT Image 2 模型页](https://developers.openai.com/api/docs/models/gpt-image-2)
- [Google 图像生成指南](https://ai.google.dev/gemini-api/docs/image-generation)
- [Google Gemini 3.1 Flash Image 模型页](https://ai.google.dev/gemini-api/docs/models/gemini-3.1-flash-image)
- [Google Gemini 3 Pro Image 模型页](https://ai.google.dev/gemini-api/docs/models/gemini-3-pro-image)
- [Google generateContent API 参考](https://ai.google.dev/api/generate-content)
- [GEEKAI Gemini 3.1 Flash Image 文档](https://docs.geekai.co/cn/docs/image/google/gemini-3.1-flash-image)
- [GEEKAI Gemini 3 Pro Image 文档](https://docs.geekai.co/cn/docs/image/google/gemini-3-pro-image)
