<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="webs/src/assets/images/logo-dark.svg" />
    <img src="webs/src/assets/images/logo.svg" alt="SublinkPro" width="280" />
  </picture>
  
  **✨ 强大的代理订阅管理与转换工具 ✨**

  <p>
    <img src="https://img.shields.io/github/go-mod/go-version/ZeroDeng01/sublinkPro?style=flat-square&logo=go&logoColor=white" alt="Go Version"/>
    <img src="https://img.shields.io/github/package-json/dependency-version/ZeroDeng01/sublinkPro/react?filename=webs%2Fpackage.json&style=flat-square&logo=react&logoColor=white&color=61DAFB" alt="React Version"/>
    <img src="https://img.shields.io/github/package-json/dependency-version/ZeroDeng01/sublinkPro/@mui/material?filename=webs%2Fpackage.json&style=flat-square&logo=mui&logoColor=white&label=MUI&color=007FFF" alt="MUI Version"/>
    <img src="https://img.shields.io/github/package-json/dependency-version/ZeroDeng01/sublinkPro/vite?filename=webs%2Fpackage.json&style=flat-square&logo=vite&logoColor=white&color=646CFF" alt="Vite Version"/>
  </p>
  <p>
    <img src="https://img.shields.io/github/v/release/ZeroDeng01/sublinkPro?style=flat-square&logo=github&label=Latest" alt="Latest Release"/>
    <img src="https://img.shields.io/github/release-date/ZeroDeng01/sublinkPro?style=flat-square&logo=github&label=Release%20Date" alt="Release Date"/>
  </p>
  <p>
    <img src="https://img.shields.io/docker/v/zerodeng/sublink-pro/latest?style=flat-square&logo=docker&logoColor=white&label=Docker%20Stable" alt="Docker Stable Version"/>
    <img src="https://img.shields.io/docker/pulls/zerodeng/sublink-pro?style=flat-square&logo=docker&logoColor=white&label=Docker%20Pulls" alt="Docker Pulls"/>
    <img src="https://img.shields.io/docker/image-size/zerodeng/sublink-pro/latest?style=flat-square&logo=docker&logoColor=white&label=Image%20Size" alt="Docker Image Size"/>
  </p>
  <p>
    <img src="https://img.shields.io/github/stars/ZeroDeng01/sublinkPro?style=flat-square&logo=github&label=Stars" alt="GitHub Stars"/>
    <img src="https://img.shields.io/github/forks/ZeroDeng01/sublinkPro?style=flat-square&logo=github&label=Forks" alt="GitHub Forks"/>
    <img src="https://img.shields.io/github/issues/ZeroDeng01/sublinkPro?style=flat-square&logo=github&label=Issues" alt="GitHub Issues"/>
    <img src="https://img.shields.io/github/license/ZeroDeng01/sublinkPro?style=flat-square&label=License" alt="License"/>
  </p>
  <p>
    <a href="https://github.com/ZeroDeng01/sublinkPro/issues">
      <img src="https://img.shields.io/badge/问题反馈-Issues-blue?style=flat-square&logo=github" alt="Issues"/>
    </a>
    <a href="https://github.com/ZeroDeng01/sublinkPro/releases">
      <img src="https://img.shields.io/badge/版本下载-Releases-green?style=flat-square&logo=github" alt="Releases"/>
    </a>
  </p>
</div>

简体中文 | [English](README.en.md)

---

## 📖 项目简介

`SublinkPro` 是基于优秀的开源项目 [sublinkX](https://github.com/gooaclok819/sublinkX) / [sublinkE](https://github.com/eun1e/sublinkE) 进行二次开发，在原项目基础上做了彻底的重构与优化，并添加了更多功能。感谢原作者的付出与贡献。

- 🎨 **前端框架**：基于 [Berry Free React Material UI Admin Template](https://github.com/codedthemes/berry-free-react-admin-template)
- ⚡ **后端技术**：Go + Gin + Gorm
- 🔐 **默认账号**：`admin` / `123456`（请安装后务必修改）
- 💻 **演示系统**: [https://demo.sublinkpro.dpdns.org/](https://demo.sublinkpro.dpdns.org/) 用户名：admin 密码：123456

> [!WARNING]
> ⚠️ 本项目和原项目数据库不兼容，请不要混用。
>
> ⚠️ 请不要使用本项目以及任何本项目的衍生项目进行违反您以及您所服务用户的所在地法律法规的活动。本项目仅供个人开发和学习交流使用。

---

## 🌐 代理资源
[![IPWO 住宅代理](docs/images/ipwo-banner.jpg)](https://www.ipwo.net/?ref=githubsublinkPro)

**IPWO 全球住宅代理**提供**纯净住宅出口 IP**，适配 **OpenAI 等多家 AI 服务商**，适合作为优质稳定的的落地节点或者IP使用。[**注册 IPWO 即送免费体验额度**](https://www.ipwo.net/?ref=githubsublinkPro)。

动态、静态和不限量住宅代理均支持 HTTP(S)、SOCKS5，IP可以按照国家和城市级定位选择，以及灵活的会话设置。也适用于 TikTok 账号运营、跨境电商、合规数据采集和跨区域连接。

**静态 IP 低至 9.9 元/月/条** · **稳定落地IP的优质选择** · **优惠码** `0205`

SublinkPro质量检测情况：**原生住宅 IP**，欺诈评分为 **10（极佳）**。OpenAI、Claude 和 Gemini 均显示美国区可用。

<a href="docs/images/ipwo-ip-quality.png"><img src="docs/images/ipwo-ip-quality.png" alt="IP 质量检测截图，显示原生住宅 IP、欺诈评分和服务可用性" width="340" /></a>

---

## ✨ 功能亮点

| 功能 | 说明 | 详情 |
|:---|:---|:---:|
| 🧭 **检测中心** | 管理检测方案与自动任务，支持指定节点范围、定时检测及机场更新后检测 | [📖](docs/user/features/unlock-check.zh-CN.md#检测中心) |
| 🏷️ **智能标签系统** | 自动规则打标签、零代码筛选、支持 IP 质量条件 | [📖](docs/user/features/tags.zh-CN.md) |
| ⚡ **专业测速系统** | 双阶段测试、智能延迟测量、支持 IP 质量检测与解锁检测 | [📖](docs/user/features/speedtest.zh-CN.md) |
| 🔗 **链式代理** | Dialer-Proxy 原生支持、可视化配置、支持按 IP 质量选节点 | [📖](docs/user/features/chain-proxy.zh-CN.md) |
| 🤖 **AI 模板编辑** | 用自然语言生成操作式预览，审阅只读对比，接受到编辑器后再正常保存 | [📖](docs/user/features/template-ai.zh-CN.md) |
| ✈️ **机场管理** | 多格式导入、定时更新、流量监控、节点测试概览、一键全量拉取 | [📖](docs/user/features/airport.zh-CN.md) |
| 🗂️ **分组排序** | 分组内机场优先级拖拽排序，控制订阅输出中的节点顺序 | [📖](docs/user/features/subscription-share.zh-CN.md#调整分组内机场顺序) |
| 📋 **订阅分享** | 多链接管理、过期策略、访问统计、分享链接设备限额 | [📖](docs/user/features/subscription-share.zh-CN.md) |
| 🌐 **Host 管理** | 域名映射、DNS 配置、CDN 优选 | [📖](docs/user/features/host.zh-CN.md) |
| ☁️ **Cloudflare Tunnel** | 无公网 IP 暴露管理界面、页面托管 cloudflared | [📖](docs/user/features/cloudflare-tunnel.zh-CN.md) |
| 💾 **系统备份** | 即时下载、本地定时保留、WebDAV / S3 定时备份与恢复、S3 文件下载 | [📖](docs/user/features/backup.zh-CN.md) |
| 🔌 **代理网关** | 支持 SOCKS5/HTTP/Mixed 监听入口、独立账号、按用户名选策略、粘性会话、健康感知选路和实时统计 | [📖](docs/user/features/proxy-gateway.zh-CN.md) |
| 🤖 **Telegram Bot** | 远程测速、订阅管理、系统监控 | [📖](docs/user/features/telegram-bot.zh-CN.md) |
| 📜 **脚本系统** | 节点过滤、内容后处理、多脚本链式执行 | [📖](docs/user/features/script-support.zh-CN.md) |
| 🔔 **Webhooks** | 支持 PushDeer、Bark、钉钉、方糖等多平台通知 | [📖](docs/user/configuration.zh-CN.md) |
| 🔐 **安全特性** | Token 授权、API Key、IP 黑/白名单、访问日志 | [📖](docs/user/configuration.zh-CN.md) |
| 🧩 **MCP 接入** | 使用按模块配置的读写权限连接 AI 客户端 | [📖](docs/user/features/mcp.zh-CN.md) |
| 🦾 **AI agent 技能** | 通过 REST API 用自然语言驱动整个系统——添加节点、创建与分享订阅、管理机场与模板。采用可移植的 `SKILL.md` 格式，任何兼容的 AI agent 均可使用 | [📖](skills/sublinkpro/README.md) |

---

## 🚀 快速开始

### Docker Compose（推荐）

> [!IMPORTANT]
> 运行时数据默认保存在以下目录中，请在升级和迁移时保留：
>
> - `./db`：数据库、配置文件、GeoIP 等本地数据
> - `./template`：模板文件
> - `./logs`：运行日志
> - `./backups`：服务器本地系统备份 ZIP

创建 `docker-compose.yml`：

```yaml
services:
  sublinkpro:
    image: zerodeng/sublink-pro
    container_name: sublinkpro
    ports:
      - "8000:8000"
    volumes:
      - "./db:/app/db"
      - "./template:/app/template"
      - "./logs:/app/logs"
      - "./backups:/app/backups"
    restart: unless-stopped
```

启动服务：

```bash
docker compose up -d
```

访问 `http://localhost:8000`，使用默认账号 `admin` / `123456` 登录。

默认使用 SQLite；如需切换到 MySQL 或 PostgreSQL，可通过 `SUBLINK_DSN`、配置文件 `dsn:` 或命令行 `--dsn` 指定数据库连接，示例见 [⚙️ 配置说明](docs/user/configuration.zh-CN.md)。

> [!NOTE]
> 即使配置了 `SUBLINK_WEB_BASE_PATH` 隐藏管理界面入口，API (`/api/*`) 与订阅/分享访问路径 (`/c/*`) 仍保持在根路径下，这是本项目特有的前后端集成行为。

> [!TIP]
> 将镜像改为 `zerodeng/sublink-pro:preview` 可跟随已发布的预发布版本。固定版本、一键脚本和升级方式见 [📦 安装部署指南](docs/user/installation.zh-CN.md)。

> [!TIP]
> Docker 镜像已内置 `cloudflared`。登录后可在 `用户中心 -> Cloudflare Tunnel` 填写 token 并启动；启用自动连接后，SublinkPro 会随服务启动连接 Tunnel，并在连接器意外退出后重试。

### 从 SQLite 迁移到 MySQL / PostgreSQL

如果您早期使用的是 SQLite，现在希望迁移到 MySQL 或 PostgreSQL，建议按以下流程操作：

1. 在旧的 SQLite 实例中登录后台，点击右上角头像菜单中的 **系统备份**，下载系统备份 ZIP
2. 在新实例中配置好 MySQL 或 PostgreSQL 的 `DSN`，并确保目标库是一个全新的空库
3. 启动新实例后，进入 `设置 -> 数据迁移`
4. 上传旧实例导出的系统备份 ZIP
5. 根据需要选择是否迁移 `AccessKey`、订阅访问日志，然后开始迁移
6. 迁移完成后，**请手动重启项目实例**，再重新登录检查数据

> [!IMPORTANT]
> SQLite、MySQL 和 PostgreSQL 实例均可导出和导入[系统备份 ZIP](docs/user/features/backup.zh-CN.md)。直接上传 `.db` 只会迁移数据库记录，不会恢复模板目录。

> [!NOTE]
> 如果迁移了 `AccessKey`，请确保新旧实例使用相同的 `API 加密密钥`；否则旧 API Key 可能无法继续使用。

> [!TIP]
> 如果迁移完成后提示“有 N 条警告”，可以到 `任务中心` 打开对应的“数据库迁移”任务查看详细警告内容。

---

## 📖 文档导航

[完整文档目录](docs/README.md)

- [用户指南](docs/user/README.md) · 安装、配置和使用 SublinkPro
- [开发指南](docs/development/README.md) · 本地开发、验证和贡献
- [编码 Agent 指南](docs/agents/README.md) · 定位代码、项目规则和专项技能

---

## 📡 多协议支持

Hysteria2 链接支持 `hy2://` 和 `hysteria2://`。使用 userpass 认证时，
`hy2://user:pass@example.invalid:443` 与 `hy2://user%3Apass@example.invalid:443`
都会保留完整的 `user:pass` 认证信息。认证信息中的保留字符应进行百分号编码；
URI 各部分只解码一次，重新导出链接时也会保留其原始含义。

| 客户端 | 支持协议 |
|:---|:---|
| **v2ray** | base64 通用格式（不输出 Clash/mihomo 专属协议，如 Mieru、Snell、OpenVPN、Sudoku） |
| **URI** | SublinkPro 内置的纯文本格式，逐行输出保存的节点链接 |
| **clash / mihomo** | ss, ssr, trojan, vmess, vless, hy, hy2, tuic, AnyTLS, Socks5, HTTP, HTTPS, Mieru, Snell, OpenVPN, Sudoku, [MASQUE](docs/user/features/subscription-share.zh-CN.md#masque-支持) |
| **surge** | ss, trojan, vmess, VLESS, hy2, tuic, AnyTLS, Snell |

> VLESS、Trojan REALITY 的 `spx` / `pqv` 支持分享链接、字段编辑及 Clash YAML 导入导出（对应 `spider-x` / `mldsa65-verify`）；Xray 客户端使用现有 `v2ray` 输出。实际执行需要兼容内核；Surge 会跳过无法表达的配置。参见 [REALITY 兼容说明](docs/user/features/subscription-share.zh-CN.md#vless-reality-兼容说明)。

> [!NOTE]
> Mieru 节点支持从官方标准分享链接（`mieru://`）、简单分享链接（`mierus://`）及 Clash/mihomo YAML 导入。Clash/mihomo 订阅可输出 Mieru 节点。参见 [Mieru 兼容说明](docs/user/features/subscription-share.zh-CN.md#mieru-输出说明)。

> Sudoku 节点支持从官方 `sudoku://` 短链和 Clash/mihomo YAML 导入。请使用基于 Mihomo 的客户端加载导出的 Sudoku 节点。参见 [Sudoku 支持](docs/user/features/subscription-share.zh-CN.md#sudoku-支持)。

> [!NOTE]
> Snell 支持原生 Clash/mihomo 与 Surge 配置输出。SublinkPro 使用自有的可编辑链接格式 `snell://server:port?psk=xxx&version=3&obfs=http&obfs-host=xxx#name`，URI 输出会包含这种链接。v2ray 输出会跳过 Snell。

> [!NOTE]
> OpenVPN 支持导入和导出 Mihomo/Clash `proxies:` YAML 节点。SublinkPro 会将其保存为内部往返格式 `openvpn://server:port?...#name`；这不是 OpenVPN 官方分享链接规范，也不代表已支持直接导入 `.ovpn` 文件。证书与私钥会经过 URL 编码（并非加密）后保存在节点链接中，请保护数据库访问权限且不要分享该内部链接。

---

## 🖼️ 项目预览

<details open>
<summary><b>点击展开/收起预览图</b></summary>

| | |
|:---:|:---:|
| ![预览1](docs/images/1.jpg) | ![预览2](docs/images/2.jpg) |
| ![预览3](docs/images/3.jpg) | ![预览4](docs/images/4.jpg) |
| ![预览5](docs/images/5.jpg) | ![预览6](docs/images/6.jpg) |
| ![预览7](docs/images/7.jpg) | ![预览8](docs/images/8.jpg) |
| ![预览9](docs/images/9.jpg) | ![预览10](docs/images/10.jpg) |
| ![预览11](docs/images/11.jpg) | ![预览12](docs/images/12.jpg) |

</details>

---

## 📊 项目统计

<div align="center">

[//]: # (  <img src="https://repobeez.abhijithganesh.com/api/insert/ZeroDeng01/sublinkPro" alt="Repobeez" height="0" width="0" style="display: none"/>)
  
  ![Star History Chart](https://star-history.dera.page/svg?repos=ZeroDeng01/sublinkPro&type=Date)
</div>

---

## 🤝 贡献与支持

如果这个项目对您有帮助，欢迎：

- ⭐ **Star** 这个项目表示支持
- 🐛 提交 [Issue](https://github.com/ZeroDeng01/sublinkPro/issues) 反馈问题或建议
- 🔧 提交 Pull Request 贡献代码
- 📖 完善文档和使用教程
- 💬 加入 Telegram 官方交流群 [@SublinkPro](https://t.me/SublinkPro)

参阅[贡献指南](CONTRIBUTING.md)、[安全政策](SECURITY.md)和 [MIT 许可](LICENSE)。

### 🌟 优质推荐

如果需要购买服务器，可以通过以下链接支持维护者。请注意，点击购买可能会为维护者带来佣金奖励；具体价格、活动资格、线路表现与续费规则请以官方页面为准。

- **[BandwagonHost (搬瓦工)](https://bandwagonhost.com/aff.php?aff=19245)**：精品线路，提供多机房与 CN2 GIA 等线路方案，适合优质线路机。也可以当作稳定落地机结合打野节点使用。亮点：多机房 VPS 方案、可关注 CN2 GIA 优化线路、高质量线路机。
- **[Vultr](https://www.vultr.com/?ref=8055869)**：海量机房可选，按小时结算收费，IP随时更换、地区可随时更换，最低$2.5/月，适合建站和 AI 服务托管等，也可作为线路机和落地机使用。亮点：多机房地区可选、按小时计费、低价稳定、有纯 V6 机器。
- **[阿里云 (Aliyun)](https://www.aliyun.com/minisite/goods?userCode=brje0cbs)**：99 元/年服务器新购续费同价，适合日常建站和测试，可部署 newapi 和 sublinkPro 等服务，通过链接注册可享受优惠（AI 等均可使用折扣）。亮点：适合国内部署与开发测试、99 元/年服务器新购续费同价、可领折扣券。

### 🙏 致谢

感谢以下项目的开源贡献：

- [sublinkX](https://github.com/gooaclok819/sublinkX) / [sublinkE](https://github.com/eun1e/sublinkE) - 原始项目
- [Berry Free React Admin Template](https://github.com/codedthemes/berry-free-react-admin-template) - 前端模板
- [Mihomo](https://github.com/MetaCubeX/mihomo) - 代理核心

---

<div align="center">
  <sub>Made with ❤️ by <a href="https://github.com/ZeroDeng01">ZeroDeng01</a></sub>
</div>
