---
name: h3-newapi-video
description: 经 New API 统一视频入口调用本地部署的 MiniMax-H3、h3-goldfish、h3-singularity 及 Singularity 质量/快速/战斗预设（/v1/videos），支持文生、首尾帧、多参考、视频续接、查询、下载、取消与二次采样。用于用户指定经网关调用本地 H3 系列时。
metadata:
  short-description: 经 New API 网关调用 MiniMax-H3
---

# MiniMax H3 网关视频

用此 Skill 经 New API 统一视频入口调用本地部署的 MiniMax H3 系列模型；它不是 MiniMax 官方服务。网关地址和 `sk-` 密钥不写入 Skill、示例或仓库；从运行环境变量读取：`NEWAPI_BASE_URL` 与 `NEWAPI_VIDEO_KEY`。

`NEWAPI_BASE_URL` 是网关根地址（例如 `https://api.darl.cn`，无 `/v1` 后缀也可）。`NEWAPI_VIDEO_KEY` 是有视频模型权限的网关令牌（`sk-...`），不要在聊天、文件、日志或命令行历史中明文回显；优先用 `/newapi exec-token <token_id> -- ... __NEWAPI_TOKEN_<id>__ ...` 方式安全执行。

## 模型能力

- `MiniMax-H3`（默认）：本地部署的 H3 原版底模 + FirstBlockCache 加速 + Sage Attention。可传 `--speed-mode full|normal|fast`：满血用 Mem Eff，正常再加 FirstBlockCache，极速加 Turbo LoRA 并走 8 步首采。
- `h3-goldfish`（金鱼模型）：底模为文生视频与参数生视频融合的混合模型，固定保留 MysticXXX LoRA。旧请求不传 `--speed-mode` 时固定完整 8 步；可传 `--speed-mode full|normal|fast`，满血用 Mem Eff，正常加 FirstBlockCache，极速加 Turbo v4 LoRA 并从 12 步 sigma 中采前 8 步。
- `h3-singularity`（奇异模型）：底模为 `WarmBloodAban/Minimax-h3_Singularity`。支持 Ref2VA；固定保留 Motion Repair（0.7）和空间物理 LoRA（0.3）。可传 `--speed-mode full|normal|fast`，三档都走 8+4 双采放大；满血用 Mem Eff，正常加 SolAttnMiniMax，极速再加 Turbo v4 LoRA，不叠 FirstBlockCache。
- `h3-singularity-quality`（奇异质量版）：仅 Ref2VA。使用 Singularity v1.3、SageAttention 与 FirstBlockCache Fast；叠加 `natural_face_speech_h3_lora_v2_500`（0.55）、`camera_motion_h3_lora_v1_3000_pruned`（0.30）、`better_motion_h3_lora_v1_500`（0.20）和 `Motion_Repair`（0.15）。`--steps` 可选 1–50，省略时为 20；不支持客户端 `--turbo`。
- `h3-singularity-fast`（奇异快速版）：仅 Ref2VA。使用 Singularity v1.3 Pruned、Mem Eff SageAttention、Pytorch attention backend、SolAttnMiniMax 和 Turbo v4 LoRA；首采为 beta 12 步中的前 8 步，二采放大 latent 后运行剩余 4 步。不传也无需传 `--turbo`。
- `h3-singularity-combat`（奇异战斗版）：仅 Ref2VA。使用 Singularity v1.3、SageAttention、FirstBlockCache Fast 和 `H3_Combat_V2` LoRA（1.0）；采用 `res_multistep + simple`，默认 20 步，`--steps` 可选 1–50；不支持客户端 `--turbo`。

## 调用

先执行 `sh scripts/install-cli.sh` 安装 `h3-newapi-video` 命令；安装器会把脚本复制到 `$HOME/.local/bin`，不包含任何机器路径、网关地址或密钥。脚本只从环境变量或 `--base-url` / `--api-key` 读取凭证，不记录或回显 Authorization 头，输出网关 JSON，非 2xx 直接失败。

```bash
export NEWAPI_BASE_URL='实际网关根地址'
export NEWAPI_VIDEO_KEY='实际网关令牌'
h3-newapi-video create --prompt '雨夜城市，电影感，缓慢推进' --ratio 16:9 --resolution 480P --duration 6
```

模型可选 `MiniMax-H3`（默认）、`h3-goldfish`、`h3-singularity`、`h3-singularity-quality`、`h3-singularity-fast` 和 `h3-singularity-combat`。基础模型 `MiniMax-H3`、`h3-goldfish`、`h3-singularity` 支持 `--speed-mode full|normal|fast`；其中奇异三档和独立 `h3-singularity-fast` 都是首采 8 步、二采 4 步。质量版和战斗版只接受 Ref2VA，需提供 `reference_image` 或 `reference_video`；省略 `--steps` 时为 20，传入可选 1–50。`create` 默认显式传 `--resolution 480P`；本地上游首遍仅支持 `384P` / `480P` / `768P`，省略时网关按 `384P` 计费。需要本地素材时，先 `upload` 再 `file-url` 取 `url`，然后用该 `url` 调用 `create`；不要传 `mm_file://`、`asset://` 或 `file_*` ID。首尾帧、参考素材、轮询、取消、下载、续接和二次采样的具体参数见 [references/api.md](references/api.md)。二采 `second-sample` 默认 `--target-resolution 768P`，支持升到 `1080P` 或 `2K`。

```bash
h3-newapi-video create \
  --model h3-singularity-quality --steps 28 \
  --prompt '参考人物在暖色电影灯光下缓慢转身，稳定推镜。' \
  --ratio 16:9 --resolution 768P --duration 5 \
  --media 'reference_image=https://media.example.com/person.png'
```

## 视频续接

续接读取首段保存的运动上下文，不会把导出的 MP4 作为输入。先用 `MiniMax-H3` 创建带参考图片或参考视频的首段，并加 `--enable-continuation`；该字段由当前本地 H3 V2 API 接收，用于保存 Motion Context。首段成功后，使用返回的网关公开任务 ID 调用 `continue`：

```bash
h3-newapi-video create \
  --prompt '参考人物站在办公室里。' \
  --ratio 16:9 --resolution 768P --duration 5 \
  --enable-continuation \
  --media 'reference_image=https://media.example.com/person.png'

h3-newapi-video wait task_首段ID
h3-newapi-video continue task_首段ID \
  --prompt '参考人物走进咖啡馆。' --duration 6 \
  --reference-mode append \
  --media 'reference_image=https://media.example.com/cafe.png' \
  --steps 20
```

`continue` 不发送 `model`、`resolution` 或 `ratio`，会继承首段。`--reference-mode` 默认 `inherit`：`inherit` 只保留首段参考，`append` 叠加本段参考，`replace` 只使用本段参考。每段续接返回新的公开任务 ID；确认成功后可用该 ID 继续续接。

## 约束

- 提交生成、视频续接、取消任务和二次采样都会改变远端状态并可能计费；只有在用户明确要求生成、续接、取消或升清时执行。
- 生成前检查模型、比例和素材组合；文生视频不能使用 `adaptive`，首尾帧模式必须使用 `adaptive`，且不能与多模态参考混用。
- 素材只接受公网 `http(s)` URL、Data URI，或经网关 `/v1/files` 上传后查询到的 `url`。参考图/视频/音频上限分别为 9/3/3，音频不能单独作为参考。
- `{id}` 始终是网关公开任务 ID（创建响应中的 `id`），不是上游任务 ID。查询、下载、取消、续接和二次采样均使用该 ID；续接与二次采样都会创建新的公开任务 ID。
- 二次采样只能针对成功任务。先 `query` 确认 `succeeded`，再调用 `second-sample`，请求体不需要 `model`。
- 续接仅支持 `MiniMax-H3` 首段；首段创建时必须使用 `--enable-continuation` 且带参考图片、参考视频或与其配对的参考音频。首段和后续每段必须先成功。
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
