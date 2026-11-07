# 聊天 API

使用消息列表调用支持 Chat Completions 的文本模型。本文展示一次请求返回完整 JSON 的调用方式。

## 请求示例

`POST /v1/chat/completions`，请求体为 `application/json`。将 `YOUR_CHAT_MODEL` 替换为[模型列表](./models)中支持聊天接口的模型 ID。

```bash
curl 'https://your-api-domain.example/v1/chat/completions' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "YOUR_CHAT_MODEL",
    "messages": [
      {"role": "user", "content": "请解释什么是 API。"}
    ],
    "stream": false
  }'
```

## 常用参数

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | ---: | --- |
| `model` | string | 是 | 支持此接口的模型 ID |
| `messages` | array | 是 | 按对话顺序排列的消息列表 |
| `messages[].role` | string | 是 | 基础文本对话使用 `user`、`assistant`；支持系统指令的模型可使用 `system` |
| `messages[].content` | string | 是 | 本文文本示例中的消息内容 |
| `stream` | boolean | 否 | 本文使用 `false`，返回完整 JSON |
| `temperature` | number | 否 | 采样温度；仅在模型支持时设置，范围与默认值由模型决定 |
| `max_tokens` | integer | 否 | 兼容模型的输出 token 上限；正整数，且不得超过模型限制 |
| `max_completion_tokens` | integer | 否 | 部分模型使用的生成 token 上限，可包含推理 token；不要与 `max_tokens` 同时设置 |

模型对消息角色和可选参数的支持可能不同。首次调用可只提交 `model`、`messages` 和 `stream: false`。

## 成功响应

HTTP `200`，以下展示主要字段：

```json
{
  "id": "chatcmpl_example",
  "object": "chat.completion",
  "created": 1788566400,
  "model": "YOUR_CHAT_MODEL",
  "choices": [
    {
      "index": 0,
      "message": {"role": "assistant", "content": "API 是让不同程序交换数据和调用功能的接口。"},
      "finish_reason": "stop"
    }
  ],
  "usage": {"prompt_tokens": 12, "completion_tokens": 20, "total_tokens": 32}
}
```

| 字段 | 说明 |
| --- | --- |
| `id` | 本次生成的响应 ID |
| `model` | 响应中的模型名称 |
| `choices[].message.content` | 模型生成的文本 |
| `choices[].finish_reason` | 结束原因；常见 `stop` 为正常结束，`length` 为达到生成长度限制 |
| `usage` | token 用量；具体字段由模型返回 |

## 多轮对话

将历史消息和上一次的助手回复一起放入 `messages`，最后追加新的用户消息：

```json
{
  "model": "YOUR_CHAT_MODEL",
  "messages": [
    {"role": "user", "content": "什么是 API？"},
    {"role": "assistant", "content": "API 是程序之间交互的接口。"},
    {"role": "user", "content": "举一个生活中的例子。"}
  ],
  "stream": false
}
```

此接口的多轮文本调用需要携带所需历史消息。失败响应见[错误说明](./errors)。

## 图片理解

`deepseek-v4.1-flash-n` 支持在聊天请求中提供参考图片。图片使用公开可访问的 HTTPS URL，也可以使用本服务上传后返回的素材 URL。最多 10 张图片；`messages` 中需要提供文本问题。

```json
{
  "model": "deepseek-v4.1-flash-n",
  "messages": [
    {
      "role": "user",
      "content": [
        {"type": "text", "text": "请描述图片中的内容。"},
        {"type": "image_url", "image_url": {"url": "https://media.example.com/reference.jpg"}}
      ]
    }
  ],
  "stream": false
}
```

支持 `stream: true` 的事件流。带图请求需要等待模型完成后返回事件，不能据此判断实时生成速度；多轮请求须携带所需历史。图片模式接受 `store: false`，不支持 `store: true`；不支持的请求参数会返回错误。
