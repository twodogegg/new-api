# RunningHub MiniMax H3

RunningHub 工作流通过任务插件接入统一视频接口，模型名为 `runninghub-minimax-h3`。该模型使用工作流 `2093984226331938818`，参数与自部署的 `MiniMax-H3` 不同。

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
| `reference_images` | `[]` | 最多 6 个 RunningHub 上传返回的 `fileName`，按顺序对应 `<Picture 1>` 至 `<Picture 6>` |
| `reference_audio` | `[]` | 最多 3 个 RunningHub 上传返回的音频 `fileName` |
| `reference_video` | 空 | 一个 RunningHub 上传返回的视频 `fileName` |

仅接受 JSON。素材须先由调用方或可信后端上传到 RunningHub 的 `POST /task/openapi/upload`，取得 `data.fileName` 后再传入；此插件不会自动上传本地文件或下载参考 URL。不要向网关传入供应商 `apiKey`、`webappId`、原始 `nodeInfoList` 或其他未列出的字段。未提供的素材节点会清空，不沿用工作流的示例角色图。

示例参考图参数：

```json
{
  "model": "runninghub-minimax-h3",
  "prompt": "<Picture 1> 中的人物走进 <Picture 2> 中的场景",
  "seconds": 10,
  "reference_images": ["api/uploaded-person.jpg", "api/uploaded-scene.jpg"]
}
```

## 上传参考素材

调用顺序为：**上传本地素材 → 保存 `data.fileName` → 创建视频**。图片、音频和视频都使用同一个上传端点，每次上传一个文件。

### 地址与鉴权

素材上传请求直接发到 `https://www.runninghub.cn/task/openapi/upload`，不是网关 `/v1/videos`。使用 multipart 表单：

| 表单字段 | 值 |
| --- | --- |
| `apiKey` | RunningHub 供应商密钥，与网关渠道使用同一账号 |
| `fileType` | 固定为 `input`，图片、音频、视频均使用此值 |
| `file` | 本地文件内容 |

上传不使用 `Authorization: Bearer`。不要手动设置 multipart 的 `Content-Type`，让 HTTP 客户端生成 boundary。

**两种密钥用途不同**：供应商密钥供可信后端上传素材，网关 API key 供创建、查询和下载视频。只有网关 API key 无法调用这个供应商上传端点；当前网关未提供 RunningHub 素材上传代理。平台接入应由持有供应商密钥的后端上传，不把该密钥交给浏览器或最终用户。

### cURL：上传一张图片

先在可信后端配置环境变量 `RUNNINGHUB_API_KEY`。下面通过标准输入传入 cURL 配置，避免把密钥值放进命令行参数：

```bash
curl --fail-with-body --config - <<EOF
url = "https://www.runninghub.cn/task/openapi/upload"
request = "POST"
form = "apiKey=${RUNNINGHUB_API_KEY}"
form = "fileType=input"
form = "file=@./角色参考图.jpg"
EOF
```

上传音频或视频时，仅将最后一行的文件路径改为 `./参考音频.mp3` 或 `./参考视频.mp4`。实际文件格式和大小限制以 RunningHub 上传接口及此工作流支持的格式为准。

成功回包包含 `code: 0` 和 `data.fileName`，例如（文件名仅为示意）：

```json
{
  "code": 0,
  "msg": "success",
  "data": { "fileName": "api/uploaded-person.jpg" }
}
```

检查 HTTP 状态、`code` 和非空 `data.fileName` 后，再创建视频。必须原样传递返回的 `fileName`，不能换成原始文件名、本地路径或下载 URL。上传失败时先处理错误，不使用空文件名提交生成任务。

### 上传结果与创建参数的对应关系

| 上传素材 | 创建视频字段 | 填写方式 |
| --- | --- | --- |
| 图片 | `reference_images` | `fileName` 数组，最多 6 个，依次对应 `<Picture 1>` 至 `<Picture 6>` |
| 音频 | `reference_audio` | `fileName` 数组，最多 3 个 |
| 视频 | `reference_video` | 单个 `fileName` 字符串 |

### Python：上传图片、音频、视频并创建任务

需要 Python 3 和 `requests`（`python3 -m pip install requests`）。在可信后端配置 `RUNNINGHUB_API_KEY` 与 `NEWAPI_API_KEY` 两个环境变量，并准备示例中的三个本地文件。无需的素材可删除对应上传调用及创建参数。

```python
import os
from pathlib import Path

import requests


def upload(path):
    path = Path(path)
    with path.open("rb") as file:
        response = requests.post(
            "https://www.runninghub.cn/task/openapi/upload",
            data={"apiKey": os.environ["RUNNINGHUB_API_KEY"], "fileType": "input"},
            files={"file": (path.name, file)},
            timeout=120,
        )
    response.raise_for_status()
    body = response.json()
    filename = (body.get("data") or {}).get("fileName")
    if body.get("code") != 0 or not isinstance(filename, str) or not filename:
        raise RuntimeError("RunningHub 上传失败，请检查供应商错误码与文件格式")
    return filename


image = upload("角色参考图.jpg")
audio = upload("参考音频.mp3")
video = upload("参考视频.mp4")

response = requests.post(
    "https://api.darl.cn/v1/videos",
    headers={"Authorization": "Bearer " + os.environ["NEWAPI_API_KEY"]},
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

取得网关任务 ID 后，按下面的接口查询进度与下载视频。素材上传凭据只用于上面的 RunningHub 请求，不加入创建视频 JSON。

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

管理员上传 `plugins/custom/runninghub-h3/plugin.js`，在类型 64 的 Task Plugin 渠道绑定 `runninghub-h3`，设置 RunningHub 地址与供应商密钥，并配置模型表达式价格。生成任务的供应商密钥保存在渠道；素材上传后端另行安全配置同一账号的供应商密钥。客户端创建、查询和下载视频使用网关 API key。
