# darl 服务器代理配置说明

本文记录 `darl` 服务器（局域网地址 `192.168.0.8`）为 NewAPI 配置 Mihomo 代理的当前方案。

## 当前架构

```text
NewAPI 容器
    │
    │ Minimax 渠道 15 的 proxy
    ▼
http://192.168.0.8:7897
    │
    ▼
Mihomo / Clash 节点
    │
    ▼
境外上游服务
```

- NewAPI：`http://192.168.0.8:3000`
- Mihomo 混合代理端口：`192.168.0.8:7897`
- Mihomo 配置：`/home/darl/.config/mihomo/proxy.yaml`
- Mihomo 数据目录：`/home/darl/.local/share/io.github.clash-verge-rev.clash-verge-rev`
- systemd 用户服务：`iku-mihomo.service`
- Minimax V2 渠道：渠道 ID `15`

代理只配置在 Minimax 渠道上，不会让 NewAPI 的所有流量都经过代理。

## 服务管理

通过 SSH 登录服务器：

```bash
ssh darl
```

查看服务状态：

```bash
systemctl --user status iku-mihomo.service
```

启动、停止和重启：

```bash
systemctl --user start iku-mihomo.service
systemctl --user stop iku-mihomo.service
systemctl --user restart iku-mihomo.service
```

确认开机自启：

```bash
systemctl --user is-enabled iku-mihomo.service
systemctl --user is-active iku-mihomo.service
```

查看日志：

```bash
journalctl --user -u iku-mihomo.service -f
```

服务文件位置：

```text
/home/darl/.config/systemd/user/iku-mihomo.service
```

`darl` 用户已启用 linger，因此用户级服务可以在没有交互式登录时运行。

## 代理配置

当前 Mihomo 配置使用：

```yaml
allow-lan: true
bind-address: 192.168.0.8
port: 7890
socks-port: 7898
mixed-port: 7897
```

NewAPI 渠道 15 的代理值为：

```text
http://192.168.0.8:7897
```

修改渠道配置后需要重启 NewAPI：

```bash
docker restart new-api
```

## 更新订阅

不要把订阅地址提交到 Git。更新时在服务器上临时下载，并覆盖 Mihomo 配置中的节点内容；更新后先做配置校验，再重启服务。

校验配置：

```bash
/home/darl/.local/opt/clash-verge-rev/usr/bin/verge-mihomo \
  -t \
  -d /home/darl/.local/share/io.github.clash-verge-rev.clash-verge-rev \
  -f /home/darl/.config/mihomo/proxy.yaml
```

校验成功后重启：

```bash
systemctl --user restart iku-mihomo.service
```

更新订阅后至少确认：

```bash
grep -c '^ *- name:' /home/darl/.config/mihomo/proxy.yaml
ss -lntp | grep ':7897'
```

如果订阅返回 `proxies: []`，说明订阅失效或服务端返回了空配置，不要接入 NewAPI。

## 验证代理

测试 HTTPS 代理：

```bash
curl -x http://192.168.0.8:7897 \
  --connect-timeout 10 \
  -sS -o /dev/null \
  -w 'HTTP %{http_code}, time %{time_total}s\n' \
  https://www.google.com
```

查看代理出口 IP：

```bash
curl -x http://192.168.0.8:7897 https://ipinfo.io/ip
```

预期结果是 HTTP 200，并返回非本地网络出口地址。

## 验证视频下载

视频下载接口需要 NewAPI API Token：

```bash
curl -H 'Authorization: Bearer <NEW_API_TOKEN>' \
  -o task.mp4 \
  'http://192.168.0.8:3000/v1/videos/<TASK_ID>/content'
```

成功时应返回 HTTP 200，并且文件类型为 MP4：

```bash
file task.mp4
```

该接口由 NewAPI 在服务器端请求上游并流式返回，浏览器不需要直接访问境外视频地址。

## 常见故障

### 7897 没有监听

```bash
systemctl --user restart iku-mihomo.service
ss -lntp | grep ':7897'
```

### 代理端口监听但访问失败

检查节点是否为空、节点域名是否能解析，以及服务日志：

```bash
journalctl --user -u iku-mihomo.service -n 100 --no-pager
getent ahosts <节点域名>
```

### 视频接口返回 502

依次检查：

1. Mihomo 服务是否为 `active`。
2. `192.168.0.8:7897` 是否能通过代理访问外网。
3. 渠道 15 的 `proxy` 是否仍为 `http://192.168.0.8:7897`。
4. 重启 NewAPI 使渠道缓存重新加载。
5. 查看 NewAPI 日志：

```bash
docker logs --tail 200 new-api
```

### 重启后代理没有启动

确认用户服务已启用，并确认 `darl` 用户的 linger 状态：

```bash
systemctl --user is-enabled iku-mihomo.service
loginctl show-user darl -p Linger
```

`Linger=yes` 才能保证用户级服务在无登录会话时自动启动。

## 安全注意事项

- 不要在 Git、工单、聊天记录或日志中公开订阅地址、节点密码和 API Token。
- 代理只绑定到局域网地址 `192.168.0.8`，不要改成公网监听，除非同时配置访问控制和防火墙。
- 订阅更新前保留旧配置备份，确认新配置有效后再替换。
- NewAPI 视频接口继续使用鉴权，不要把上游临时视频 URL 直接返回给未授权用户。
