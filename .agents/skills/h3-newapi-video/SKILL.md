---
name: h3-newapi-video
description: 经 New API 统一视频入口调用本地部署的 MiniMax-H3 模型与预设（/v1/videos），支持文生、首尾帧、多参考、视频续接、查询、下载、取消与二次采样。用于用户指定经网关调用本地 H3 系列时。
metadata:
  short-description: 经 New API 网关调用 MiniMax-H3
---

# MiniMax H3 网关视频

用此 Skill 经 New API 统一视频入口调用本地部署的 MiniMax H3 系列模型；它不是 MiniMax 官方服务。网关地址和 `sk-` 密钥不写入 Skill、示例或仓库；从运行环境变量读取：`NEWAPI_BASE_URL` 与 `NEWAPI_VIDEO_KEY`。

`NEWAPI_BASE_URL` 是网关根地址（例如 `https://api.darl.cn`，无 `/v1` 后缀也可）。`NEWAPI_VIDEO_KEY` 是有视频模型权限的网关令牌（`sk-...`），不要在聊天、文件、日志或命令行历史中明文回显；优先用 `/newapi exec-token <token_id> -- ... __NEWAPI_TOKEN_<id>__ ...` 方式安全执行。


## Ultra 默认 / fast 采样与 Sol（2026-10-04）

| 速度档 | 总步数 | 一采 + 二采 | SolAttn |
| --- | --- | --- | --- |
| 默认（省略 speed_mode） | 16 | 12+4 | 关闭，不加载 Sol 节点 |
| fast | 12 | 8+4 | 开启，沿用当前 Sol 节点参数 |

以上适用于 Ultra 的 hybrid、singularity、10eros。10eros 的 fast 按本次要求从 12+4 改为 8+4，专属 Turbo 0.5 和 Res_multistep/simple 保持原配置。其余加速 LoRA 选择、Jev、参考匹配、首采分辨率映射及 LMS 1.5 倍放大保持现有配置。

Ultra 的 `sol_attn` 由速度档归一：默认 false，fast true，旧客户端显式传值不覆盖速度档。内部请求与 V2 请求均如此；创建、首尾帧、多参考与同模型续接共用实际模型链。关闭 Sol 时保留原 Mem Eff SageAttention。

仓库已修改。h35090 在本次核对时为 Stopped，尚未部署这一修订；服务器启动后需同步 18000/18010 并回读实际执行图。两份技能源与全局副本随仓库更新，SkillHub 新版发布等待服务器恢复。没有新增 GPU 成片画质实测。


## 模型能力

- `MiniMax-H3`（默认）：本地部署的 H3 原版底模 + FirstBlockCache 加速 + Sage Attention。可传 `--speed-mode full|normal|fast`：满血用 Mem Eff，正常再加 FirstBlockCache，极速加 Turbo LoRA 并走 8 步首采。
- `h3-goldfish`（金鱼模型）：仅 Ref2VA；底模为文生/参数生视频融合的混合模型，固定保留 MysticXXX LoRA。不传 `--speed-mode` 时固定完整 8 步；可传 `--speed-mode full|normal|fast`，极速档从 12 步 sigma 中采前 8 步。支持作为视频续接首段模型。
- `h3-singularity`（奇异模型）：仅 Ref2VA；底模为 `WarmBloodAban/Minimax-h3_Singularity`，固定保留 Motion Repair（0.7）和空间物理 LoRA（0.3）。可传 `--speed-mode full|normal|fast`，三档都走 8+4 双采放大；满血用 Mem Eff，正常加 SolAttnMiniMax，极速再加 Turbo v4 LoRA，不叠 FirstBlockCache。支持作为视频续接首段模型。
- `h3-fused`、`h3-qwen-nfsw-10eros`、`h3-qwen-nfsw-fused`、`h3-10eros`：不同融合/微调底模的 Ref2VA 变体；不支持文生或首尾帧模式。
- `h3-singularity-dualpass`、`h3-goldfish-dualpass`：Ref2VA 专用固定双采预设；单任务内首采 8 步、latent 放大后再采 4 步。不接受 `--speed-mode`、`--turbo`、额外 LoRA 或续接。
- `h3-singularity-quality`（奇异质量版）：仅 Ref2VA。使用 Singularity v1.3、SageAttention 与 FirstBlockCache Fast；叠加 `natural_face_speech_h3_lora_v2_500`（0.55）、`camera_motion_h3_lora_v1_3000_pruned`（0.30）、`better_motion_h3_lora_v1_500`（0.20）和 `Motion_Repair`（0.15）。`--steps` 可选 1–50，省略时为 20；不支持客户端 `--turbo`。
- `h3-singularity-fast`（奇异快速版）：仅 Ref2VA。使用 Singularity v1.3 Pruned、Mem Eff SageAttention、Pytorch attention backend、SolAttnMiniMax 和 Turbo v4 LoRA；首采为 beta 12 步中的前 8 步，二采放大 latent 后运行剩余 4 步。不传也无需传 `--turbo`。
- `h3-singularity-combat`（奇异战斗版）：仅 Ref2VA。使用 Singularity v1.3、SageAttention、FirstBlockCache Fast 和 `H3_Combat_V2` LoRA（1.0）；采用 `res_multistep + simple`，默认 20 步，`--steps` 可选 1–50；不支持客户端 `--turbo`。
- `h3-test-model`：仅 Ref2VA；固定 12 步（首采 8 步，latent 放大后再采 4 步），并按提示词自动选择工作流 LoRA。不能覆盖速度档、Turbo、额外 LoRA 或网关续接。

## Ultra 加速 LoRA 选择

创建时可用 `--turbo-lora default|lightx2v_8step|lightx2v_4step`，对应顶层 `turbo_lora`。省略沿用当前底模；LightX2V 自动按多参考/首尾帧选择 Ref2V/FL2V 文件，强度 1.0。10eros 只接受 default；singularity 仍仅多参考。同模型续接继承选择。

此选项仅替换加速 LoRA，仍走当前默认 12+4、所有底模 fast 8+4 的双采；文件名中的 4/8 步不代表本接口步数。LightX2V 与现有双采的组合尚未做 GPU 成片画质实测，不声称等同官方单采配方。具体文件见 [references/api.md](references/api.md#ultra-加速-lora-选择2026-10-04)。

## Ultra 底模选择（2026-10-04）

### 已部署状态

2026-10-04 已核对 h35090 的 18000 正式接口、18010 后台及共享 8000 公网入口：`minimax-h3-ultra` 已支持 `speed_mode=fast`，不能写成“仅 CLI 支持、服务端未部署”。公网校验请求的 fast 已通过模型/速度校验并进入素材 ID 校验；normal 被明确拒绝。该检查没有提交视频生成任务。

Ultra 只接受省略速度档或 fast；不要同时传 `turbo=true` 或手动内容 LoRA；加速 LoRA 用 `turbo_lora` 选择。网关是否透传扩展字段与 H3 上游是否部署是两个独立状态；New API 转发仍应单独核对。

使用 `--model minimax-h3-ultra --base-model hybrid|singularity|10eros`。省略底模时使用 hybrid；该参数只用于 Ultra。

| 底模 | 任务 | Turbo 强度 | 默认双采 | fast 双采 |
| --- | --- | --- | --- | --- |
| hybrid | 多参考、首尾帧 | 通用 v4 pruned 1.0 | 12+4，总 16 | 8+4，总 12 |
| singularity | 仅多参考 Ref2VA | 通用 v4 pruned 1.0 | 12+4，总 16 | 8+4，总 12 |
| 10eros | 多参考、首尾帧 | Eros beta5 专属 rank128 0.5 | 12+4，总 16 | 8+4，总 12 |

Ultra 默认关闭 SolAttn，fast 开启；使用 LMS latent 1.5 倍放大；`resolution` 是最终成片档位。默认参考匹配 max，`--speed-mode fast` 为 match。hybrid 保留 MysticXXX V1 0.5；其他底模不额外加载该金鱼风格 LoRA。10eros 使用 `res_multistep + simple`，不叠通用 Turbo、cache 或 spectrum；其他底模为 Euler + beta。

Jev 判断 POV、讲话、ASMR：POV 加 MMPOV 0.7；普通讲话加自然说话 v2 0.7；只有明确 ASMR 内容才加 ASMR 0.7，且排除自然说话。手持与 realism-people 不自动加载。不要给 Ultra 传 `--turbo`、full/normal、额外内容 LoRA 或覆盖固定步数；`--steps` 应省略，让服务端按速度档归一。

Ultra 必须带首尾帧或图片/视频参考；singularity 不接受首尾帧，hybrid/10eros 首尾帧必须 `--ratio adaptive`，且不能与参考素材混用。同模型续接继承底模；一个 Ultra 创建任务已经完成二采，不再调用独立 second-sample。

网关调用前确认当前渠道和令牌允许 `minimax-h3-ultra`，且网关确实将顶层 `base_model` 和 `turbo_lora` 透传给 H3 上游；本次已验证直连 18000/18010，未验证 New API 的新字段转发。上游发布不代表网关已经支持；若未透传，使用 h3-local-video 直连，不自动删掉字段或改成其他模型。下文的 13 个渠道模型是历史核对结果。

```bash
h3-newapi-video create --model minimax-h3-ultra --base-model 10eros \
  --prompt '<Picture 1> 的成年人物在窗边轻声讲话。' \
  --resolution 720P --duration 6 --ratio 16:9 \
  --media 'reference_image=https://media.example.com/person.png'
```

## 调用

先执行 `sh scripts/install-cli.sh` 安装 `h3-newapi-video` 命令；安装器会把脚本复制到 `$HOME/.local/bin`，不包含任何机器路径、网关地址或密钥。脚本只从环境变量或 `--base-url` / `--api-key` 读取凭证，不记录或回显 Authorization 头，输出网关 JSON，非 2xx 直接失败。

```bash
export NEWAPI_BASE_URL='实际网关根地址'
export NEWAPI_VIDEO_KEY='实际网关令牌'
h3-newapi-video create --prompt '雨夜城市，电影感，缓慢推进' --ratio 16:9 --resolution 480P --duration 6
```

2026-09-29 历史核对的 MiniMax 渠道发布 13 个模型（Ultra 是后续扩展，网关可用性需单独确认）：`MiniMax-H3`、`h3-goldfish`、`h3-singularity`、`h3-qwen-nfsw-10eros`、`h3-qwen-nfsw-fused`、`h3-fused`、`h3-10eros`、`h3-singularity-quality`、`h3-singularity-fast`、`h3-test-model`、`h3-singularity-combat`、`h3-singularity-dualpass` 和 `h3-goldfish-dualpass`。除 `MiniMax-H3` 外，其余模型均需 `reference_image` 或 `reference_video`，只走 Ref2VA。`MiniMax-H3`、`h3-goldfish`、`h3-singularity` 支持 `--speed-mode full|normal|fast`；奇异三档及两个独立双采模型都是首采 8 步、二采 4 步。质量版和战斗版省略 `--steps` 时为 20，允许 1–50；`h3-test-model` 固定 12 步，双采模型固定首采 8 步。`create` 默认显式传 `--resolution 480P`；本地上游首遍仅支持 `384P` / `480P` / `768P`，省略时网关按 `384P` 计费。需要本地素材时，先 `upload` 再 `file-url` 取 `url`，然后用该 `url` 调用 `create`；不要传 `mm_file://`、`asset://` 或 `file_*` ID。首尾帧、参考素材、轮询、取消、下载、续接和二次采样的具体参数见 [references/api.md](references/api.md)。二采 `second-sample` 默认 `--target-resolution 768P`，支持升到 `1080P` 或 `2K`。

```bash
h3-newapi-video create \
  --model h3-singularity-quality --steps 28 \
  --prompt '参考人物在暖色电影灯光下缓慢转身，稳定推镜。' \
  --ratio 16:9 --resolution 768P --duration 5 \
  --media 'reference_image=https://media.example.com/person.png'
```

## 视频续接

续接首段支持 `MiniMax-H3`、`h3-goldfish` 和 `h3-singularity`，且都必须带参考图片或参考视频并开启 `--enable-continuation`。续接只用于**同一场景中的连续剧情**，例如人物和环境保持不变、动作接着上一段发生。切换地点、时间或独立镜头时分别创建任务。即使剧情看起来连贯，也必须由用户明确说要使用视频续接/接续上一段后，才创建续接任务；普通视频生成请求不自动开启 `--enable-continuation` 或调用 `continue`。

用户明确触发后，AI 先按连续剧情写好每段脚本和提示词，再生成按顺序调用 CLI 的脚本。脚本先创建启用 Motion Context 的金鱼模型首段，等待成功后再续接；也可以把首段模型改为 `h3-singularity` 或 `MiniMax-H3`。后续段沿用同一场景的参考素材：

```bash
#!/usr/bin/env bash
set -euo pipefail

first_prompt='夜晚的小书店里，林岚站在窗边，雨滴沿玻璃滑落。门口铃声响起，她转头看向门口。保持米色风衣、发型、书架位置和暖色灯光一致，镜头缓慢向右移动。'
next_prompt='紧接上一段，仍是这间夜晚的小书店。林岚保持相同的米色风衣和发型，向门口迈出一步；门外的朋友推门进来。延续缓慢右移镜头，保持窗上雨滴、书架位置和室内暖色灯光一致。'

wait_success() {
  local task_id="$1"
  local wait_result
  wait_result=$(h3-newapi-video wait "$task_id")
  printf '%s\n' "$wait_result"
  if ! printf '%s\n' "$wait_result" | jq -s -e '.[-1].status == "succeeded"' >/dev/null; then
    printf '任务未成功，停止后续续接。\n' >&2
    return 1
  fi
}

first_json=$(h3-newapi-video create \
  --model h3-goldfish --prompt "$first_prompt" \
  --ratio 16:9 --resolution 480P --duration 6 \
  --enable-continuation \
  --media 'reference_image=https://media.example.com/bookshop.png')
first_id=$(printf '%s' "$first_json" | jq -er '.id')
printf '%s\n' "$first_json"
wait_success "$first_id"

next_json=$(h3-newapi-video continue "$first_id" \
  --prompt "$next_prompt" --duration 6 --reference-mode inherit)
next_id=$(printf '%s' "$next_json" | jq -er '.id')
printf '%s\n' "$next_json"
wait_success "$next_id"
```

示例中的参考图 URL 需要替换为实际素材地址，脚本依赖 `jq` 读取响应中的任务 ID。`continue` 不发送 `model`、`resolution` 或 `ratio`，会继承首段。`--reference-mode` 默认 `inherit`：`inherit` 只保留首段参考，`append` 叠加本段参考，`replace` 只使用本段参考。每段续接返回新的公开任务 ID；脚本应等待每段成功后再用新 ID 续接下一段。

## 多分镜自动续接

New API 网关的 `/v1/videos` 与 `h3-newapi-video` CLI 目前按单段任务记账和查询，尚未暴露上游 H3 的 `POST /v2/video_generation/storyboard-chain`，因此不能用 `h3-newapi-video create` 一次提交 2～5 个分镜并获得一个聚合任务 ID。不要把该上游路径拼到 `NEWAPI_BASE_URL` 上，也不要并发提交多个 `create` 来模拟链式续接。

用户要求以一个总任务查询多分镜时，使用 `h3-local-video` 技能直连已部署该端点的 H3 API（`H3_API_BASE_URL` / `H3_API_KEY`），按其分镜链示例提交与查询。若用户要求所有调用继续经过 New API 统一网关及其用量记录，则需等网关单独增加分镜链路由后再使用本技能调用。

## 约束

- 提交生成、视频续接、取消任务和二次采样都会改变远端状态并可能计费；只有在用户明确要求生成、续接、取消或升清时执行。
- 生成前检查模型、比例和素材组合；文生视频不能使用 `adaptive`，首尾帧模式必须使用 `adaptive`，且不能与多模态参考混用。
- 素材只接受公网 `http(s)` URL、Data URI，或经网关 `/v1/files` 上传后查询到的 `url`。参考图/视频/音频上限分别为 9/3/3，音频不能单独作为参考。
- `{id}` 始终是网关公开任务 ID（创建响应中的 `id`），不是上游任务 ID。查询、下载、取消、续接和二次采样均使用该 ID；续接与二次采样都会创建新的公开任务 ID。
- 二次采样只能针对成功任务。先 `query` 确认 `succeeded`，再调用 `second-sample`，请求体不需要 `model`。
- 续接首段仅支持 `MiniMax-H3`、`h3-goldfish`、`h3-singularity`；创建时必须使用 `--enable-continuation` 且带参考图片、参考视频或与其配对的参考音频。首段和后续每段必须先成功。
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
