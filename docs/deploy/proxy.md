# 反向代理与访问控制（F25）

> 决策 D08：TLS 由宿主机 Caddy / Nginx 终止，应用不处理证书；管理端 IP 白名单在部署层实现（05 §2）。

## 1. 拓扑

```
浏览器 / 拓展 ──TLS(443)──▶ Caddy 或 Nginx（宿主机）
                                   │  HTTP
                                   ├──▶ 127.0.0.1:18080  MSFV-server（REST / WS / MCP）
                                   └──▶ （F24 完成后）静态页面在同一上游
```

- 只暴露 443；`18080` / `15432` / `16379` 只监听回环或内网，不映射到公网。
- **WebSocket** 走同一域名 `/ws`，Nginx 必须显式 `Upgrade` / `Connection`，Caddy 默认自动处理。
- **管理端**路径 `/admin/`（页面与 `/admin/v1/*` API）在代理层做 IP 白名单；应用内仍校验 `role=admin`，两层不互相替代。
- 代理层加 HSTS、`X-Content-Type-Options`、`Referrer-Policy`；不添加会破坏后端的请求头（如伪造 `X-Forwarded-For` 给鉴权用，当前实现不依赖该头）。
- 超时与正文大小：`proxy_read_timeout 120s` 覆盖 WS 与导出；`client_max_body_size 8m` 覆盖 5000 行 xlsx 入库（服务端限制 5000 条，实际请求远小于 8MB）。

## 2. Caddy

```bash
cp deploy/Caddyfile.example /etc/caddy/Caddyfile
# 把 msfv.example.com 与远程 IP 段改成实际值
caddy validate --config /etc/caddy/Caddyfile
systemctl reload caddy
```

- 示例中的 `@admin` matcher：路径 `/admin/*` 且来源不在白名单 → 403，不转发。
- 日志落到 `/var/log/caddy/msfv.log`（JSON，50MiB 滚动，保留 10 份）。

## 3. Nginx

```bash
cp deploy/nginx.conf.example /etc/nginx/nginx.conf
# 修改 server_name、证书路径、白名单网段
nginx -t && nginx -s reload
```

- `map $http_upgrade $connection_upgrade` 必须在 `http {}` 内，示例给的是完整主配置。
- `/admin/` location 同时覆盖管理端页面与 `/admin/v1/*`；`deny all` 必须在 `allow` 之后。
- 证书建议 certbot；续期后 `nginx -s reload`。

## 4. 验证清单

| 检查 | 命令 |
|---|---|
| TLS 与跳转 | `curl -I http://msfv.example.com`（应 301）、`curl -I https://msfv.example.com/healthz` |
| WebSocket | `msfv-smoke -base https://msfv.example.com -email … -password …`（hello/ping 走 TLS） |
| 管理端白名单 | 非白名单 IP 访问 `/admin/` 应 403；白名单内可打开页面并拿到 `/admin/v1/metrics` |
| 普通用户不能进管理端 | 普通账号登录 `/admin/` 应看到 403 提示（应用层），不是代理层的 403 |
| 大请求 | 5000 行入库请求不应被 413 拦截 |

> 本仓库的示例配置只做了花括号与关键指令的静态校验；**没有**在真实 Caddy / Nginx 上跑 `validate`/`nginx -t`
>（当前环境拉不到镜像）。上线前必须在目标机执行第 2/3 节的校验命令。
