---
name: h3-newapi-video
description: 经 New API 统一视频入口调用 MiniMax H3 视频模型（h3-nsfw、h3-nsfw-opt、minimax-h3-flash），支持文生、多参考图/视频/音频、视频续接、独立二次采样、查询、下载与取消。用于用户指定经网关调用 H3 系列时。
metadata:
  short-description: 经 New API 网关调用 H3 视频（nsfw / Flash）
---

# MiniMax H3 网关视频

用此 Skill 经 New API 统一视频入口调用 H3 视频模型；它不是 MiniMax 官方服务。网关地址和 `sk-` 令牌不写入 Skill、示例或仓库，从运行环境变量读取：`NEWAPI_BASE_URL` 与 `NEWAPI_VIDEO_KEY`。

- 当前对外文档：<https://5efxw3glih.apifox.cn/>，基础地址 `https://newapi.myaigf.cfd`。换站或换部署时先回读该站文档与 `GET /v1/models`，不要凭本文件推断。
- `NEWAPI_BASE_URL` 是网关根地址（例如 `https://newapi.myaigf.cfd`，不要带 `/v1` 后缀）。
- `NEWAPI_VIDEO_KEY` 是有对应模型权限的网关令牌（`sk-...`），不要在聊天、文件、日志或命令行历史中明文回显；优先用 `/newapi exec-token <token_id> -- ... __NEWAPI_TOKEN_<id>__ ...` 方式安全执行。

## 模型

| 模型 | 上游 | 分组 | 时长 | 分辨率 | 画幅 |
| --- | --- | --- | --- | --- | --- |
| `h3-nsfw` | 本地部署 H3 | vip | 4–15 秒，默认 10 | `480P` / `768P` | `16:9` / `9:16` |
| `h3-nsfw-opt` | 本地部署 H3，提交前自动优化提示词 | vip | 同上 | 同上 | 同上 |
| `minimax-h3-flash` | RunningHub Flash | default、vip | 4–15 秒，默认 5 | `480P` / `768P`（无 1080P） | `16:9` / `9:16`，有参考素材时可用 `adaptive` 等 |

- 三个模型都支持参考图片最多 9 张、参考视频最多 3 段、参考音频最多 3 段；音频不能作为唯一素材。
- 都不支持首帧/尾帧；不需要首尾帧能力时不要引用 `first_frame_image` / `last_frame_image`。
- 只有本地 H3（`h3-nsfw` / `h3-nsfw-opt`）支持续接、独立二次采样和取消。
- 可用模型以 `GET /v1/models` 与令牌分组实际权限为准；其他部署可能另有模型名，不要与本表混用。

## 调用

先执行 `sh scripts/install-cli.sh` 安装 `h3-newapi-video` 命令；安装器把脚本复制到 `$HOME/.local/bin`，不含任何机器路径、网关地址或密钥。脚本只从环境变量或 `--base-url` / `--api-key` 读取凭证，输出网关 JSON，非 2xx 直接失败。

```bash
export NEWAPI_BASE_URL='要调用的网关根地址'
export NEWAPI_VIDEO_KEY='实际网关令牌'
h3-newapi-video create --model h3-nsfw --prompt '参考图中的人物自然转头，镜头缓慢推进。' \
  --seconds 5 --size 768P --ratio 9:16 \
  --image 'https://media.example.com/reference.jpg'
```

请求统一使用 `prompt`、`seconds`、`size`、`ratio`、`images` 与 `metadata.reference_video` / `metadata.reference_audio`；同义字段（`duration`、`resolution`、`aspect_ratio`、`reference_images`）不要与它们同时传入。提示词中可用 `<Picture 1>`、`<Video 1>`、`<Audio 1>` 按顺序指代参考素材。

## 参考素材

- 本地 H3 只接受上游可直接下载的公网 `http(s)` URL；本地文件请先放到可公网访问的位置，不要传本地路径、`file_*` ID、`mm_file://`、`asset://` 或 Base64。
- RunningHub 模型除公网 URL 外，还接受 `POST /runninghub/v1/h3/assets` 上传后返回的 `fileName`（形如 `api/…`）。用 `h3-newapi-video upload <本地文件>` 上传，返回值里的 `fileName` 放进 `images`、`metadata.reference_video` 或 `metadata.reference_audio`；有效期 86400 秒。
- 本地 H3 与 RunningHub 的素材句柄不通用：RunningHub 的 `fileName` 不能用于 `h3-nsfw`。

## 视频续接

续接只用于**同一场景中的连续剧情**：人物与环境保持一致、动作接着上一段。切换地点、时间或独立镜头时分别创建任务。即使剧情看起来连贯，也必须由用户明确要求续接后才创建续接任务；普通生成请求不自动开启续接。

首段默认已经保存续接数据（`enable_continuation` 默认为 true），显式传 `--no-continuation` 或 `enable_continuation: false` 的首段无法续接。首段成功后才能续接，模型必须与原任务一致；续接请求不接受首尾帧。

```bash
h3-newapi-video continue task_xxx \
  --prompt '紧接上一段，人物继续微笑，目光转向镜头。' \
  --seconds 4 --reference-mode inherit
```

| 参数 | 说明 |
| --- | --- |
| `seconds` | 必填，本段时长 4–30 秒 |
| `reference_mode` | `inherit`（默认）继承上一段参考素材；`append` 保留上一段并追加本段素材；`replace` 只用本段素材 |

续接返回新的任务 ID，每段都是独立视频文件；再续接时用上一段返回的 ID。需要按顺序连做多段时，先写好每段脚本与提示词，再生成逐段等待成功的脚本：

```bash
#!/usr/bin/env bash
set -euo pipefail

first_prompt='夜晚的小书店里，林岚站在窗边，雨滴沿玻璃滑落。门口铃声响起，她转头看向门口。'
next_prompt='紧接上一段，仍是这间夜晚的小书店。林岚向门口迈出一步，门外的朋友推门进来。'

first_json=$(h3-newapi-video create --model h3-nsfw --prompt "$first_prompt" \
  --seconds 5 --size 768P --ratio 16:9 \
  --image 'https://media.example.com/bookshop.png')
first_id=$(printf '%s' "$first_json" | jq -er '.id')
h3-newapi-video wait "$first_id"

next_json=$(h3-newapi-video continue "$first_id" --prompt "$next_prompt" --seconds 5 --reference-mode inherit)
next_id=$(printf '%s' "$next_json" | jq -er '.id')
h3-newapi-video wait "$next_id"
```

`wait` 每行输出一次查询结果，成功返回 0，失败/取消/超时返回非 0；脚本依赖 `jq` 读取任务 ID。

## 独立二次采样

首采成功且上游仍保留 latent 时，可对同一任务做独立二采，得到新任务 ID；目标分辨率不能低于首采，且不会覆盖首采结果。

```bash
h3-newapi-video second-sample task_xxx --size 1080P --dit-steps 4 --redraw 保真
```

`size` 可选 `480P` / `720P` / `768P` / `1080P`，默认 `768P`；`dit_steps` 1–8，默认 4；`scale` 1–4，省略时按目标尺寸自动计算；`redraw` 为 `保真` 或 `标准`，默认 `保真`。

## 查询、下载与取消

```bash
h3-newapi-video query task_xxx
h3-newapi-video wait task_xxx
h3-newapi-video download task_xxx --output result.mp4
h3-newapi-video cancel task_xxx
```

状态为 `queued`、`processing`、`succeeded`、`failed`、`cancelled`；成功后响应带相对 `video_url`（`/v1/videos/{id}/content`），下载必须带同一令牌。`progress` 是 0–100 的采样进度，完成判断只看 `status`。

`cancel` 只对本地 H3 的排队中或生成中任务有效；**主动取消不退款**，已结束任务不能取消。

## 约束

- 提交生成、续接、二采和取消都会改变远端状态并可能计费；只有用户明确要求时才执行。
- 首帧/尾帧、`num_inference_steps`、`speed_mode`、`turbo`、`lora_*` 等字段不属于当前文档的这套接口，不要传。
- 网关 `/v1/videos` 按单段任务记账；上游 H3 的多分镜接口（`/v2/video_generation/storyboard-chain`）没有对应的网关路由，需要单个聚合任务时改用 `h3-local-video` 直连部署该路由的服务。
- 素材地址如含有效期或允许持有者访问，请自行妥善保管；历史任务的上游记录或 latent 不存在时无法续接或二采。
- 排错：401/403 查令牌与分组；400/422 查模型、字段、素材 URL、时长与分辨率；404 查任务/文件 ID 是否属于当前账号；503 `system_memory_overloaded` 表示内存限流，稍后重试。

## 参考资料

- 字段、端点、错误码与直连对照：[references/api.md](references/api.md)
- 网关对外文档仓库路径：`docs-new-api/api/minimax/h3-nsfw.md`；改接口格式时同步更新对外文档与本 Skill。
