# API 文档

所有接口统一使用 Bearer Token 鉴权。发送 JSON 请求时设置 `Content-Type: application/json`：

```http
Authorization: Bearer YOUR_API_KEY
Content-Type: application/json
```

以下接口示例使用完整 JSON 响应。模型是否对当前密钥开放，请先通过[模型查询](./models)确认。除文件上传和图像编辑外，JSON 请求使用 `Content-Type: application/json`；无需为每个接口单独鉴权。

## 按能力浏览

| 能力 | 文档 | 主要接口 |
| --- | --- | --- |
| 模型 | [模型查询](./models) | `GET /v1/models` |
| 聊天 | [聊天 API](./chat) | `POST /v1/chat/completions` |
| Responses | [Responses API](./responses) | `POST /v1/responses` |
| GPT 图像 | [GPT Image 2 图片 API](./gpt-image) | `POST /v1/images/generations`、`POST /v1/images/edits` |
| Grok 图像 | [Grok Imagine Image 2.0 图片 API](./grok-image) | `POST /v1/images/generations` |
| Google 图像 | [Google Gemini 图片 API](./google-image) | `POST /v1beta/models/{model}:generateContent` |
| Dola 图像 | [Dola Seedream 5.0 Pro](./dola-seedream-5) | `POST /v1/images/generations` |
| Qwen / GPT Image 2.5 / Seedream | [图片生成与编辑 API](./image-generation) | `POST /v1/images/generations`、`POST /v1/images/edits` |
| Seedance 视频 | [Seedance 视频 API](./seedance/) | `POST /v1/videos`、`GET /v1/videos/{id}` |
| Seedance 素材 | [素材文件 API](./seedance/files) | `POST /v1/files`、`GET /v1/files/{file_id}` |
| MiniMax H3 | [MiniMax H3 视频 API](./minimax/) | 创建、查询、取消、下载和二次采样 |

::: tip
示例中的 `YOUR_API_KEY`、`YOUR_CHAT_MODEL` 和任务 ID 需要替换为实际值。`example.com` 素材地址仅展示格式，使用时请替换为可访问的真实素材 URL。
:::

## 请求约定

- 首次调用请阅读[快速开始](../guide/quick-start)。OpenAI 兼容 SDK 请按服务配置兼容的 `base_url`。
- 文件上传和图像文件编辑使用 `multipart/form-data`；使用 cURL 的 `-F` 参数时，由客户端自动设置包含 boundary 的请求头。
- 模型名称以[模型查询](./models)返回的 `id` 为准；接口格式兼容不代表每个模型支持所有参数。
- 视频使用 `content` 数组创建异步任务；`prompt`、`seconds` 和 `size` 不是统一视频接口的顶层字段。具体格式见 [Seedance](./seedance/)和 [MiniMax H3](./minimax/)。
- JSON 字段名和模型 ID 区分大小写。错误响应见[错误说明](./errors)。
