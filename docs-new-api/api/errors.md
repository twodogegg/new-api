# 错误说明

请求失败时，先查看 HTTP 状态码，再读取响应体。不同接口的错误结构如下；示例消息用于说明格式，实际内容可能不同。

## 模型、聊天、图像与素材接口

常见错误放在 `error` 对象中：

```json
{
  "error": {
    "message": "请求参数无效",
    "type": "invalid_request_error",
    "param": "model",
    "code": "invalid_request"
  }
}
```

| 字段 | 说明 |
| --- | --- |
| `error.message` | 错误描述 |
| `error.type` | 错误类别 |
| `error.param` | 相关参数；可能为空或不返回 |
| `error.code` | 具体错误代码；可能为空或不返回 |

Gemini 原生接口还可能返回包含 `code`、`status` 和 `message` 的 `error` 对象。安全拦截信息可能位于 `promptFeedback` 或候选项的 `finishReason` 中，见 [Google Gemini 图片 API](./google-image)。

## 视频任务接口

创建、查询、取消或二次采样的任务处理错误通常使用以下结构：

```json
{
  "code": "missing_model",
  "message": "model field is required",
  "data": null
}
```

`code` 为错误代码，`message` 为原因，`data` 为补充信息。鉴权等公共检查失败时，可能仍使用上面的 `error` 对象。

成功查询到一个生成失败的任务时，响应中会有任务 `id`、`status: "failed"`，以及可用的 `error` 信息。这与查询请求本身失败不同。视频下载接口使用 `error` 对象，具体示例见 [Seedance 视频 API](./seedance/#错误处理)。

## 常见状态码

| HTTP 状态码 | 含义与检查项 |
| --- | --- |
| `400` | 请求内容无效；检查模型、必填字段、类型和素材格式 |
| `401` | 鉴权失败；检查是否携带有效 API Key |
| `403` | 无访问权限；检查账号状态及 API Key 的 IP、分组或模型权限 |
| `404` | 资源不存在或不可访问；检查路径、文件 ID、任务 ID 和所属账号 |
| `409` | 任务状态冲突；详情见 MiniMax H3 的取消接口 |
| `413` | 上传内容超过大小限制 |
| `415` | 请求的 Content-Type 不受支持 |
| `429` | 请求频率过高或服务繁忙 |
| `500`、`502`、`503` | 服务处理失败、上游响应异常或服务不可用 |

各接口支持的具体错误代码以对应页面为准。排查时保留请求时间、接口路径、模型名和完整错误响应，并隐去 API Key。
