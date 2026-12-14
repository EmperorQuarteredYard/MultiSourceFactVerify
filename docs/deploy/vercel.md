# Vercel 前端托管（F24 / D26）

> 用户端与管理端是两个独立 Vercel 项目；服务端只提供 API / WS / MCP，不托管静态产物。

## 1. 项目设置

| 项 | 用户端 | 管理端 |
|---|---|---|
| Root Directory | `web/user` | `web/admin` |
| Framework Preset | Vite | Vite |
| Node.js | 22.x | 22.x |
| Install Command | `cd ../.. && npm ci` | `cd ../.. && npm ci` |
| Build Command | `cd ../.. && npm run build` | `cd ../.. && npm run build:admin` |
| Output Directory | `dist` | `dist` |

`web/user/vercel.json` 与 `web/admin/vercel.json` 已写入同样的命令与 SPA 回退（`/(.*) → /index.html`）。

## 2. 环境变量

| 变量 | 值 | 说明 |
|---|---|---|
| `VITE_API_MODE` | `live` | 生产默认真实后端（D28）；demo 用 `?api=demo` |
| `VITE_API_BASE` | `https://api.msfv.liushang.cyou` | API 域名（D29）；WS 由同一地址替换为 `wss://` |

预览（Preview）部署建议只连演示后端：`VITE_API_MODE=demo`，或显式加 `?api=demo`。不要给预览环境生产 API Key。

## 3. 域名与访问控制

- 用户端绑定 `msfv.liushang.cyou`（或实际域名）；管理端绑定 `admin.msfv.liushang.cyou`。
- 管理端页面若需限制访问，使用 Vercel Deployment Protection；**API 的 IP 白名单仍在宿主机反代层**（`docs/deploy/proxy.md`）。
- API 域名按 D39 完成 ICP 备案后再对外提供 80/443。

## 4. 验收

1. `/` 与 `/admin` 打开后不再显示「演示模式」，请求指向 `VITE_API_BASE`。
2. 刷新任意前端路由（如 `/batches`）不 404（SPA 回退生效）。
3. 未登录可访问 `/privacy`、`/terms`。
4. 控制台无 CORS 错误；WS 能连到 `wss://api.msfv.liushang.cyou/ws`。
