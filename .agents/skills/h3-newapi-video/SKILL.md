---
name: h3-newapi-video
description: 经 New API 统一视频入口调用 MiniMax-H3 及其 h3-goldfish、h3-singularity 部署（/v1/videos），支持文生、首尾帧、多参考、查询、下载、取消与二次采样。用于用户指定经网关调用 MiniMax-H3 系列时。
metadata:
  short-description: 经 New API 网关调用 MiniMax-H3
---

# MiniMax H3 网关视频

用此 Skill 经 New API 统一视频入口调用 MiniMax-H3 系列模型。网关地址和 `sk-` 密钥不写入 Skill、示例或仓库；从运行环境变量读取：`NEWAPI_BASE_URL` 与 `NEWAPI_VIDEO_KEY`。

`NEWAPI_BASE_URL` 是网关根地址（例如 `https://api.darl.cn`，无 `/v1` 后缀也可）。`NEWAPI_VIDEO_KEY` 是有视频模型权限的网关令牌（`sk-...`），不要在聊天、文件、日志或命令行历史中明文回显；优先用 `/newapi exec-token <token_id> -- ... __NEWAPI_TOKEN_<id>__ ...` 方式安全执行。

## 模型能力

- `MiniMax-H3`（默认）：官方量化原版底模 + FirstBlockCache 加速 + Sage Attention。
- `h3-goldfish`（金鱼模型）：固定部署 8 步；底模为文生视频与参数生视频融合的混合模型，兼顾两者优点；使用 Sage Attention、MysticXXX LoRA（去油腻感 + NSFW）、8 步加速和去油腻感 LoRA。客户端是否传入、以及传入何种 `num_inference_steps`，都会被忽略并强制为 8；不支持 `turbo`。
- `h3-singularity`（奇异模型）：底模为 `WarmBloodAban/Minimax-h3_Singularity`，是微调融合底模，支持 Ref2VA / I2V / T2V / V2V，改善远景脸、动态、运镜和清晰度；叠加 Motion Repair LoRA 提升动作连贯性，强度为 `0.7`。

## 调用

先执行 `sh scripts/install-cli.sh` 安装 `h3-newapi-video` 命令；安装器会把脚本复制到 `$HOME/.local/bin`，不包含任何机器路径、网关地址或密钥。脚本只从环境变量或 `--base-url` / `--api-key` 读取凭证，不记录或回显 Authorization 头，输出网关 JSON，非 2xx 直接失败。

```bash
export NEWAPI_BASE_URL='实际网关根地址'
export NEWAPI_VIDEO_KEY='实际网关令牌'
h3-newapi-video create --prompt '雨夜城市，电影感，缓慢推进' --ratio 16:9 --resolution 480P --duration 6
```

模型可选 `MiniMax-H3`（默认）、`h3-goldfish`（金鱼模型）和 `h3-singularity`（奇异模型）。`create` 默认显式传 `--resolution 480P`；网关首遍仅支持 `384P` / `480P` / `768P`，省略时网关按 `384P` 计费。`h3-goldfish` 始终使用 8 步，`--steps` 无论省略或传入任何值都会被忽略。需要本地素材时，先 `upload` 再 `file-url` 取 `url`，然后用该 `url` 调用 `create`；不要传 `mm_file://`、`asset://` 或 `file_*` ID。首尾帧、参考素材、轮询、取消、下载和二次采样的具体参数见 [references/api.md](references/api.md)。二采 `second-sample` 默认 `--target-resolution 768P`，支持升到 `1080P` 或 `2K`。

## 约束

- 提交生成、取消任务和二次采样都会改变远端状态并可能计费；只有在用户明确要求生成、取消或升清时执行。
- 生成前检查模型、比例和素材组合；文生视频不能使用 `adaptive`，首尾帧模式必须使用 `adaptive`，且不能与多模态参考混用。
- 网关统一入口不支持 `generate_audio`、`seed`、`guidance_scale`、`callback_url`、`negative_prompt`、`cfg_scale`、`aigc_watermark=true`；不要发送，显式传入会被 `400` 拒绝。
- 素材只接受公网 `http(s)` URL、Data URI，或经网关 `/v1/files` 上传后查询到的 `url`。参考图/视频/音频上限分别为 9/3/3，音频不能单独作为参考。
- `{id}` 始终是网关公开任务 ID（创建响应中的 `id`），不是上游任务 ID。查询、下载、取消和二次采样均使用该 ID；二次采样会创建新的公开任务 ID。
- 二次采样只能针对成功任务。先 `query` 确认 `succeeded`，再调用 `second-sample`，请求体不需要 `model`。
- 轮询用 `wait`；默认等待上限为 15 分钟。到时仍未结束时返回最后状态，不重复提交任务。

## 任务列表

使用同一个 New API `sk-` API key 查询该 key 创建的任务；不再使用登录态访问令牌或用户 ID：

```bash
export NEWAPI_BASE_URL='实际网关根地址'
export NEWAPI_VIDEO_KEY='实际网关令牌'
h3-newapi-video list --status succeeded --page 1 --size 20
```

脚本调用 `GET /api/task/token`，仅返回当前 API key 创建的任务。可选参数：`--status`、`--platform`、`--action`。

## 参考资料

- 需要素材上传、Turbo/LoRA、二采默认值或排错时，读取 [references/api.md](references/api.md)。
- 网关对外文档：`docs-new-api/api/minimax/index.md`、`docs-new-api/api/seedance/files.md`。改接口格式时同步更新对外文档。
