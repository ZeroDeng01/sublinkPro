[English](mcp.md) | 简体中文

# 使用 MCP 连接 AI 客户端

以管理员身份打开 **外部接入 → MCP**，填写客户端能访问的地址，启用 MCP 并保存。只填写协议、主机和可选端口。服务通过 `/api/mcp` 提供 Streamable HTTP。

- **本机**可填写 `http://localhost:3000` 或 `http://127.0.0.1:8000`，端口以实际入口为准。
- **局域网**可填写设备的私有 IP，例如 `http://192.168.1.20:8000`。HTTP 支持回环、IPv4 私有地址和 IPv6 ULA 地址。本机和局域网的 HTTP 客户端使用 MCP 密钥。内网 HTTP 反代需保留原始 `Host` 和端口，并传递真实客户端 IP。用域名接入时请配置 HTTPS。
- **公网和 OAuth** 入口使用 HTTPS，例如 `https://sublink.example.com`。HTTPS 反向代理需要保留请求的 `Host`，设置 `X-Forwarded-Proto: https` 并传递真实客户端 IP。将代理地址加入 [可信反向代理配置](../configuration.zh-CN.md#反向代理与真实-ip)，并转发 `/api/mcp`、`/api/mcp/oauth/*`、两个 `/.well-known/oauth-*` 发现路径及 Web 同意页面。

**MCP 限流**按每把密钥或每项 OAuth 授权分别计数。默认全部请求每秒 30 次、突发 120 次，工具调用每秒 5 次、突发 30 次。调用工具时同时受两组额度约束。调整后保存即可生效。认证失败和 OAuth 端点使用独立的固定额度。

## 选择权限

撤销密钥、客户端或授权后，客户端即失去访问权限。记录失效后可点击 **删除**。删除已撤销的 OAuth 客户端会同时清理其授权及待确认请求。

每个 MCP 密钥和 OAuth 授权都可独立配置模块权限。**无权限**会隐藏该模块工具并拒绝直接调用。**只读**允许查询。**读写**允许查询和该模块支持的更改。例如，可给 AI 开放节点和订阅读写，同时将系统设置设为只读。

创建密钥和注册 OAuth 客户端时都默认选中 **常规模块只读**。选 **常规模块读写** 可一次开启支持写入的模块，展开 **查看或调整权限** 可逐项修改。切回预设会重新应用该预设。敏感导出、远程备份传输和数据恢复需要在明细中单独授权。

| 模块 | 读操作 | 写操作 |
| --- | --- | --- |
| 仪表盘和系统监控 | 总览、节点和质量统计、运行状态 | |
| 节点 | 筛选、排序、分页、协议元数据、按 ID 选择和 IP 缓存统计 | 导入和编辑节点链接及协议字段，修改分组、填充国家、设置前置代理和清除 IP 缓存 |
| 订阅 | 订阅列表、有序选择、已保存订阅和链式规则预览 | 创建、修改、复制、删除，调整节点、分组和机场顺序，管理链式规则 |
| 订阅分享 | 分享状态、已绑定设备和脱敏访问日志 | 单条或批量创建、编辑、删除分享，轮换令牌并管理设备 |
| 机场 | 脱敏摘要、流量用量和分组排序 | 拉取已保存的机场、刷新用量、修改分组和拉取计划、删除机场记录并保留节点 |
| 检测中心 | 检测项目、方案和自动任务及其最新状态 | 管理检测方案和独立任务，设置调度，或按选定节点和保存范围启动检测 |
| 规则集 | 列表、内容、已发布下载地址和抓取代理预设 | 新增、编辑、删除、刷新规则集，配置和测试抓取代理 |
| 模板和脚本 | 列表、内容、引用情况、模板规则预设和内联 ACL 转换 | 新增、替换和删除 |
| 标签 | 标签、分组、自动规则和节点标签 | 管理标签及规则，后台执行规则，修改节点标签 |
| Host 和国家规则 | Host 映射、DNS 设置、国家规则、匹配测试和导出 | 管理记录、全量替换、固定 Host、修改 Host 和 DNS 设置 |
| 任务中心 | 列表、筛选、运行进度、统计和节点流量明细 | 停止任务，按截止时间清理历史任务 |
| Webhook 和 Telegram | 脱敏配置和运行状态 | 修改已有 Webhook 的常规设置、发送测试通知、删除 Webhook，测试或重连 Telegram |
| 代理网关 | 设置、健康、监听、账户、路由和连接 | 修改常规设置、监听器、路由和已有账户，启停网关、发起探测并管理连接 |
| Cloudflare Tunnel | 安装、凭据配置和运行状态 | 设置自动启动，启动或停止已配置的隧道 |
| AI 助手 | 模型、请求偏好和配置状态 | 调整偏好，从已配置服务发现模型或测试连接 |
| Sub-Store | 生效设置和支持的转换目标 | 测试已配置的连接 |
| 系统备份和数据恢复 | 备份计划和文件、数据库类型、恢复状态 | 设置本地备份计划、创建备份、测试或上传到已配置的远端、恢复已有备份 |
| GeoIP | 代理配置状态、数据库信息和下载进度 | 切换代理使用状态、从已保存的地址下载或取消下载 |
| 个人资料和订阅设置 | 个人资料、版本、订阅地址、去重、全局节点处理和基础模板 | 修改昵称和已支持的订阅设置 |

导出私有节点或订阅链接需要对应模块的读权限，并额外授予 `sensitive_export:read`。OAuth 同意页默认不选中该权限。

发起后台任务后，可用返回的 ID 调用 `tasks_get_own` 查询进度。上传远程备份需要 `backup_transfer:write`。恢复备份需要 `recovery:write` 和 `confirmReplace: true`。整库替换会撤销 MCP 密钥及授权，恢复后可在 Web 任务中心查询结果。保存或启动带机场前置更新的检测任务时，还需要 `airports:write`。

可用 `web_action_open` 打开需要登录的页面，完成凭据管理、新增机场连接、网关密码管理或模板 AI 编辑会话。下载备份 ZIP、上传迁移文件和远程 ACL 转换也在 Web 页面完成。MCP 订阅预览使用已保存的订阅。[路由覆盖表](../../../services/mcp/coverage.tsv)记录完整覆盖、部分开放和 Web 操作。关闭 MCP 开关会立即停止远程访问。

## Codex 和 Claude Code

创建 MCP 密钥并选择需要的模块权限。密钥只显示一次。可以填写未来的到期时间或勾选 **永久有效**。未勾选且留空日期时，默认 90 天后到期。任何密钥都可以在管理页撤销。将密钥存入客户端环境变量 `SUBLINK_MCP_TOKEN`。管理页可复制使用已保存地址的配置。

Codex 的 `config.toml`

```toml
[mcp_servers.sublinkpro]
url = "https://sublink.example.com/api/mcp"
bearer_token_env_var = "SUBLINK_MCP_TOKEN"
```

Claude Code 的 `.mcp.json`

```json
{
  "mcpServers": {
    "sublinkpro": {
      "type": "http",
      "url": "https://sublink.example.com/api/mcp",
      "headers": { "Authorization": "Bearer ${SUBLINK_MCP_TOKEN}" }
    }
  }
}
```

[Codex MCP 配置](https://learn.chatgpt.com/docs/extend/mcp?surface=cli) · [Claude Code MCP 配置](https://code.claude.com/docs/en/mcp)

## GoLand 和 JetBrains AI Assistant

在 GoLand 的 **设置 → 工具 → AI Assistant → Model Context Protocol (MCP)** 中新增 **HTTP** 服务器。点击 SublinkPro 的 **通用配置**，复制 Streamable HTTP 的 JSON，将 `YOUR_MCP_KEY` 换成新建的 MCP 密钥。若使用下方示例，还需将 `url` 改成实际 MCP 接入地址。

```json
{
  "mcpServers": {
    "sublinkpro": {
      "type": "streamable-http",
      "url": "https://sublink.example.com/api/mcp",
      "headers": { "Authorization": "Bearer YOUR_MCP_KEY" }
    }
  }
}
```

SublinkPro 会通过一次 `tools/list` 返回当前凭证允许使用的全部工具，以兼容 GoLand 等的工具发现。未带密钥的请求会收到 HTTP 401。收到 429 时，查看响应的 `Retry-After` 和 `X-Sublink-MCP-Rate-Limit`。支持该响应头的版本会用 `authentication` 标记认证失败限流，用 `transport` 标记请求限流。遇到认证限流时检查密钥。在新版仍收到没有该响应头的 429 时检查反向代理的限流规则。GoLand 自身连接 MCP 地址需要代理时，在 **设置 → 外观与行为 → 系统设置 → HTTP 代理** 中配置。

[JetBrains Streamable HTTP 示例](https://www.jetbrains.com/help/ai-assistant/codex-agent.html) · [GoLand HTTP 代理](https://www.jetbrains.com/help/go/settings-http-proxy.html)

## ChatGPT OAuth

在具备自定义 MCP 连接权限的工作区选择 OAuth 和动态工具发现。复制 ChatGPT 提供的回调地址，在 **外部接入 → MCP → OAuth 客户端**中注册。选择模块权限上限，再把生成的客户端 ID 和密钥填入 ChatGPT。连接时登录 SublinkPro 并选择要授予的权限。同意页默认选择各模块的只读权限，可在客户端上限内明确授权写入。

SublinkPro 使用授权码、S256 PKCE 和 `client_secret_basic`。访问令牌 15 分钟后到期，授权最长 30 天。修改对外地址会撤销已有 OAuth 授权。可从 MCP 页面撤销密钥、授权或客户端。整库替换会废止 MCP 密钥和授权状态，并保留目标实例的 MCP 设置及 OAuth 客户端。

OAuth 同意后的回调由浏览器打开。若浏览器无法访问回调域名，在浏览器或系统代理中配置访问，并保留 OAuth 客户端提供的精确回调地址。换取令牌的请求由 OAuth 客户端发送，该客户端也需要能访问 SublinkPro 的 HTTPS 地址。 [OAuth 授权码流程](https://www.rfc-editor.org/rfc/rfc6749#section-4.1)

[ChatGPT 自定义 MCP 指南](https://developers.openai.com/api/docs/guides/custom-mcp-server)
