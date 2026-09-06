# Responses API

使用支持 Responses 格式的模型生成内容。本文展示文本输入和完整 JSON 响应。

## 请求示例

`POST /v1/responses`，请求体为 `application/json`。将 `YOUR_RESPONSES_MODEL` 替换为[模型列表](./models)中支持此接口的模型 ID。

```bash
curl 'https://your-api-domain.example/v1/responses' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "YOUR_RESPONSES_MODEL",
    "input": "请用一句话解释什么是 API。",
    "stream": false
  }'
```

## 常用参数

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | ---: | --- |
| `model` | string | 是 | 支持 Responses 格式的模型 ID |
| `input` | string / array | 是 | 输入文本或输入项数组；本文使用字符串 |
| `instructions` | string | 否 | 模型支持时使用的指令文本 |
| `max_output_tokens` | integer | 否 | 输出 token 上限，正整数，不得超过模型限制；部分模型将推理 token 计入此上限 |
| `stream` | boolean | 否 | 本文使用 `false`，返回完整 JSON |

Chat Completions 的 `messages` 不能直接作为此接口的顶层输入字段；请使用 `input`。

## 成功响应

HTTP `200`。以下为主要字段示例，响应还可能包含模型相关字段：

```json
{
  "id": "resp_example",
  "object": "response",
  "created_at": 1788566400,
  "status": "completed",
  "model": "YOUR_RESPONSES_MODEL",
  "output": [
    {
      "id": "msg_example",
      "type": "message",
      "role": "assistant",
      "status": "completed",
      "content": [
        {"type": "output_text", "text": "API 是供程序之间交换数据和调用功能的接口。", "annotations": []}
      ]
    }
  ],
  "usage": {"input_tokens": 15, "output_tokens": 20, "total_tokens": 35}
}
```

| 字段 | 说明 |
| --- | --- |
| `id` | 本次响应 ID |
| `status` | 生成状态；示例中的 `completed` 表示已完成 |
| `output` | 输出项列表，可能包含消息、推理或工具相关项 |
| `output[].content[].text` | `type` 为 `output_text` 的内容项中的文本 |
| `usage` | token 用量 |

读取文本时遍历 `output` 中 `type: "message"` 的项，再提取其 `content` 中 `type: "output_text"` 的文本；不要假设第一个输出项一定是消息。失败响应见[错误说明](./errors)。
