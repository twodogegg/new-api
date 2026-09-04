# 图像模型接口手册

## 用途

本目录提供图像生成与编辑接口，包含 GPT Image 2 和 Gemini 3 Pro Image（Nano Banana Pro）。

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
| POST | `/v1beta/models/{model}:generateContent` | Gemini Nano Banana Pro 文生图和图生图 |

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

## Nano Banana Pro（Gemini 3 Pro Image）

模型 ID：`gemini-3-pro-image`。Nano Banana Pro 是面向复杂视觉任务的推理型图像模型，支持：

- 文本和图像输入；文本和图像输出。
- 复杂图像编辑、产品广告图、专业资产、信息图和准确文字渲染。
- 最高 4K 输出、Google Search grounding 和 Thinking。
- 参考图组合：官方指南按对象、人物和风格给出类别上限，总参考图数量可达到 14 张；实际限制以模型版本和网关为准。
- 所有生成图像包含 SynthID 水印。

### 请求路径

使用以下 Gemini 兼容路径：

```http
POST /v1beta/models/{model}:generateContent
```

路径参数 `{model}` 必须填写 `gemini-3-pro-image`。接口使用 Bearer Token 鉴权：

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
        {
          "text": "生成一张高端产品广告图，主体是白色香水瓶，棚拍光线，画面中包含清晰的品牌标题。"
        }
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

在同一个 `contents[].parts[]` 中放入文本和图像：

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
- 也可以使用 `fileData.fileUri` 引用已上传的文件。
- 多张参考图应按“文本说明 → 参考图”的顺序放入同一 `parts`，并在提示词中说明每张图的用途。
- 官方指南对 Pro 的类别限制包括对象、人物和风格参考图；不要把 14 张总上限理解为每一类别都能传 14 张。

### 输出配置

`generationConfig.responseModalities` 是输出模态的精确声明：

- `["IMAGE"]`：只要图像。
- `["TEXT", "IMAGE"]`：需要文字和图像交错输出时使用，Nano Banana Pro 支持该模式。

`generationConfig.imageConfig`：

- `aspectRatio`：`1:1`、`2:3`、`3:2`、`3:4`、`4:3`、`4:5`、`5:4`、`9:16`、`16:9`、`21:9`。
- `imageSize`：`1K`、`2K`、`4K`，必须使用大写 `K`，默认 `1K`。

### Google Search grounding

使用 `tools` 启用实时网页搜索：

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
  "tools": [
    {"googleSearch": {}}
  ],
  "generationConfig": {
    "responseModalities": ["TEXT", "IMAGE"],
    "imageConfig": {"aspectRatio": "16:9", "imageSize": "2K"}
  }
}
```

搜索结果会影响模型生成，并可能在响应中返回 `groundingMetadata`、搜索查询、引用 URL、搜索建议和文本引用。展示带搜索依据的文本或信息图时，应保留这些引用信息。Nano Banana Pro 使用网页搜索，不要在 Pro 接口中默认填写 `imageSearch`。

### 安全设置与 Thinking

可选 `safetySettings` 为每个安全类别设置阈值：`HARM_CATEGORY_HARASSMENT`、`HARM_CATEGORY_HATE_SPEECH`、`HARM_CATEGORY_SEXUALLY_EXPLICIT`、`HARM_CATEGORY_DANGEROUS_CONTENT`、`HARM_CATEGORY_CIVIC_INTEGRITY`、`HARM_CATEGORY_JAILBREAK`。同一类别最多出现一次；未设置的类别使用模型默认值。

Nano Banana Pro 的 Thinking 默认开启，官方图像指南说明不能在 API 中关闭。响应中的思考片段可能带 `thought` 和 `thoughtSignature`；多轮请求如需继续对话，应按官方要求原样回传签名。`thinkingConfig` 属于通用 Gemini 配置，不能把 `includeThoughts: false` 当作关闭模型内部 Thinking。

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

图像生成失败或被安全策略拦截时，重点检查 `promptFeedback.blockReason`、`candidates[].finishReason` 和 `safetyRatings`。图像相关停止原因包括 `IMAGE_SAFETY`、`IMAGE_PROHIBITED_CONTENT`、`IMAGE_OTHER`、`NO_IMAGE`；Google Search grounding 还应检查 `groundingMetadata` 和引用信息。

## 主要错误

- `400`：请求参数、图像尺寸、输入图像、mask、模型或生成配置无效。
- `401`：Bearer Token 缺失或无效。
- Gemini 安全策略拦截时，检查响应中的 `promptFeedback`、`finishReason` 和 `safetyRatings`。
