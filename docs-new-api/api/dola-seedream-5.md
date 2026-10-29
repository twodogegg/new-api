# Dola Seedream 5.0 Pro 图像 API

模型 ID 为 `dola-seedream-5-0-pro-260628-ep`，请先通过[模型查询](./models)确认当前密钥可访问此模型。

## 接口

`POST /v1/images/generations`

## 请求示例

```bash
curl 'https://your-api-domain.example/v1/images/generations' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "dola-seedream-5-0-pro-260628-ep",
    "prompt": "一只橘猫坐在窗边，午后阳光，写实摄影风格",
    "n": 1,
    "response_format": "url"
  }'
```

## 参数

| 字段 | 类型 | 必填 | 说明 |
|---|---|---:|---|
| `model` | string | 是 | 固定为 `dola-seedream-5-0-pro-260628-ep`。 |
| `prompt` | string | 是 | 图像描述。 |
| `n` | integer | 否 | 请求生成数量，默认 `1`。接口入口上限为 `128`，不代表模型单次支持生成 128 张。 |
| `response_format` | string | 否 | 期望的返回格式，`url` 或 `b64_json`；本文显式使用 `url`，Base64 格式需要模型支持。 |
| `image` | string / array | 否 | 参考图 URL 字符串或 URL 数组。 |
| `images` | array | 否 | 另一种参考图输入字段，URL 数组；与 `image` 选择一种使用。 |

`size`、`aspect_ratio`、`quality`、`mask`、`input_fidelity`、`background`、`moderation`、`output_format`、`output_compression` 和 `watermark` 属于图像接口可传递的扩展字段，但当前尚无此模型的完整支持范围可供查阅。首次调用可省略这些字段，使用模型默认设置；不要直接套用 GPT 图像模型的参数枚举。

`input_reference` 不属于本接口参数；参考图请使用 `image` 或 `images`。

## 参考图

参考图使用可公开访问的 URL。可以先通过[素材文件 API](./seedance/files)上传，再查询文件，将响应中的 `url` 填入 `image` 或 `images`。不要传递视频接口使用的 `content`、`asset://` 或 `input_reference`。

单张参考图请求体示例，将素材地址替换为真实 URL：

```json
{
  "model": "dola-seedream-5-0-pro-260628-ep",
  "prompt": "保留参考图主体，将背景换成浅灰色摄影棚。",
  "image": "https://media.example.com/product.png",
  "n": 1,
  "response_format": "url"
}
```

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

如果管理员为渠道开启了图片链接代理，`data[].url` 指向本站，由服务器向上游取图并转发。图片不会因此保存，上游地址失效后代理链接也将失效；持有链接的人可以访问图片，请妥善保管。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `created` | integer | Unix 秒级时间戳 |
| `data` | array | 返回的图像列表 |
| `data[].url` | string | 图像下载地址，URL 格式返回时使用 |
| `data[].b64_json` | string | Base64 图像数据，Base64 格式返回时使用 |

## 错误

- `400`：模型名、请求参数、`n`、提示词或参考图无效。
- `401`：Bearer Token 缺失或无效。
- `502`：图片服务暂时不可用或返回了无效响应。

完整错误结构见[错误说明](./errors)。
