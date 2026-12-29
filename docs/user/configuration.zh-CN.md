简体中文 | [English](configuration.md)

[返回指南目录](README.md)

# 配置说明

本文档详细介绍 SublinkPro 的配置方式和各项参数。

---

## 配置优先级

SublinkPro 支持多种配置方式，优先级从高到低为：

1. **命令行参数** - 适用于临时覆盖，如 `--port 9000`
2. **环境变量** - 推荐用于 Docker 部署
3. **配置文件** - `db/config.yaml`
4. **数据库存储** - 敏感配置自动存储
5. **默认值** - 程序内置默认配置

---

## 环境变量列表

| 环境变量 | 说明                              | 默认值                                 |
|----------|---------------------------------|-------------------------------------|
| `SUBLINK_PORT` | 服务端口                            | 8000                                |
| `SUBLINK_DSN` | 数据库 DSN（支持 sqlite/mysql/postgres） | 默认使用 SQLite：`sqlite://./db/sublink.db` |
| `SUBLINK_DB_PATH` | 本地数据目录 / SQLite 默认数据库目录        | ./db                                |
| `SUBLINK_BACKUP_PATH` | 本地系统备份目录 | 实际数据目录同级的 `backups/` |
| `SUBLINK_LOG_PATH` | 日志目录                            | ./logs                              |
| `SUBLINK_JWT_SECRET` | JWT签名密钥                         | (自动生成)                              |
| `SUBLINK_API_ENCRYPTION_KEY` | API加密密钥                         | (自动生成)                              |
| `SUBLINK_EXPIRE_DAYS` | 新签发登录 JWT 的有效天数           | 14                                  |
| `SUBLINK_LOGIN_FAIL_COUNT` | 登录失败次数限制                        | 5                                   |
| `SUBLINK_LOGIN_FAIL_WINDOW` | 登录失败窗口(分钟)                      | 1                                   |
| `SUBLINK_LOGIN_BAN_DURATION` | 登录封禁时间(分钟)                      | 10                                  |
| `SUBLINK_GEOIP_PATH` | GeoIP数据库路径                      | ./db/GeoLite2-City.mmdb             |
| `SUBLINK_CAPTCHA_MODE` | 验证码模式 (1=关闭, 2=传统, 3=Turnstile) | 2                                   |
| `SUBLINK_TURNSTILE_SITE_KEY` | Cloudflare Turnstile Site Key   | -                                   |
| `SUBLINK_TURNSTILE_SECRET_KEY` | Cloudflare Turnstile Secret Key | -                                   |
| `SUBLINK_TURNSTILE_PROXY_LINK` | Turnstile 验证代理链接（mihomo 格式）     | -                                   |
| `SUBLINK_TRUSTED_PROXIES` | 可信反向代理 IP/CIDR（逗号分隔）           | `127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10` |
| `SUBLINK_WEB_BASE_PATH` | 前端访问基础路径（站点隐藏）                  | -                                   |
| `SUBLINK_ADMIN_PASSWORD` | 初始管理员密码                         | 123456                              |
| `SUBLINK_ADMIN_PASSWORD_REST` | 重置管理员密码                         | 输入新管理员密码                            |
| `SUBLINK_MFA_RESET_SECRET` | 生成受限 TOTP 应急重置令牌的密钥（仅环境变量生效） | - |
| `SUBLINK_WEBAUTHN_RP_ID` | 可选，自定义 WebAuthn Passkey 的 RP ID（如主域名 `example.com`） | 自动从请求 `Host`/`Origin` 推导 |
| `SUBLINK_WEBAUTHN_RP_ORIGINS` | 可选，允许的 WebAuthn Passkey 来源列表（逗号分隔，如 `https://sub.example.com`） | 自动从当前 HTTPS 请求推导 |
| `SUBLINK_DEMO_MODE` | 启用演示模式（内存数据库、禁用部分敏感操作） | false |
| `SUBLINK_FEATURE` | 试验性功能开关                         | 预留/试验性功能开关，以逗号分隔，节点预览已转为正式功能无需配置 |

---

## Sub-Store Sidecar 转换

SublinkPro 可以使用外部 Sub-Store 后端作为可选 sidecar，为订阅分享提供更多客户端输出格式。原生 `clash`/`mihomo`、`surge`、`v2ray` 和 `uri` 由 SublinkPro 直接生成。对于 `loon`、`egern`、`stash`、`surfboard`、`shadowrocket`、`quanx`、`sing-box`、`json` 等扩展目标，SublinkPro 会生成 mihomo/Clash 桥接 YAML，并发送到 Sub-Store 的 `/api/proxy/parse` 接口转换。旧版 Sub-Store 允许输出目标中的 `uri` 条目会自动忽略，因为 URI 已成为内置格式。

请登录后台，在 **用户中心 -> Sub-Store** 中启用 sidecar、填写 Base URL、调整超时和响应体上限、选择允许的目标客户端，并直接测试连接。Sub-Store 设置只通过页面管理；本集成不通过环境变量或 `config.yaml` 配置项设置。

请把 Sub-Store 服务限制在私有网络或 loopback 地址。SublinkPro 不内嵌、不复制、不 vendor Sub-Store 代码；由于 Sub-Store 是 Node 项目且存在 GPL/AGPL 许可边界，sidecar 是独立服务边界。当前一站式 parser 只转换代理节点，不保留完整 Clash 策略组、规则或 DNS 配置段。

---

## Cloudflare Tunnel

用户中心的 **Cloudflare Tunnel** 标签页可以托管本机 `cloudflared` 进程，将当前 SublinkPro 实例连接到 Cloudflare Zero Trust 中的 remotely-managed Tunnel。

- Docker 镜像已内置 `cloudflared`，通常只需要在页面中填写 Tunnel token 并点击启动。
- 非 Docker 部署需要先安装 `cloudflared`，并确保 `cloudflared` 命令位于 `PATH` 中。
- 页面不会回显 token 原文，状态接口只返回遮罩后的 token。

页面将传输协议保存为 `auto`（默认）、`http2` 或 `quic`。手动启动、自动启动和重试时都使用保存的设置。例如，选择 HTTP/2 时执行 `cloudflared tunnel --no-autoupdate --protocol http2 run`。SublinkPro 通过 `TUNNEL_TOKEN` 传递 token，避免出现在进程参数中。

完整图文教程见 [Cloudflare Tunnel 远程访问](features/cloudflare-tunnel.zh-CN.md)。

---

## 代理网关

管理员可在 **系统设置 → 代理网关** 配置网关。网关默认关闭，初始 SOCKS5 入口使用 `127.0.0.1:1080`。配置保存在数据库中，密码使用网关的本地密钥加密，默认使用实例 API 加密密钥。监听入口、用户名选路、粘性会话及 curl 示例参见[代理网关指南](features/proxy-gateway.zh-CN.md)。

## 规则集 GitHub 抓取代理

在 **规则集 → GitHub 抓取代理** 选择方式，默认直连，可选自动选择或固定内置加速站。设置保存在数据库中，无需新增环境变量或 YAML 配置；保存即时抓取、单条、批量和定时更新共用此设置。支持的链接及第三方隐私说明参见[规则集指南](features/rule-providers.zh-CN.md#github-连不上时使用抓取代理)。

## 命令行参数

```bash
# 查看帮助
./sublinkpro help

# 指定端口启动
./sublinkpro run --port 9000

# 指定 SQLite 数据库
./sublinkpro run --dsn "sqlite:///data/sublink.db"

# 指定 MySQL
./sublinkpro run --dsn "mysql://user:pass@tcp(127.0.0.1:3306)/sublink?charset=utf8mb4&parseTime=True&loc=Local"

# 指定 PostgreSQL
./sublinkpro run --dsn "postgres://user:pass@127.0.0.1:5432/sublink?sslmode=disable"

# 指定本地数据目录（配置文件 / GeoIP / 默认 SQLite）
./sublinkpro run --db /data

# 将本地备份保存到独立磁盘
./sublinkpro run --backup /mnt/backup/sublinkpro

# 重置管理员密码
./sublinkpro setting -username admin -password newpass
```

---

## 数据库 DSN

SublinkPro 现在支持通过 `dsn` 统一配置数据库连接，支持以下方言：

- `sqlite://`
- `mysql://`
- `postgres://`
- `postgresql://`

未配置 DSN 时，SublinkPro 会打开 `db_path/sublink.db`，并启用 SQLite 预写日志（WAL）。升级时继续使用同一个文件。请将数据库放在可写的本地文件系统上，以便 SQLite 创建 `-wal` 和 `-shm` 文件。

### SQLite 示例

```yaml
dsn: sqlite:///app/db/sublink.db
```

使用显式 SQLite DSN 时，如果 DSN 未指定日志模式，SQLite 会沿用数据库当前的模式。要显式启用 WAL，可用 `sqlite:///app/db/sublink.db?_pragma=journal_mode%28WAL%29` 并替换为实际数据库路径。

WAL 模式在重启后仍会保留。要保留或切回 `DELETE` 模式，请停止 SublinkPro 和其他正在使用该文件的进程，再用原数据库路径和包含 `_pragma=journal_mode%28DELETE%29` 的显式 DSN 启动 SublinkPro。

### MySQL 示例

```yaml
dsn: mysql://user:pass@tcp(mysql:3306)/sublink?charset=utf8mb4&parseTime=True&loc=Local
```

### PostgreSQL 示例

```yaml
dsn: postgres://user:pass@postgres:5432/sublink?sslmode=disable
```

> [!TIP]
> 使用 MySQL 或 PostgreSQL 时，`db_path` 仍然用于本地配置文件和 GeoIP 数据库存储；它不再决定实际数据库后端。

## 从 SQLite 迁移到 MySQL / PostgreSQL

如果您的旧实例一直使用 SQLite，现在希望迁移到 MySQL 或 PostgreSQL，建议使用内置的“数据库迁移”功能。该功能也支持从 MySQL 或 PostgreSQL 实例导出的[系统备份 ZIP](features/backup.zh-CN.md)。

### 迁移前准备

1. 准备一个新的 MySQL 或 PostgreSQL 空库
2. 为新实例配置数据库 `DSN`
3. 确认旧实例可以正常登录后台
4. 如需保留旧 `AccessKey`，请确认新旧实例的 `SUBLINK_API_ENCRYPTION_KEY` 保持一致

### 第一步：在新实例中配置 DSN

您可以通过以下任一方式为新实例配置数据库：

- 环境变量：`SUBLINK_DSN`
- 配置文件：`db/config.yaml` 中的 `dsn:`
- 命令行参数：`./sublinkpro run --dsn "..."`

按数据库类型选择下方示例之一，在 `db/config.yaml` 中设置一条 `dsn`。

```yaml
# MySQL
dsn: mysql://user:pass@tcp(mysql:3306)/sublink?charset=utf8mb4&parseTime=True&loc=Local
```

```yaml
# PostgreSQL
dsn: postgres://user:pass@postgres:5432/sublink?sslmode=disable
```

> [!IMPORTANT]
> 建议迁移目标使用全新的空库。不要在已有业务数据的库上直接导入。

### 第二步：在旧 SQLite 实例中导出备份

登录旧实例后台后：

1. 点击右上角头像菜单
2. 选择 **系统备份**
3. 在本地备份区域点击 **即时生成并下载系统备份**，保存生成的 ZIP 文件

推荐使用备份 ZIP 作为迁移源文件，因为它会同时包含：

- `db` 目录中的 SQLite 数据库文件
- `template` 目录中的模板文件

> [!TIP]
> 也可以直接上传 `.db`、`.sqlite`、`.sqlite3` 文件，但这种方式只迁移数据库记录，不会恢复模板目录。

### 第三步：在新实例中执行迁移

启动新实例后，进入：

`设置 -> 数据迁移`

然后按以下步骤操作：

1. 上传旧实例导出的备份 ZIP
2. 根据需要选择是否迁移 `AccessKey`
3. 根据需要选择是否迁移“订阅访问日志”
4. 勾选“我已确认本次导入会覆盖当前实例的业务数据”
5. 点击 **开始迁移**

迁移任务会在后台执行，您可以在以下位置查看进度与结果：

- 右下角任务进度面板
- `任务中心`

### 迁移完成后的操作

迁移完成后，请执行以下操作：

1. 查看迁移结果是否成功
2. 如果提示“有 N 条警告”，到 `任务中心` 打开对应的“数据库迁移”任务查看详细警告
3. **手动重启项目实例**
4. 重新登录后台并检查关键数据是否正常

### 迁移注意事项

- 本次导入会覆盖当前实例的业务数据
- 推荐只在新部署的 MySQL / PostgreSQL 实例首次迁移时使用
- 订阅访问日志通常较大，默认不建议迁移
- 迁移会把源数据库的 API 加密密钥与加密后的凭据一起导入。重启时，显式设置的 `SUBLINK_API_ENCRYPTION_KEY` 或 `config.yaml` 中的 `api_encryption_key` 可以覆盖它。要继续使用导入的凭据和 `AccessKey`，请让显式配置与源密钥一致。
- 如果备份里没有加密密钥，迁移会保留目标密钥并给出警告。若已保存的 AI API Key 无法解密，可以前往 `设置 -> AI 助手` 填写新 Key、测试连接并保存。
- 如果迁移完成后登录态异常，重新登录一次即可

---

## 敏感配置说明

> [!TIP]
> **JWT Secret** 和 **API 加密密钥** 是敏感配置，系统会按以下方式处理：
> 1. 优先从环境变量读取
> 2. 如未设置环境变量，从数据库读取
> 3. 如数据库也没有，自动生成随机密钥并存储到数据库
> 
> **特别说明**：如果您通过环境变量设置了这些值，系统会自动同步到数据库。这样即使后续忘记设置环境变量，系统也能从数据库恢复，方便迁移部署。

> [!WARNING]
> 如果您需要**多实例部署**或**集群部署**，请务必通过环境变量设置相同的 `SUBLINK_JWT_SECRET` 和 `SUBLINK_API_ENCRYPTION_KEY`，以确保各实例间的登录状态和 API Key 一致。

## TOTP / MFA 安全说明

SublinkPro 支持基于 TOTP 的双重验证。启用后，登录流程会变成：

1. 用户名 + 密码 + 验证码
2. 身份验证器动态验证码，或一次性恢复码

### 启用与使用建议

- 在 `设置 -> 个人设置 -> 双重验证（TOTP）` 中开始绑定
- 扫描二维码后，必须输入一次当前 6 位验证码才能正式启用
- 系统会生成一组**一次性恢复码**，请离线保存，不要与账号密码保存在同一位置
- 修改密码、修改用户名/昵称、关闭 TOTP、重置恢复码时，如果当前账户已启用 TOTP，系统会要求再次输入当前动态验证码

### 恢复码策略

- 恢复码只能在 **TOTP 已正式启用后** 用于登录
- 每个恢复码只能使用一次
- 重新生成恢复码后，旧恢复码立即失效

### 应急重置（Break-glass）策略

`SUBLINK_MFA_RESET_SECRET` 用于生成**受限的应急 TOTP 重置令牌**，适合运维人员在用户丢失身份验证器、且无法使用恢复码时介入处理。

这个配置具有以下约束：

- **仅环境变量生效**，不会写入配置文件
- 不提供全局万能绕过登录能力
- 只能用于“校验用户名 + 密码后，清除该账号的 TOTP”
- 推荐仅在运维场景临时设置，并妥善轮换

### 推荐运维方式

1. 临时设置环境变量 `SUBLINK_MFA_RESET_SECRET`
2. 由运维人员为目标用户名生成有时限的重置令牌。服务端为集成提供 Go 辅助函数，标准 CLI 没有令牌生成命令。
3. 调用 `/api/v1/auth/mfa/reset`，同时提交：
   - `username`
   - `password`
   - `resetToken`
4. 用户重新登录后重新绑定 TOTP

> [!WARNING]
> 请不要把 `SUBLINK_MFA_RESET_SECRET` 作为常驻公开配置，也不要把它当作“跳过 MFA 登录”的后门。它的用途只能是**在知道账号密码的前提下，执行受限的 TOTP 重置**。

---

## 验证码配置

SublinkPro 支持三种验证码模式，通过 `SUBLINK_CAPTCHA_MODE` 环境变量配置：

| 模式 | 说明 |
|:---:|:---|
| **1** | 关闭验证码（不推荐，仅限内网环境） |
| **2** | 传统图形验证码（默认） |
| **3** | Cloudflare Turnstile（推荐，更安全） |

### Cloudflare Turnstile 配置

如需使用 Turnstile，请：

1. 访问 [Cloudflare Turnstile 控制台](https://dash.cloudflare.com/?to=/:account/turnstile) 创建站点
2. 获取 **Site Key** 和 **Secret Key**
3. 配置环境变量：

```yaml
environment:
  - SUBLINK_CAPTCHA_MODE=3
  - SUBLINK_TURNSTILE_SITE_KEY=your-site-key
  - SUBLINK_TURNSTILE_SECRET_KEY=your-secret-key
```

> [!NOTE]
> **降级机制**：如果配置了 Turnstile 模式但未提供完整的密钥配置，系统会自动降级为传统图形验证码。

### Turnstile 代理配置

如果您的服务器无法直接访问 Cloudflare API，可能会遇到 `context deadline exceeded` 超时错误。此时可以配置代理：

```yaml
environment:
  - SUBLINK_TURNSTILE_PROXY_LINK=vless://your-proxy-link...
```

> [!TIP]
> **代理链接格式**：使用 mihomo 支持的代理链接格式（如 `vless://`、`vmess://`、`ss://` 等）。与 Telegram 代理配置类似。

### Turnstile 验证模式

Cloudflare Turnstile 支持三种验证模式，在 Cloudflare 控制台创建 Site Key 时选择：

| 模式 | 说明 |
|:---:|:---|
| **Managed** | Cloudflare 自动决策是否需要交互，大多数用户无感通过 |
| **Non-Interactive** | 显示加载指示器，但无需用户交互 |
| **Invisible** | 完全不可见，后台静默完成验证 |

前端 widget 会自动根据 Site Key 对应的模式进行渲染，无需额外配置。

---

## 站点隐藏配置

通过设置 `SUBLINK_WEB_BASE_PATH` 可以隐藏管理站点入口，类似 3x-ui 的自定义路径功能。

```yaml
environment:
  - SUBLINK_WEB_BASE_PATH=/admin
```

设置后：
- 访问 `http://domain/` 返回 404
- 访问 `http://domain/admin` 才能进入管理界面
- API 接口 (`/api/*`) 和订阅获取 (`/c/*`) **不受影响**

> [!TIP]
> 路径支持带或不带前导斜杠，如 `admin` 或 `/admin` 效果相同。

---

## 反向代理与真实 IP

如果您通过 Nginx、Caddy、宝塔、Docker 反向代理、Cloudflare Tunnel 或其他代理访问 SublinkPro，访问日志里的客户端 IP 取决于服务端是否信任该代理。

- 默认会信任本机和常见内网网段，因此反代到本机或容器网络时会自动识别真实来源 IP。
- 如果日志里持续出现 `127.0.0.1`、`172.x.x.x` 这类代理地址，通常说明当前代理出口不在可信列表中。
- 可以通过 `SUBLINK_TRUSTED_PROXIES` 或 `config.yaml` 中的 `trusted_proxies` 补充代理的 IP 或 CIDR。

示例：

```yaml
trusted_proxies:
  - 127.0.0.1
  - ::1
  - 10.0.0.0/8
  - 172.16.0.0/12
  - 192.168.0.0/16
  - 100.64.0.0/10
  - 203.0.113.10
  - 198.51.100.0/24
```

Docker Compose 环境变量写法：

```yaml
environment:
  - SUBLINK_TRUSTED_PROXIES=127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10
```

如果您确定不想信任任何代理头，可以显式禁用：

```yaml
trusted_proxies: []
```

---

## 代理网关入站协议

网页入口为 `/system/proxy-gateway`。在**监听入口**控制启用和配置协议，在**概览**查看实际运行状态与客户端接入信息。管理 API 使用 `/api/v1/proxy-gateway`。

在**代理网关 → 监听入口**按入口选择 `socks5`、`http` 或 `mixed`，设置保存在数据库中，不新增 `config.yaml` 字段或环境变量。旧入口默认 SOCKS5。非本机监听必须认证，Basic/SOCKS 认证不提供传输加密。协议支持范围和连接示例参见[代理网关指南](features/proxy-gateway.zh-CN.md)。

---

## Docker 部署示例（带环境变量）

```yaml
services:
  sublinkpro:
    image: zerodeng/sublink-pro:latest
    container_name: sublinkpro
    ports:
      - "8000:8000"
    volumes:
      - "./db:/app/db"
      - "./template:/app/template"
      - "./logs:/app/logs"
      - "./backups:/app/backups"
    environment:
      - SUBLINK_PORT=8000
      # 数据库 DSN（可选，未设置时默认使用 SQLite）
      # - SUBLINK_DSN=mysql://user:pass@mysql:3306/sublink?charset=utf8mb4&parseTime=True&loc=Local
      - SUBLINK_EXPIRE_DAYS=14
      - SUBLINK_LOGIN_FAIL_COUNT=5
      # 本地数据目录（可选，默认用于 config.yaml / GeoIP / SQLite）
      # - SUBLINK_DB_PATH=/app/db
      # GeoIP 数据库路径（可选，默认为 ./db/GeoLite2-City.mmdb）
      # - SUBLINK_GEOIP_PATH=/app/db/GeoLite2-City.mmdb
      # 可信反向代理（可选，逗号分隔；如使用本机/内网反代通常无需额外修改）
      # - SUBLINK_TRUSTED_PROXIES=127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10
      # 敏感配置（可选，不设置则自动生成）
      # - SUBLINK_JWT_SECRET=your-secret-key
      # - SUBLINK_API_ENCRYPTION_KEY=your-encryption-key
      # - SUBLINK_MFA_RESET_SECRET=your-break-glass-secret
    restart: unless-stopped
```

> [!NOTE]
> 完整的 Docker Compose 模板请参考项目根目录的 `docker-compose.example.yml` 文件。

### 分享链接设备限额默认值

`DefaultMaxDevices`（新订阅默认 0）存储于数据库，通过订阅表单管理。新分享继承为 `max_devices`，之后独立修改；功能上线前的数据迁移时默认为 0（不限设备），已配置的限额保持原值。正数限额要求客户端发送 `X-HWID`，不限制客户端品牌。无需新增环境变量或 YAML 配置。详见[分享链接设备限额](features/subscription-share.zh-CN.md#分享链接设备限额)。
