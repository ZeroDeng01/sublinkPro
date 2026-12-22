<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="webs/src/assets/images/logo-dark.svg" />
    <img src="webs/src/assets/images/logo.svg" alt="SublinkPro" width="280" />
  </picture>

  **✨ Powerful proxy subscription management and conversion ✨**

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
      <img src="https://img.shields.io/badge/Feedback-Issues-blue?style=flat-square&logo=github" alt="Issues"/>
    </a>
    <a href="https://github.com/ZeroDeng01/sublinkPro/releases">
      <img src="https://img.shields.io/badge/Download-Releases-green?style=flat-square&logo=github" alt="Releases"/>
    </a>
  </p>
</div>

[简体中文](README.md) | English

---

## 📖 Project Overview

`SublinkPro` is a deeply refactored and enhanced project based on the excellent open source projects [sublinkX](https://github.com/gooaclok819/sublinkX) and [sublinkE](https://github.com/eun1e/sublinkE). Thanks to the original authors for their work and contributions.

- 🎨 **Frontend framework**: Based on [Berry Free React Material UI Admin Template](https://github.com/codedthemes/berry-free-react-admin-template)
- ⚡ **Backend stack**: Go + Gin + Gorm
- 🔐 **Default account**: `admin` / `123456`, change it immediately after installation
- 💻 **Demo**: [https://demo.sublinkpro.dpdns.org/](https://demo.sublinkpro.dpdns.org/), username: admin, password: 123456

> [!WARNING]
> ⚠️ This project is not database compatible with the original projects. Don't mix their databases.
>
> ⚠️ Don't use this project, or any derivative of it, for activities that violate the laws and regulations of your location or the location of the users you serve. This project is for personal development, learning, and exchange only.

---

## 🌐 Proxy Resources

[**Sign up for IPWO and get free trial credits**](https://www.ipwo.net/?ref=githubsublinkPro) to try dynamic residential proxies and test IP quality and connectivity right away.

**IPWO Global Residential Proxies** provides **clean residential exit IPs** for testing access and application integrations with **OpenAI and other AI providers**.

[![IPWO residential proxies](docs/images/ipwo-banner.jpg)](https://www.ipwo.net/?ref=githubsublinkPro)

Choose from dynamic, static, and unlimited residential proxies with HTTP(S) and SOCKS5 support, country- and city-level targeting, and flexible session settings. They can also be used for TikTok account management, cross-border e-commerce, compliant data collection, and cross-region connectivity.

**Static IPs from ¥9.90 per IP per month** · **Promo code** `0205`

In this single-node test, the IP was classified as a **native residential IP** with a **fraud score of 10 (excellent)**. OpenAI, Claude, and Gemini showed US availability. The Netflix check timed out.

<a href="docs/images/ipwo-ip-quality.png"><img src="docs/images/ipwo-ip-quality.png" alt="IP quality test showing a native residential IP, its fraud score, and service availability" width="720" /></a>

---

## ✨ Highlights

| Feature | Description | Details |
|:---|:---|:---:|
| 🧭 **Detection center** | Reusable detection plans and automatic jobs with schedules, airport-update triggers and selected node scopes | [📖](docs/user/features/unlock-check.md#detection-center) |
| 🏷️ **Smart tag system** | Automatic rule based tagging, no code filtering, IP quality conditions | [📖](docs/user/features/tags.md) |
| ⚡ **Professional speed test system** | Two stage tests, smart latency measurement, IP quality and unlock checks | [📖](docs/user/features/speedtest.md) |
| 🔗 **Chain proxy** | Native Dialer-Proxy support, visual configuration, IP quality based node selection | [📖](docs/user/features/chain-proxy.md) |
| 🤖 **AI template editing** | Generate operation based previews from natural language, review read-only diffs, accept into the editor, then save normally | [📖](docs/user/features/template-ai.md) |
| ✈️ **Airport management** | Multi format import, scheduled updates, traffic monitoring, node test summaries, one click full refresh | [📖](docs/user/features/airport.md) |
| 🗂️ **Group ordering** | Drag airport priority within a group to control node order in subscription output | [📖](docs/user/features/subscription-share.md#order-airports-within-a-group) |
| 📋 **Subscription sharing** | Multiple links, expiration policies, access statistics, share link device limits | [📖](docs/user/features/subscription-share.md) |
| 🌐 **Host management** | Domain mappings, DNS configuration, CDN preferred IPs | [📖](docs/user/features/host.md) |
| ☁️ **Cloudflare Tunnel** | Expose the admin UI without a public IP, with cloudflared managed from the page | [📖](docs/user/features/cloudflare-tunnel.md) |
| 💾 **System backup** | Download current backups, retain local ZIPs, and schedule WebDAV or S3-compatible storage backups | [📖](docs/user/features/backup.md) |
| 🔌 **Proxy gateway** | SOCKS5/HTTP/Mixed listeners with independent accounts, username-selected routing policies, sticky sessions, health-aware node selection, and live statistics | [📖](docs/user/features/proxy-gateway.md) |
| 🤖 **Telegram Bot** | Remote speed tests, subscription management, system monitoring | [📖](docs/user/features/telegram-bot.md) |
| 📜 **Script system** | Node filtering, content post processing, chained scripts | [📖](docs/user/features/script-support.md) |
| 🔔 **Webhooks** | Supports PushDeer, Bark, DingTalk, ServerChan, and other notification platforms | [📖](docs/user/configuration.md) |
| 🔐 **Security features** | Token authorization, API Key, IP allow and block lists, access logs | [📖](docs/user/configuration.md) |
| 🧩 **MCP access** | Connect AI clients with module-level read and write grants | [📖](docs/user/features/mcp.md) |
| 🦾 **AI agent skill** | Drive the whole system in natural language via the REST API — add nodes, build and share subscriptions, manage airports and templates. Portable `SKILL.md` format, works with any compatible AI agent | [📖](skills/sublinkpro/README.en.md) |

---

## 🚀 Quick Start

### Docker Compose, recommended

> [!IMPORTANT]
> Runtime data is stored in these directories by default. Keep them during upgrades and migrations:
>
> - `./db`: database, configuration files, GeoIP, and other local data
> - `./template`: template files
> - `./logs`: runtime logs
> - `./backups`: server-local system backup ZIPs

Create `docker-compose.yml`:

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

Start the service:

```bash
docker compose up -d
```

Open `http://localhost:8000` and sign in with `admin` / `123456`.

SQLite is used by default. To switch to MySQL or PostgreSQL, set the database connection through `SUBLINK_DSN`, `dsn:` in the config file, or the `--dsn` command line flag. See [⚙️ Configuration](docs/user/configuration.md) for examples.

> [!NOTE]
> Even when `SUBLINK_WEB_BASE_PATH` is configured to hide the admin UI entry, API paths (`/api/*`) and subscription or share paths (`/c/*`) stay at the root path. This is a project specific frontend and backend integration rule.

> [!TIP]
> Set the image to `zerodeng/sublink-pro:preview` to follow published Preview builds. For fixed tags, one-line installation, and upgrades, see the [📦 Installation Guide](docs/user/installation.md).

> [!TIP]
> The Docker image includes `cloudflared`. After signing in, open `User Center -> Cloudflare Tunnel`, enter the token, and start it. With auto-connect enabled, SublinkPro starts the tunnel with the service and retries if the connector exits unexpectedly.

### Migrate from SQLite to MySQL / PostgreSQL

If your earlier instance used SQLite and you now want to migrate to MySQL or PostgreSQL, use this flow:

1. Sign in to the old SQLite instance, open **System Backup** from the avatar menu in the upper right, and download a system backup ZIP.
2. Configure the `DSN` for MySQL or PostgreSQL in the new instance, and make sure the target database is a fresh empty database.
3. Start the new instance and open `Settings -> Data Migration`.
4. Upload the system backup ZIP exported from the old instance.
5. Choose whether to migrate `AccessKey` and subscription access logs, then start the migration.
6. After migration completes, **manually restart the project instance**, then sign in again and check the data.

> [!IMPORTANT]
> SQLite, MySQL and PostgreSQL instances can all export and import [system backup ZIPs](docs/user/features/backup.md). Uploading a `.db` file directly migrates database records only and won't restore the template directory.

> [!NOTE]
> If you migrate `AccessKey`, make sure both old and new instances use the same `API encryption key`; otherwise old API Keys may no longer work.

> [!TIP]
> If migration finishes with “N warnings”, open the corresponding “Database Migration” task in `Task Center` to view details.

---

## 📖 Documentation

[Full documentation index](docs/README.en.md)

- [User guide](docs/user/README.en.md) · Install, configure, and use SublinkPro
- [Developer guide](docs/development/README.en.md) · Run locally, test changes, and contribute
- [Coding agent guide](docs/agents/README.en.md) · Find implementation boundaries, rules, and skills

---

## 📡 Multi Protocol Support

Hysteria2 links support both `hy2://` and `hysteria2://`. For userpass authentication,
`hy2://user:pass@example.invalid:443` and `hy2://user%3Apass@example.invalid:443`
both preserve the complete `user:pass` credential. Percent-encode reserved characters
in credentials; URI components are decoded once, including when links are re-exported.

| Client | Supported protocols |
|:---|:---|
| **v2ray** | base64 common format, without Clash/mihomo specific protocols such as Mieru, Snell, OpenVPN, and Sudoku |
| **URI** | Plain-text list of stored node links, one per line, built into SublinkPro |
| **clash / mihomo** | ss, ssr, trojan, vmess, vless, hy, hy2, tuic, AnyTLS, Socks5, HTTP, HTTPS, Mieru, Snell, OpenVPN, Sudoku, [MASQUE](docs/user/features/subscription-share.md#masque-support) |
| **surge** | ss, trojan, vmess, VLESS, hy2, tuic, AnyTLS, Snell |

> VLESS and Trojan REALITY `spx` / `pqv` parameters are preserved through share links, field editing and Clash YAML import/export (`spider-x` / `mldsa65-verify`). Xray clients use the existing `v2ray` output. Execution requires a compatible core; Surge skips settings it cannot represent. See [REALITY compatibility](docs/user/features/subscription-share.md#vless-reality-compatibility).

> [!NOTE]
> Mieru nodes can be imported from official standard (`mieru://`) and simple (`mierus://`) share links or Clash/mihomo YAML. Clash/mihomo subscriptions include Mieru nodes. See [Mieru compatibility](docs/user/features/subscription-share.md#mieru-output-notes).

> Sudoku nodes can be imported from official `sudoku://` short links and Clash/mihomo YAML. Use a Mihomo-based client for exported Sudoku nodes. See [Sudoku support](docs/user/features/subscription-share.md#sudoku-support).

> [!NOTE]
> Snell has native Clash/mihomo and Surge configuration output. SublinkPro uses its own editable link form for Snell, `snell://server:port?psk=xxx&version=3&obfs=http&obfs-host=xxx#name`, which appears in the URI output. The v2ray output skips Snell.

> [!NOTE]
> OpenVPN supports importing and exporting Mihomo/Clash `proxies:` YAML entries. SublinkPro stores them in an internal round-trip form, `openvpn://server:port?...#name`; this is not an official OpenVPN share-link standard and does not add direct `.ovpn` file import. Certificate and private-key material is URL-encoded, not encrypted, in the stored node link, so protect database access and do not share the internal link.

---

## 🖼️ Preview

<details open>
<summary><b>Show or hide screenshots</b></summary>

| | |
|:---:|:---:|
| ![Preview 1](docs/images/1.jpg) | ![Preview 2](docs/images/2.jpg) |
| ![Preview 3](docs/images/3.jpg) | ![Preview 4](docs/images/4.jpg) |
| ![Preview 5](docs/images/5.jpg) | ![Preview 6](docs/images/6.jpg) |
| ![Preview 7](docs/images/7.jpg) | ![Preview 8](docs/images/8.jpg) |
| ![Preview 9](docs/images/9.jpg) | ![Preview 10](docs/images/10.jpg) |
| ![Preview 11](docs/images/11.jpg) | ![Preview 12](docs/images/12.jpg) |

</details>

---

## 📊 Project Stats

<div align="center">

[//]: # (  <img src="https://repobeez.abhijithganesh.com/api/insert/ZeroDeng01/sublinkPro" alt="Repobeez" height="0" width="0" style="display: none"/>)

  ![Star History Chart](https://star-history.dera.page/svg?repos=ZeroDeng01/sublinkPro&type=Date)
</div>

---

## 🤝 Contributing and Support

If this project helps you, you are welcome to:

- ⭐ Star the project
- 🐛 Open an [Issue](https://github.com/ZeroDeng01/sublinkPro/issues) for bugs or suggestions
- 🔧 Submit a Pull Request
- 📖 Improve the docs and tutorials
- 💬 Join the official Telegram group [@SublinkPro](https://t.me/SublinkPro)

See the [contribution guide](CONTRIBUTING.en.md), [security policy](SECURITY.en.md), and [MIT license](LICENSE).

### 🌟 Recommended services

If you need to buy a server, you can support the maintainer through the links below. Purchases through these links may provide commission rewards to the maintainer. Check official pages for exact pricing, promotion eligibility, network performance, and renewal rules.

- **[BandwagonHost](https://bandwagonhost.com/aff.php?aff=19245)**: premium routes, multiple data centers, and CN2 GIA options. Good for high quality route servers, or as a stable landing server with other nodes. Highlights: many VPS locations, CN2 GIA optimized routes, quality route machines.
- **[Vultr](https://www.vultr.com/?ref=8055869)**: many regions, hourly billing, IP and region changes, starting at $2.5 per month. Good for websites, AI service hosting, route servers, and landing servers. Highlights: many regions, hourly billing, low price, stable service, IPv6 only machines.
- **[Aliyun](https://www.aliyun.com/minisite/goods?userCode=brje0cbs)**: 99 RMB per year server offer with the same price for new purchase and renewal. Good for domestic deployment and testing, including newapi and SublinkPro. Registration through the link may provide discounts, including AI related discounts. Highlights: suitable for China based deployment and development testing, 99 RMB per year new purchase and renewal, discount coupons.

### 🙏 Acknowledgements

Thanks to these open source projects:

- [sublinkX](https://github.com/gooaclok819/sublinkX) / [sublinkE](https://github.com/eun1e/sublinkE), original projects
- [Berry Free React Admin Template](https://github.com/codedthemes/berry-free-react-admin-template), frontend template
- [Mihomo](https://github.com/MetaCubeX/mihomo), proxy core

---

<div align="center">
  <sub>Made with ❤️ by <a href="https://github.com/ZeroDeng01">ZeroDeng01</a></sub>
</div>
