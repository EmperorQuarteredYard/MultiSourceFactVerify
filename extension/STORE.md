# Chrome 应用商店发布材料（F27）

## 1. 基本信息

| 项 | 值 |
|---|---|
| 名称 | 多源事实核验 |
| 版本 | 与 `extension/package.json` 同步（打包脚本会校验与 `manifest.json` 一致） |
| 分类 | 生产力工具 / 工作流 |
| 语言 | 简体中文 |
| 短描述 | 在作业平台侧边栏读取待核验陈述、回填结论，并支持 xlsx 导入导出。 |
| 图标 | `extension/icons/icon{16,48,128}.png`（`node tools/gen-extension-icons.js` 可重新生成） |

## 2. 权限说明（审核必填）

| 权限 | 用途 |
|---|---|
| `storage` | 保存应用 key、档位与队列参数（`chrome.storage.local`，不同步到其他设备） |
| `sidePanel` | 常驻侧边栏工作台 |
| `tabs` / `tabGroups` | 为证据链接打开后台标签并归入「第{id}号」组 |
| `scripting` | 在目标页注入页面适配器、执行探测脚本 |
| `webNavigation` | 判断证据页导航完成 / 错误状态，仅记录状态码与最终 URL |
| `downloads` | 识别下载类证据链接，保存用户主动触发的导出文件 |
| `host_permissions: 作业平台域名` | 仅在目标作业平台注入 content script（D33）；域名在发布前填入 |
| `activeTab` / `optional_host_permissions` | 用户点击「探测」或主动授权后，临时读取证据页 |

- **不读取整页 HTML 上传**：只读取作业平台三张卡片的文本与四个表单控件，探测只上报标题与正文前 2000 字的命中结果。
- **不调用模型**：模型调用一律经用户配置的后端（`apiBase`），拓展只持有用户的 API Key。
- **key 不上传第三方**：存 `chrome.storage.local`，提供「清除本地数据」入口。

## 3. 隐私说明

- 本拓展是**辅助工具**，结论需人工复核，不替代平台判定（D37）。
- 采集：当前作业页的 `batch_id`、`fact_id`、待查证陈述；证据页的可达性与 `raw_key_text` 命中结果。
- 用途：生成标注任务、回填结论、辅助判断证据页是否可访问。
- 不采集：浏览历史、页面截图、账号密码、其他扩展数据。
- 数据保存：业务数据保存在用户配置的 MSFV 后端；本地只保存 key 与 UI 偏好。
- 联系方式：待补（运营邮箱）。

## 4. 发布前检查清单

1. `npm --prefix extension test` 全绿（含适配器、判定、xlsx、loop、打包）。
2. `npm --prefix extension run build` 后执行 `node tools/pack-extension.js --check`：
   - manifest 版本 / 权限与 03 §4.5 一致；
   - 构建产物齐全；
   - 包内文本未命中提示词关键词或 key 模式。
3. 在真实 Chrome `chrome://extensions` 加载解压目录，按 `extension/demo/platform.html` 回归：
   读取 → 回填 → 提交判据 → 下一题；再连真实后端跑 WS 链路。
4. 更新 `CHANGELOG`（待建）与商店截图（工作台 / 配置 / 证据染色）。
5. 权限有变化时单独说明原因；仅选择器表变更走服务端下发，不需要重新审核代码。

## 5. 版本与产物

- 产物：`dist-packages/msfv-extension-<version>.zip`（不入库）。
- 版本号规则：`MAJOR.MINOR.PATCH`；`manifest.version` 与 `package.json` 必须一致，打包脚本强制校验。
- 不包含 `test/`、源码映射与任何 `.env`。
