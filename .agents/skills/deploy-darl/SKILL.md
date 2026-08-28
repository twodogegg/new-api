---
name: deploy-darl
description: Deploy the local new-api darl branch to the LAN host darl (192.168.0.8) by building a linux/amd64 Docker image on this Mac and rolling it out over SSH. Use when the user asks to deploy to darl, 部署到 darl, 更新局域网 new-api, roll out darl branch, or runs /deploy-darl.
---

# deploy-darl

把本机 `new-api` 仓库的 `darl` 分支部署到局域网机器 `darl`。

完整背景见 `references/deploy-doc.md`。事实以该文档与脚本默认值为准；不要臆造端口、路径或镜像名。

## 何时使用

- 用户改完代码，要求部署 / 更新到 darl
- 用户说 `/deploy-darl`、部署局域网、更新 NUC 上的 new-api

## 前置条件

- 本机：`git`、`bun`、`go`、`docker`、`ssh`/`scp`、`curl`
- SSH 别名 `darl` 可用（`192.168.0.8`，用户 `darl`）
- 远端已有 `/home/darl/services/new-api/docker-compose.yml` 与 `.env`（首次部署不靠此 skill 初始化）
- **不要**在 NUC 上 `docker pull`（Docker Hub 不通）；始终本机构建 amd64 再导入

## 标准流程

1. 确认当前工作区意图：默认部署 git ref `darl`（不是未提交脏改动）。若用户要部署未提交改动，先说明必须 commit，或征得同意后临时改用当前工作树方案。
2. 直接跑脚本，不要手抄文档里的分步命令：

```bash
bash "$GROK_SKILL_DIR/scripts/deploy.sh"
```

若没有 `GROK_SKILL_DIR`，用仓库内绝对/相对路径：

```bash
bash .grok/skills/deploy-darl/scripts/deploy.sh
```

3. 脚本成功后用健康检查确认（脚本默认已做；失败时再查日志）：

```bash
curl -sS http://192.168.0.8:3000/api/status
ssh darl 'docker compose -f /home/darl/services/new-api/docker-compose.yml ps'
```

期望：`"success":true`，`version` 形如 `darl-<shortsha>`。

4. 向用户回报：部署的 commit/version、健康检查结果、访问地址 `http://192.168.0.8:3000`。

## 脚本行为摘要

`scripts/deploy.sh` 固定顺序：

1. `git archive <branch>` 到 `/tmp/new-api-darl-src`，写入 `VERSION=darl-<sha>`
2. `bun install --frozen-lockfile` + 前端 `bun run build`
3. `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` 交叉编译静态二进制
4. 本机构建 `linux/amd64` 镜像，`--provenance=false --sbom=false`，打标签 `new-api:darl` 与 `new-api:darl-<sha>`
5. `docker save | gzip` → `scp` 到远端
6. 远端 `docker load` + `docker compose up -d`（保留数据卷）
7. 轮询 `/api/status` 直到成功

常用选项：

```bash
bash .grok/skills/deploy-darl/scripts/deploy.sh --dry-run
bash .grok/skills/deploy-darl/scripts/deploy.sh --branch darl
bash .grok/skills/deploy-darl/scripts/deploy.sh --keep-artifacts
bash .grok/skills/deploy-darl/scripts/deploy.sh --skip-health
```

## 禁止事项

- 不要读取或在聊天中粘贴远端 `.env`、密钥、cookie
- 不要在远端执行 `docker compose down -v`（会清空数据库）
- 不要在 NUC 上指望 `docker pull` 成功
- 不要把临时构建文件留在「中转运维」目录；脚本已使用 `/tmp`

## 故障排查（部署失败时）

| 现象 | 动作 |
| --- | --- |
| SSH 失败 | `ssh darl 'echo ok'` |
| 健康检查失败 | `ssh darl 'docker logs --tail 200 new-api'` |
| `docker save` digest 报错 | 确认构建带了 `--provenance=false --sbom=false` |
| postgres/redis 镜像丢失 | 见 `references/deploy-doc.md` 第 6 节平台 digest 导入方式 |

## 与线上 192.168.0.8:3000 的关系

这是 NUC 上的**另一套**实例，数据不互通。不要把本次部署说成更新了 `192.168.0.8:3000`。
