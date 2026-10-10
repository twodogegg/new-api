# RunningHub MiniMax H3

RunningHub 工作流通过任务插件接入统一视频接口，模型名为 `runninghub-minimax-h3`。该模型使用工作流 `2093984226331938818`，参数与自部署的 `MiniMax-H3` 不同。

新增工作流使用独立模型 [MiniMax H3 Flash](./runninghub-flash.md)（`minimax-h3-flash`），支持 9 张图片、3 段音频、3 段视频。本页原模型继续保留。

## 创建视频

```bash
curl 'https://api.darl.cn/v1/videos' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "runninghub-minimax-h3",
    "prompt": "一只橘猫在窗台上伸懒腰，午后自然光。",
    "seconds": 10,
    "megapixels": 0.2,
    "aspect_ratio": "16:9",
    "upscale": 1
  }'
```

| 字段 | 默认值 | 约束 |
| --- | --- | --- |
| `model` | — | 必填，`runninghub-minimax-h3` |
| `prompt` | — | 必填，非空字符串 |
| `seconds` | `10` | 整数，4–15 秒，也接受数字字符串 |
| `megapixels` | `0.2` | 首遍生成分辨率，0.1–1 MP |
| `aspect_ratio` | `16:9` | `1:1`、`2:3`、`3:2`、`3:4`、`4:3`、`9:16`、`16:9`、`21:9` |
| `upscale` | `1` | 工作流二采倍率，接入范围 1–2；不改变秒数单价 |
| `reference_images` | `[]` | 最多 6 个网关上传返回的素材 `id`（兼容原有 RunningHub `fileName`），按顺序对应 `<Picture 1>` 至 `<Picture 6>` |
| `reference_audio` | `[]` | 最多 3 个网关音频素材 `id`（兼容原有 RunningHub `fileName`） |
| `reference_video` | 空 | 一个网关视频素材 `id`（兼容原有 RunningHub `fileName`） |

创建视频仅接受 JSON。素材先经网关 `POST /runninghub/v1/uploads` 上传，取得返回的 `id` 后再传入；上传、创建、查询和下载均使用网关 API key。创建视频接口不会自动读取本地文件或下载参考 URL。不要向网关传入供应商 `apiKey`、`webappId`、原始 `nodeInfoList` 或其他未列出的字段。未提供的素材节点会清空，不沿用工作流的示例角色图。

示例参考图参数：

```json
{
  "model": "runninghub-minimax-h3",
  "prompt": "<Picture 1> 中的人物走进 <Picture 2> 中的场景",
  "seconds": 10,
  "reference_images": ["task_EXAMPLE_PERSON_UPLOAD", "task_EXAMPLE_SCENE_UPLOAD"]
}
```

## 上传参考素材

`POST https://api.darl.cn/runninghub/v1/uploads`，使用网关 API key 鉴权。每次上传一个图片、音频或视频文件，multipart 表单仅传 `model` 与 `file`：

```bash
curl 'https://api.darl.cn/runninghub/v1/uploads' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -F 'model=runninghub-minimax-h3' \
  -F 'file=@./角色参考图.jpg'
```

上传音频或视频时，把文件路径替换成 `./参考音频.mp3` 或 `./参考视频.mp4`。不要手动设置 multipart 的 `Content-Type`，由客户端生成 boundary。

成功响应：

```json
{
  "id": "task_EXAMPLE_IMAGE_UPLOAD",
  "object": "runninghub.upload",
  "filename": "角色参考图.jpg",
  "media_type": "image"
}
```

保存 `id`，图片放入 `reference_images` 数组，音频放入 `reference_audio` 数组，视频放入 `reference_video` 字符串。网关检查本人素材、素材类型与渠道一致性，然后转换为 RunningHub 的 `fileName`。不同渠道素材不能混用，渠道密钥变更后需重新上传；多密钥渠道可能因密钥不一致拒绝生成，素材调用建议使用单密钥渠道。

单文件上限使用网关 `MAX_FILE_DOWNLOAD_MB` 配置（默认 64 MiB），同时受网关请求体上限和部署的反向代理限制；RunningHub 仍会校验实际文件格式和其自身限制。文件须非空。上传不产生视频秒数，在当前秒数价格配置下生成费用为 0。

完整请求约定见 [RunningHub 素材上传接口](./runninghub-uploads.md)。原有直接传 RunningHub `fileName` 的调用仍可用，但不经过网关素材归属与上传渠道绑定检查。平台接入推荐使用网关上传返回的素材 `id`。

### Python：上传素材后创建视频

需要 Python 3 和 `requests`（`python3 -m pip install requests`）。配置环境变量 `NEWAPI_API_KEY`，准备示例中的本地文件；不需要 RunningHub 密钥。不使用的素材可删除对应上传调用和创建参数。

```python
import os
from pathlib import Path

import requests

BASE_URL = "https://api.darl.cn"
HEADERS = {"Authorization": "Bearer " + os.environ["NEWAPI_API_KEY"]}


def upload(path):
    path = Path(path)
    with path.open("rb") as file:
        response = requests.post(
            BASE_URL + "/runninghub/v1/uploads",
            headers=HEADERS,
            data={"model": "runninghub-minimax-h3"},
            files={"file": (path.name, file)},
            timeout=120,
        )
    response.raise_for_status()
    body = response.json()
    if not isinstance(body.get("id"), str) or not body["id"]:
        raise RuntimeError("上传未返回有效素材 ID")
    return body["id"]


image = upload("角色参考图.jpg")
audio = upload("参考音频.mp3")
video = upload("参考视频.mp4")

response = requests.post(
    BASE_URL + "/v1/videos",
    headers=HEADERS,
    json={
        "model": "runninghub-minimax-h3",
        "prompt": "<Picture 1> 中的人物在花园散步，参考音频与视频的氛围。",
        "seconds": 4,
        "megapixels": 0.2,
        "aspect_ratio": "16:9",
        "upscale": 1,
        "reference_images": [image],
        "reference_audio": [audio],
        "reference_video": video,
    },
    timeout=120,
)
response.raise_for_status()
task = response.json()
if not task.get("id"):
    raise RuntimeError("创建视频未返回网关任务 ID")
print("网关任务 ID:", task["id"])
```

上传失败时先处理错误，不使用空素材 ID 提交生成任务。取得视频任务 ID 后，按下面的接口查询与下载。

## 查询与下载

创建成功后保存网关返回的 `id`，使用同一个网关 API key 查询或下载：

```bash
curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY'

curl 'https://api.darl.cn/v1/videos/YOUR_TASK_ID/content' \
  -H 'Authorization: Bearer YOUR_GATEWAY_API_KEY' \
  -o result.mp4
```

成功查询附带 `video_url`。任务状态、进度、任务归属与公共 ID 由网关维护；供应商内部 task ID 不用作客户端查询参数。该插件支持创建、查询和视频下载，未提供续接、取消或独立二次采样接口。

## 计费

暂定基础单价为 **0.06 美元/秒**，10 秒为 **0.60 美元**，再应用所选分组倍率。按提交的视频时长预扣，成功后保持这一时长计价，失败走网关退款流程。

RunningHub `usage.taskCostTime` 是任务计算耗时，`usage.consumeMoney` 是供应商费用，都不会替代视频秒数或网关价格。表达式为：

```text
tier("base", u("seconds") * 0.06)
```

管理员上传 `plugins/custom/runninghub-h3/plugin.js`，在类型 64 的 Task Plugin 渠道绑定 `runninghub-h3`，设置 RunningHub 地址与供应商密钥，并配置模型表达式价格。供应商密钥保存在渠道。客户端上传素材、创建、查询和下载视频均使用网关 API key。
