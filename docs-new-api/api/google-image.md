# Google Gemini 图片 API

## 接口与模型

`POST /v1beta/models/{model}:generateContent`

| 模型 ID | 输出尺寸 | 参考图上限 |
|---|---|---|
| `gemini-3.1-flash-image-preview` | `0.5K`、`1K`、`2K`、`4K` | 最多 10 张物体图、4 张人物图，总数不超过 14 张 |
| `gemini-3-pro-image-preview` | `1K`、`2K`、`4K` | 最多 6 张物体图、5 张人物图、3 张风格图，总数不超过 14 张 |
| `gemini-3.1-flash-image` | `0.5K`、`1K`、`2K`、`4K` | 与 Flash Image 对应限制一致 |
| `gemini-3-pro-image` | `1K`、`2K`、`4K` | 与 Pro Image 对应限制一致 |

## 文生图

```bash
curl 'https://your-api-domain.example/v1beta/models/gemini-3.1-flash-image-preview:generateContent' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [
      {
        "role": "user",
        "parts": [{"text": "生成一张产品广告图，主体是白色香水瓶，棚拍光线。"}]
      }
    ],
    "generationConfig": {
      "responseModalities": ["IMAGE"],
      "imageConfig": {"aspectRatio": "16:9", "imageSize": "2K"}
    }
  }'
```

## 图像编辑与参考图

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

## 参数

- `generationConfig.responseModalities`：使用 `["IMAGE"]` 只返回图像；使用 `["TEXT", "IMAGE"]` 返回文字和图像。
- `generationConfig.imageConfig.aspectRatio`：常用比例包括 `1:1`、`2:3`、`3:2`、`3:4`、`4:3`、`4:5`、`5:4`、`9:16`、`16:9` 和 `21:9`；Flash 还支持 `1:4`、`4:1`、`1:8`、`8:1`。
- `generationConfig.imageConfig.imageSize`：Flash 支持 `0.5K`、`1K`、`2K`、`4K`；Pro 支持 `1K`、`2K`、`4K`。必须使用大写 `K`。
- `tools` 可设置 `[{"googleSearch": {}}]` 请求搜索 grounding；响应可能包含 `groundingMetadata` 和引用信息。

## 成功响应

```json
{
  "candidates": [
    {
      "content": {
        "role": "model",
        "parts": [
          {"inlineData": {"mimeType": "image/png", "data": "<BASE64_IMAGE_DATA>"}}
        ]
      },
      "finishReason": "STOP"
    }
  ]
}
```

遍历 `candidates[].content.parts[]`，读取 `inlineData.data` 并进行 Base64 解码，以 `inlineData.mimeType` 确定文件类型。文本内容位于 `parts[].text`；用量信息如有返回，位于 `usageMetadata`。

需要继续多轮编辑时，按上游要求原样回传响应中的 `thoughtSignature`。

## 错误

- `400`：模型、请求参数、参考图、图像配置或工具配置无效。
- `401`：Bearer Token 缺失或无效。
- Gemini 安全策略拦截时，检查 `promptFeedback`、`finishReason` 和 `safetyRatings`。

完整错误结构见[错误说明](./errors)。
