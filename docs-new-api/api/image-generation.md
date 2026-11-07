# 图片生成与编辑 API

本文介绍 Qwen-Image-2.1、GPT Image 2.5 Sunburst 和 Seedream V5 Pro N 的图片生成与编辑接口。调用前请通过[模型查询](./models)确认当前 API Key 可访问的模型。

请求地址：`http://99.82.217.53:28494`。所有请求使用平台 API Key，通过 `Authorization: Bearer YOUR_API_KEY` 鉴权。

| 模型 ID | 每次生成数量 `n` | 最多参考图 | 输出设置 |
| --- | --- | --- | --- |
| `Qwen-Image-2.1` | 1–4 | 10 | 像素尺寸或预设比例，PNG |
| `gpt-image-2.5-sunburst` | 1–10 | 16 | 1K、2K、4K，PNG / JPEG / WebP |
| `seedream-v5-pro-n` | 1 | 10 | 1K、2K，JPEG / PNG |

## 接口

- `POST /v1/images/generations`：JSON 文生图，也接受参考图 URL。
- `POST /v1/images/edits`：JSON 或 multipart 编辑，必须提供参考图。

接口在图片生成完成后一次性返回结果，不支持 `stream: true`。默认等待上限为 600 秒，超时返回 `504 task_timeout`。超时不代表生成已取消，请勿立即重复提交相同请求。

## 请求示例

```bash
curl 'http://99.82.217.53:28494/v1/images/generations' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "gpt-image-2.5-sunburst",
    "prompt": "一只橘猫坐在窗边，午后阳光",
    "n": 1,
    "resolution": "2k",
    "aspect_ratio": "3:2",
    "quality": "high",
    "response_format": "url"
  }'
```

## 通用参数

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 上表中的模型 ID，区分大小写 |
| `prompt` | string | 必填，图片描述或编辑指令；GPT Image 最多 32,000 字符 |
| `n` | integer | 默认 1，不能超过模型上限 |
| `image` | string / string[] | 可公开访问的图片 URL；编辑接口必填，也可通过 multipart 上传 `image` 或重复的 `image[]` 文件 |
| `mask` | string / file | 仅 GPT Image 支持，PNG 蒙版 URL 或 multipart 文件，尺寸须与第一张参考图一致 |
| `response_format` | string | `url` 或 `b64_json`，默认 `url`；网关为 Base64 响应下载结果图片，下载失败时保留 URL |
| `size` | string | `auto` 或模型支持的像素预设；也可改用下方的 `resolution` 和 `aspect_ratio` |
| `aspect_ratio` | string | `1:1`、`3:2`、`2:3`、`4:3`、`3:4`、`16:9`、`9:16`；Qwen 额外支持 `auto`，Seedream 额外支持 `21:9` |

参考图 URL 必须可从公网直接访问，不能是本地路径、私有网络地址或需要登录的页面。本地图片请通过编辑接口的 multipart 文件字段上传。

Qwen 的 `size` 可使用宽高均为 8 的倍数、每边不超过 2752 的尺寸，例如 `1024x1024`；明确尺寸时不要同时传 `aspect_ratio`。GPT Image 和 Seedream 支持 `1024x1024`、`2048x2048` 等预设像素尺寸。其他画幅建议直接传 `resolution` 和 `aspect_ratio`；同时提供的尺寸参数必须一致。

### GPT Image

| 字段 | 可用值 / 范围 | 默认值 |
| --- | --- | --- |
| `resolution` | `1k`、`2k`、`4k` | `1k` |
| `quality` | `low`、`medium`、`high`、`xhigh`、`max` | `low` |
| `background` | `auto`、`opaque`、`transparent` | `auto` |
| `output_format` | `png`、`jpeg`、`webp` | `png` |
| `output_compression` | 0–100 整数，适用于 JPEG / WebP | `100` |
| `moderation` | `auto`、`low` | `low` |

透明背景需要 PNG 或 WebP。不要套用其他 GPT Image 模型的参数枚举。

### Qwen

| 字段 | 可用值 / 范围 |
| --- | --- |
| `negative_prompt` | 排除内容的文字描述 |
| `steps` | 1–100 整数，默认 40 |
| `guidance_scale` | 1–10；大于 1 时启用引导，负面提示词随之生效 |
| `seed` | 0–9,999,999,999 整数；0 表示随机 |
| `precision` | `bf16`、`fp16`、`fp32` |

Qwen 请求体示例，发送到 `POST /v1/images/generations`：

```json
{
  "model": "Qwen-Image-2.1",
  "prompt": "白色背景上的蓝色陶瓷杯，简洁产品摄影",
  "size": "1024x1024",
  "steps": 40,
  "n": 1,
  "response_format": "url"
}
```

### Seedream V5 Pro N

| 字段 | 可用值 / 范围 | 默认值 |
| --- | --- | --- |
| `resolution` | `1k`、`2k` | `1k` |
| `output_format` | `jpeg`、`png` | `jpeg` |
| `watermark` | boolean | `false` |

Seedream 请求体示例，发送到 `POST /v1/images/generations`：

```json
{
  "model": "seedream-v5-pro-n",
  "prompt": "雨后城市街道，霓虹灯倒影，电影摄影风格",
  "resolution": "2k",
  "aspect_ratio": "16:9",
  "output_format": "png",
  "watermark": false,
  "n": 1,
  "response_format": "url"
}
```

## 使用参考图 URL 编辑

```bash
curl 'http://99.82.217.53:28494/v1/images/edits' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "Qwen-Image-2.1",
    "prompt": "保留杯子的形状和颜色，将背景改为浅灰色摄影棚",
    "image": "https://example.com/reference.png",
    "n": 1,
    "response_format": "url"
  }'
```

将 `image` 替换为可公开访问的真实图片地址。多张参考图可使用 URL 数组。

## 上传参考图和蒙版

```bash
curl 'http://99.82.217.53:28494/v1/images/edits' \
  -H 'Authorization: Bearer YOUR_API_KEY' \
  -F 'model=gpt-image-2.5-sunburst' \
  -F 'prompt=保留人物，将蒙版区域改为浅灰色背景' \
  -F 'image[]=@reference.png' \
  -F 'mask=@mask.png' \
  -F 'n=1' \
  -F 'response_format=url'
```

将 `reference.png` 和 `mask.png` 替换为本地文件路径。cURL 会自动设置 multipart boundary，不要手动设置 `Content-Type`。蒙版仅适用于 GPT Image，尺寸须与第一张参考图一致。

## 响应

```json
{
  "created": 1793664000,
  "data": [
    { "url": "https://cdn.example.com/result.png" }
  ]
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `created` | integer | Unix 秒级时间戳 |
| `data` | array | 生成的图片列表 |
| `data[].url` | string | 图片下载地址 |
| `data[].b64_json` | string | `response_format=b64_json` 时返回的 Base64 图片数据；下载失败时保留 `url` |

## 错误

- `400`：模型名、提示词、数量、尺寸、参考图或蒙版无效，或图片生成失败。
- `401`：平台 API Key 缺失或无效。
- `504 task_timeout`：等待图片生成超时。

完整错误结构见[错误说明](./errors)。
