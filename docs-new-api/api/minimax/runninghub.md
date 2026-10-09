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
| `prompt` | — | 必填，非空，最多 7,000 个 UTF-16 代码单元 |
| `seconds` | `10` | 整数，4–15 秒，也接受数字字符串 |
| `megapixels` | `0.2` | 首遍生成分辨率，0.1–16 MP |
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

管理员上传 `plugins/custom/runninghub-h3/plugin.js`，在类型 64 的 Task Plugin 渠道绑定 `runninghub-h3`，设置 RunningHub 地址与供应商密钥，并配置模型表达式价格。供应商密钥仅保存在渠道，客户端使用网关 API key。
