# 模型查询

查询当前 API Key 可访问的模型，用于选择后续请求的 `model`。

## 请求

`GET /v1/models`，无需请求体。

```bash
curl 'https://your-api-domain.example/v1/models' \
  -H 'Authorization: Bearer YOUR_API_KEY'
```

## 成功响应

HTTP `200`。以下为示例，实际列表由账号、密钥权限和服务配置决定。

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

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `success` | boolean | 查询是否成功 |
| `object` | string | 固定为 `list` |
| `data` | array | 可访问模型列表；可能为空 |
| `data[].id` | string | 请求中应使用的完整模型名称 |
| `data[].object` | string | 固定为 `model` |
| `data[].created` | integer | Unix 秒级时间戳；元数据值不应作为模型正式发布日期 |
| `data[].owned_by` | string | 模型来源标识 |
| `data[].supported_endpoint_types` | array / null | 服务提供的接口类型提示；可能为空或 `null` |

常见接口类型：

| 类型 | 对应接口 |
| --- | --- |
| `openai` | `/v1/chat/completions` |
| `openai-response` | `/v1/responses` |
| `image-generation` | `/v1/images/generations` |
| `gemini` | `/v1beta/models/{model}:generateContent` |
| `openai-video` | `/v1/videos`，请求格式以视频文档为准 |

列表不包含尺寸、素材数量等完整能力约束，具体参数请查看对应模型文档。鉴权失败等情况见[错误说明](./errors)。
