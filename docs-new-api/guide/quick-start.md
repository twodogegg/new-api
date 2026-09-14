# 快速开始

完成以下步骤，即可查询当前 API Key 可用的模型，并发起一次文本对话。

本文示例在终端中使用 cURL 执行。所有接口统一使用 API 文档概览中说明的 Bearer Token。

## 第一步：获取 API Key

打开[控制台](https://your-api-domain.example)，登录后进入 [API Key 管理](https://your-api-domain.example/keys)，创建并复制 API Key。将下方命令中的 `YOUR_API_KEY` 替换为你的密钥。

```bash
export API_KEY='YOUR_API_KEY'
```

请妥善保存密钥，不要将其写入公开仓库或浏览器前端代码。

## 第二步：查询可用模型

```bash
curl 'https://your-api-domain.example/v1/models' \
  -H "Authorization: Bearer $API_KEY"
```

成功响应示例（模型列表以当前账号实际返回为准）：

```json
{
  "success": true,
  "object": "list",
  "data": [
    {
      "id": "gpt-4o-mini",
      "object": "model",
      "created": 1626777600,
      "owned_by": "openai",
      "supported_endpoint_types": ["openai"]
    }
  ]
}
```

从列表中选择支持文本对话的模型，将下面的 `YOUR_CHAT_MODEL` 替换为其 `id`。

## 第三步：发送第一条消息

```bash
curl 'https://your-api-domain.example/v1/chat/completions' \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "YOUR_CHAT_MODEL",
    "messages": [
      {"role": "user", "content": "请用一句话介绍你自己。"}
    ],
    "stream": false
  }'
```

成功响应中的主要字段如下，实际文本和用量会不同：

```json
{
  "id": "chatcmpl_example",
  "object": "chat.completion",
  "created": 1788566400,
  "model": "YOUR_CHAT_MODEL",
  "choices": [
    {
      "index": 0,
      "message": {"role": "assistant", "content": "我是一个可以帮助你解答问题的 AI 助手。"},
      "finish_reason": "stop"
    }
  ],
  "usage": {"prompt_tokens": 18, "completion_tokens": 16, "total_tokens": 34}
}
```

读取 `choices[0].message.content` 即可得到回复。

## 接入现有应用

使用 OpenAI 兼容 SDK 时，将 `base_url` 设置为 `https://your-api-domain.example/v1`，并配置 API Key。手写 HTTP 请求时使用本文的完整接口 URL，避免重复拼接 `/v1`。

继续查看[聊天 API](../api/chat)、[Responses API](../api/responses)、[GPT Image 2 图片 API](../api/gpt-image)、[Grok Imagine Image 2.0 图片 API](../api/grok-image)、[Google Gemini 图片 API](../api/google-image)或 [Seedance 视频 API](../api/seedance/)。请求失败时参阅[错误说明](../api/errors)。
