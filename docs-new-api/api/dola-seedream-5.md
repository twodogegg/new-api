# Dola Seedream 5.0 Pro 图像 API

`dola-seedream-5-0-pro-260628-ep` 通过 OpenAI 兼容图片生成入口调用。它与 Seedance 视频接口独立：不使用 `/v1/videos`、`content` 或视频素材角色。

## 接口与鉴权

```text
POST https://<API_BASE_URL>/v1/images/generations
Authorization: Bearer <YOUR_API_KEY>
Content-Type: application/json
```


## 请求示例

```json
{
  "model": "dola-seedream-5-0-pro-260628-ep",
  "prompt": "一只橘猫坐在窗边，午后阳光，写实摄影风格",
  "n": 1,
  "size": "1024x1024",
  "aspect_ratio": "1:1",
  "response_format": "url"
}
```

## 参数

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `model` | string | 是 | 固定为 `dola-seedream-5-0-pro-260628-ep`。 |
| `prompt` | string | 是 | 图像描述。 |
| `n` | integer | 否 | 生成数量，`1`–`128`，默认 `1`。 |
| `size` | string | 否 | 输出尺寸或分辨率档位。 |
| `aspect_ratio` | string | 否 | 输出宽高比，例如 `1:1`、`16:9`、`9:16`。 |
| `quality` | string | 否 | 图像质量档位。 |
| `response_format` | string | 否 | `url` 或 `b64_json`。 |
| `image` | string / array | 否 | 单张或多张参考图 URL。 |
| `mask` | string | 否 | 编辑或局部生成所用的蒙版 URL。 |
| `input_fidelity` | string | 否 | 参考图保真度。 |
| `background` | string | 否 | 背景模式。 |
| `moderation` | string / object | 否 | 内容审核设置。 |
| `output_format` | string | 否 | 输出图像编码格式。 |
| `output_compression` | integer | 否 | 兼容输出格式的压缩级别。 |
| `partial_images` | integer | 否 | 流式响应中的中间图数量。 |
| `watermark` | boolean | 否 | 水印开关。 |
| `stream` | boolean | 否 | 启用图片流式响应。 |

除 `model`、`prompt` 和 `n` 的范围外，可选字段是否被模型接受及其具体效果取决于所选模型。`input_reference` 不属于本接口参数；参考图请使用 `image` 或 `images`。

## 参考图

参考图使用可公开访问的 URL。可以先通过文件服务上传素材：`POST /v1/files`，再查询 `GET /v1/files/{file_id}`，将响应中的 `url` 填入 `image` 或 `images`。不要传递视频接口使用的 `content`、`asset://` 或 `input_reference`。

## 成功响应

```json
{
  "created": 1787539200,
  "data": [
    {
      "url": "https://example.com/generated-image.png"
    }
  ]
}
```

当 `response_format` 为 `b64_json` 且模型支持时，结果位于 `data[].b64_json`。

## 错误

- `400`：模型名、请求参数、`n`、提示词或参考图无效。
- `401`：Bearer Token 缺失或无效。
- `502`：图片服务暂时不可用或返回了无效响应。
