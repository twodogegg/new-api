# new-api 部署文档（darl 机器）

更新时间：2026-08-20

## 1. 当前状态

本地 `~/Github/new-api` 的 `darl` 分支已经部署到局域网机器 `darl`。

| 项 | 值 |
| --- | --- |
| SSH | `ssh darl`（`192.168.0.8`，用户 `darl`） |
| 源码 | 本机 `~/Github/new-api`，分支 `darl` |
| 提交 | `a0dda7cea`（`Merge branch 'main' into darl`，2026-08-15） |
| 运行版本 | `darl-a0dda7cea` |
| 访问地址 | http://192.168.0.8:3000 （直连）或统一入口 http://192.168.0.8/ |
| 部署目录 | `/home/darl/services/new-api` |
| 运行方式 | Docker Compose（`new-api` + PostgreSQL 15 + Redis 7） |
| 端口绑定 | 仅绑定 `192.168.0.8:3000`，不监听 `0.0.0.0` |
| 初始化 | 已完成（管理员 `admin`） |

本机浏览器打开 http://192.168.0.8:3000 后，按向导创建管理员账号即可。

> 这是局域网 HTTP 部署，`SESSION_COOKIE_SECURE=false`。日志里会提示生产环境应开启 Secure Cookie；当前只在内网用，可以先保持这样。如果以后上 HTTPS 域名，再改。

## 2. 为什么是本机构建、再导入 darl

`darl` 是一台 Ubuntu 24.04 NUC（x86_64，约 8GB 内存）。Docker 已安装，用户 `darl` 已在 `docker` 组。

但它访问 Docker Hub 失败（`registry-1.docker.io` EOF），本机又是 Apple Silicon，不能直接在 NUC 上 `docker compose build`。

因此采用：

1. 本机从 `darl` 分支构建管理前端（Bun + Rsbuild）和 `docs-new-api` 文档站
2. 本机交叉编译 `linux/amd64` 静态二进制
3. 本机做成 `linux/amd64` 镜像，文档静态文件放入镜像 `/docs`，由应用的 `/docs/` 路由提供
4. 连同 `postgres:15-alpine`、`redis:7-alpine` 一起 `docker save` 传到 NUC
5. 在 NUC 上 `docker load` + 强制重建 `new-api` 容器（保留数据卷）

NUC 上原有 `capcut-mate`（`192.168.0.8:30000`）和 `capcut-files`（`192.168.0.8:30001`）未改动。

## 3. 目录结构

```text
/home/darl/services/new-api/
├── docker-compose.yml      # 编排（含 clash-bypass，让 new-api 出网不走 Clash TUN）
├── .env                    # 数据库/Redis/Session 密钥，权限 600
├── .gitignore
├── data/                   # new-api 容器数据目录（绑定到 /data）
├── logs/                   # 应用日志（绑定到 /app/logs）
└── new-api-images.tar.gz   # 首次导入用的镜像包，约 190MB，确认稳定后可删
```

PostgreSQL / Redis 数据在 Docker volume：

- `new-api_pg_data`
- `new-api_redis_data`

密钥只放在 `.env`，不要拷到 Git，也不要贴到聊天。查看：

```bash
ssh darl 'cat /home/darl/services/new-api/.env'
```

## 4. 日常运维

所有命令都在 NUC 上执行，或通过 `ssh darl` 远程执行。

```bash
ssh darl
cd /home/darl/services/new-api

docker compose ps
docker compose logs -f --tail=100 new-api
docker compose restart new-api
docker compose down          # 停服务，不删数据卷
docker compose up -d         # 启动
```

健康检查：

```bash
curl -sS http://192.168.0.8:3000/api/status
```

正常时应看到 `"success":true`，`"version":"darl-a0dda7cea"`。

容器名：

- `new-api`
- `new-api-postgres`
- `new-api-redis`

## 5. 首次使用

1. 打开 http://192.168.0.8:3000
2. 走安装向导，创建 root 管理员
3. 登录后台后按需加渠道、分组、模型倍率

当前是全新库，没有从 `192.168.0.8:3000` 或本机 `one-api.db` 迁移数据。

## 6. 更新到新的 darl 分支代码

在本机执行（不要在 `中转运维` 目录留临时文件，用 `/tmp`）。

```bash
# 1) 导出源码
SRC=/tmp/new-api-darl-src
rm -rf "$SRC"
mkdir -p "$SRC"
cd ~/Github/new-api
COMMIT=$(git rev-parse --short darl)
git archive darl | tar -x -C "$SRC"
printf 'darl-%s\n' "$COMMIT" > "$SRC/VERSION"

# 2) 前端
cd "$SRC/web"
bun install --frozen-lockfile
DISABLE_ESLINT_PLUGIN=true VITE_REACT_APP_VERSION="darl-$COMMIT" bun run build

# 3) 文档站
cd "$SRC/docs-new-api"
bun install --frozen-lockfile
bun run build

# 4) 后端 linux/amd64
cd "$SRC"
GO111MODULE=on CGO_ENABLED=0 GOWORK=off GOOS=linux GOARCH=amd64 GOEXPERIMENT=greenteagc \
  go build -ldflags "-s -w -X 'github.com/QuantumNous/new-api/common.Version=darl-$COMMIT'" \
  -o /tmp/new-api-linux-amd64 .

# 5) 运行时镜像（必须关 provenance，否则 docker save 可能失败）
WORKDIR=/tmp/new-api-image
rm -rf "$WORKDIR"
mkdir -p "$WORKDIR"
cp /tmp/new-api-linux-amd64 "$WORKDIR/new-api"
cp -R "$SRC/docs-new-api/.vitepress/dist" "$WORKDIR/docs"
cat > "$WORKDIR/Dockerfile" <<'EOF'
FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata wget \
    && rm -rf /var/lib/apt/lists/* \
    && update-ca-certificates
COPY new-api /new-api
COPY docs /docs
ENV DOCS_DIR=/docs
EXPOSE 3000
WORKDIR /data
ENTRYPOINT ["/new-api"]
EOF
docker build --platform linux/amd64 --provenance=false --sbom=false \
  -t new-api:darl -t "new-api:darl-$COMMIT" "$WORKDIR"

# 6) 导出并传到 NUC
docker save new-api:darl | gzip -1 > /tmp/new-api-darl.tar.gz
scp /tmp/new-api-darl.tar.gz darl:/home/darl/services/new-api/

# 7) 在 NUC 加载并重建应用容器（数据卷保留）
ssh darl 'cd /home/darl/services/new-api && gzip -dc new-api-darl.tar.gz | docker load && printf "services:\n  new-api:\n    image: new-api:darl\n" > /tmp/new-api-darl-compose.override.yml && docker compose -f docker-compose.yml -f /tmp/new-api-darl-compose.override.yml up -d --force-recreate --no-deps new-api && rm -f /tmp/new-api-darl-compose.override.yml'
```

依赖镜像 `postgres:15-alpine`、`redis:7-alpine` 已经在 NUC 上。如果被 `docker image prune` 删掉，需要重新从本机导出这两个 `linux/amd64` 清单后再导入。注意不要直接 `docker pull xxx:tag` 再 `docker save` 多架构 index，应使用平台 digest：

- `redis@sha256:9702d01c1f10c3ea9f48211b4362e44f154ff02d063e6f7268eba804059f53bf`
- `postgres@sha256:a2c20749c564b4eb73a77bfda626f8a3cde1bbfae020fb97c616a00cdc1a2181`

然后 `docker tag` 成 `redis:7-alpine` / `postgres:15-alpine`。

## 7. 备份与回滚

备份数据库：

```bash
ssh darl 'docker exec new-api-postgres pg_dump -U root new-api' > ~/Desktop/new-api-darl-$(date +%Y%m%d).sql
```

停服务并删容器，但保留数据卷：

```bash
ssh darl 'cd /home/darl/services/new-api && docker compose down'
```

**危险：会清空数据库**

```bash
ssh darl 'cd /home/darl/services/new-api && docker compose down -v'
```

## 8. 故障排查

| 现象 | 处理 |
| --- | --- |
| 页面打不开 | `ssh darl 'docker compose -f /home/darl/services/new-api/docker-compose.yml ps'`，确认 `new-api` 为 `healthy` |
| `/api/status` 失败 | `ssh darl 'docker logs --tail 200 new-api'` |
| 数据库起不来 | `ssh darl 'docker logs --tail 200 new-api-postgres'` |
| 改完 `.env` 不生效 | `cd /home/darl/services/new-api && docker compose up -d` |
| 本机 `docker save` 报 `content digest ... not found` | 用平台 digest 拉 amd64 清单，或 `--provenance=false` 构建 |
| NUC `docker pull` EOF | 继续走本机导出导入，不要指望 NUC 直连 Docker Hub |
| 获取模型失败 `EOF`（如 synoralink.com） | NUC 开了 Clash Verge TUN + fake-ip。`new-api` 已强制不走代理：容器 DNS 用 `223.5.5.5`/`8.8.8.8`、关掉 IPv6，并由 `new-api-clash-bypass` 把 `172.17/16`、`172.18/16` 送回物理网卡直连。`synoralink.com` 仍写了 `extra_hosts`。 |

## 9. 和现有线上 NewAPI 的关系

`192.168.0.8:3000` 仍是原来的后台，这次是 **NUC 上的一套新实例**，数据不互通。

如果以后要把局域网实例接到域名 / HTTPS，需要至少：

- 反代到 `192.168.0.8:3000`
- `SESSION_COOKIE_SECURE=true`
- 配置 `SESSION_COOKIE_TRUSTED_URL` 为精确 HTTPS Origin
- 视情况设置 `TRUSTED_PROXIES`
- 在系统设置里把 `server_address` 改成对外地址
