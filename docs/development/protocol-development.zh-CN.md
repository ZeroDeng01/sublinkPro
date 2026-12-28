简体中文 | [English](protocol-development.md)

[返回指南目录](README.md)

# 协议开发指南

## 强制归属规则

- 每种新协议必须在 `node/protocol/` 下有自己命名的实现文件 `node/protocol/<protocol>.go`，并在该文件中自注册。协议专属类型、别名、链接编解码、字段元数据、默认值、校验、格式映射以及运行时和客户端兼容规则都归该协议实现。测试放在同目录的 `<protocol>_test.go`。协议标识相同的选项、别名或传输变体，应扩展该协议的现有文件。
- 共享层负责识别外层输入格式、注册表分发、模板组装、持久化编排、界面渲染和适配器生命周期。禁止在处理器、订阅渲染器、模型、运行时服务或 UI 中新增按协议名分支。现有能力不足时，只新增当前需求所需的最小共享注册表能力，具体实现仍在协议文件。只有属于通用表示的字段才加到共享 `Proxy`。 [协议注册表](../../node/protocol/protocol_meta.go) · [Clash YAML 编解码](../../node/protocol/clash_extra.go)
- 声明支持前必须写清输入格式、输出目标以及验证过的客户端或内核版本。能编辑、能导出和能实际连接是独立能力。遇到目标格式无法表达的配置，记录限制并测试跳过或拒绝行为。禁止静默丢弃连接关键参数、改用其他传输或降低安全模式。

## 各条链路从哪里进入

| 场景 | 现有接入点 |
| --- | --- |
| 粘贴单节点链接 | 节点处理器通过注册表识别并读取链接，协议文件负责 URI 编解码及 `LinkIdentity`。手工添加节点也在此识别 Clash YAML 和 WireGuard 配置文本。 [节点处理器](../../api/node.go) |
| 导入机场订阅 | 导入器优先尝试 Clash/mihomo YAML（含受支持的 provider），也能读取 Base64 或明文节点链接。链接通过 `LinkToProxy` 转换。代理条目由 `GenerateProxyLink` 转为存储的节点链接，通常再经注册表调用 `EncodeProxyLink`。手工 YAML 导入也调用 `GenerateProxyLink`。 [订阅导入器](../../node/sub.go) |
| 编辑协议字段 | 原始节点解析和字段更新使用已注册的编解码器与字段路径。前端从 `/api/v1/nodes/protocol-ui-meta` 获取协议字段元数据。 [原始节点编解码](../../node/protocol/node_raw.go) · [API 处理器](../../api/node_raw.go) · [节点编辑器](../../webs/src/views/nodes/component/NodeRawProtocolDialog.jsx) |
| 导出订阅 | `/c/` 决定输出格式并调用对应渲染器。`clash`、`mihomo` 共用 `EncodeClash` 和 `LinkToProxy`，Surge 通过 `EncodeSurge` 调用已注册的 `SurgeCapable`。`v2ray` 通过 `FormatLinkForClient` 过滤并格式化链接，再对列表做 Base64 编码。`uri` 返回明文链接。 [订阅渲染器](../../api/clients.go) · [Clash](../../node/protocol/clash.go) · [Surge](../../node/protocol/surge.go) |
| 创建服务端适配器 | `GetMihomoAdapterForCheck` 通过 `LinkToProxy` 生成 `Proxy`，把 YAML 表示转为映射后交给内置 mihomo 解析。修改运行时字段时，以 `go.mod` 锁定的版本验证。 [适配器](../../services/mihomo/mihomo.go) · [Go 依赖](../../go.mod) |

## 新增协议

1. 确认上游分享链接格式、目标客户端配置文档，并准备各目标格式的脱敏测试样例。需要项目自有链接格式时，写明使用范围，并在不兼容的输出目标中滤除。Snell 是使用项目内部链接实现编辑和往返转换的示例。 [Snell 实现](../../node/protocol/snell.go) · [Surge 的 Snell 文档](https://manual.nssurge.com/policies/snell.html)
2. 在新文件中定义协议类型、解码器、编码器和 `LinkIdentity`。在 `init()` 通过 `MustRegisterProtocol` 注册规范名称、可解析的输入别名及支持的能力。保持筛选值和元数据字段路径稳定。仅用于输出兼容性判断、无需解析的前缀可用 `WithClientSupportAliases`。 [自注册示例](../../node/protocol/protocol_demo.go)
3. 按已实现的转换能力选构造器。`newProtocolSpec` 提供链接编解码和元数据。`newProxyProtocolSpec` 通过 `ProxyCapable` 补充 `链接 → Proxy` 和 `Proxy → 链接`。`newProxySurgeProtocolSpec` 再通过 `SurgeCapable` 增加 Surge 节点行。三个构造器默认依次声明 `v2ray`，`clash`、`mihomo`、`v2ray`，以及 `clash`、`mihomo`、`v2ray`、`surge`。必须核对默认值并按实际兼容性使用 `WithClientSupport`。 [构造器实现](../../node/protocol/protocol_meta.go) · [Mieru 的支持声明](../../node/protocol/mieru.go)
4. 可编辑字段需要标签、分组、选项、敏感值标记或多行输入时，在协议文件配置 `FieldMeta`，`Name` 使用 `Query.Type` 这样的 Go 字段路径。未显式声明元数据时，注册表从原型结构体推导。验证字段能在编辑器正确显示和保存。 [字段元数据](../../node/protocol/protocol_meta.go)
5. 同一次改动必须在中英文上游参考表中增加条目，写明实现文件、协议规范或官方上游源码、各受支持输入格式的来源、适用输出目标和版本限制。客户端字段映射须附目标客户端或内核的官方文档。上游没有发布格式规范时，标明作为依据的上游实现及标签或提交号，或明确记录项目自有格式和兼容范围。新增格式或变更格式语义时同步更新引用。

## 修改协议或扩展格式

- **修改字段、默认值或传输。** 先追踪受影响的方向，包括解析、重新编码、字段编辑、YAML 转换、内容哈希和客户端输出。确保已支持的别名与存量链接仍能读取。上游区分省略、显式 `false` 和零值时，转换也必须保留该区别。
- **扩展 YAML 导入或导出。** 复用已有的 `Proxy` 字段。协议专属的额外类型化字段由该协议文件实现 `proxyYAMLCodec`，并声明它接管的 YAML 键，避免与 `ClashExtra` 中保留的字段冲突。未建模的顶层字段可通过 `ClashExtra` 在原生 Clash/mihomo 导出中还原。sidecar 桥接和服务端适配器当前不还原这份存储的额外字段。不同输入的等价设置需要得到同一个内容哈希时，在协议文件通过 `proxyHashNormalizer` 归一化。 [YAML 编解码](../../node/protocol/clash_extra.go) · [哈希分发](../../node/protocol/protocol_hash.go) · [Sudoku 实现](../../node/protocol/sudoku.go)
- **为现有目标扩展导出。** 字段映射和单条配置的拒绝条件放回协议实现。`SupportsClient` 记录协议级兼容性，目前用于过滤 `v2ray` 输出。YAML 和 Surge 实际按能力接口分发，还需实现对应转换。`uri` 可能包含项目内部链接，是否能用取决于消费端。Surge 能力只负责生成节点行。 [注册表](../../node/protocol/protocol_meta.go) · [订阅渲染器](../../api/clients.go)
- **新增输出目标或外层输入格式。** 外层文本处理、模板组装、响应头和目标选择由相应共享层负责。扩展 Sub-Store 目标时沿用现有转换桥接，按需同步目标映射、可选设置、分享详情、批量导出和契约文档。协议字段仍通过注册表分发。 [Sub-Store 客户端](../../services/substore/client.go) · [目标设置](../../services/substore/settings.go) · [分享详情](../../webs/src/views/subscriptions/component/ShareManageDialog.jsx) · [批量导出](../../webs/src/views/subscriptions/component/ShareExportDialog.jsx)

## 现有协议示例

- **VLESS。** 链接查询字段、传输相关的 YAML 和 Surge 映射归 [vless.go](../../node/protocol/vless.go)。参见[现有 XHTTP 映射约定](getting-started.zh-CN.md#vless-xhttp-映射约定)、[Xray XHTTP 文档](https://xtls.github.io/config/transports/xhttp.html)和 [mihomo 传输文档](https://wiki.metacubex.one/config/proxies/transport/#xhttp-opts)。
- **Hysteria 2。** `hysteria2://` 和 `hy2://` 两种 scheme、链接认证、端口范围和各目标映射归 [hy2.go](../../node/protocol/hy2.go)。参见[官方 URI 文档](https://v2.hysteria.network/docs/developers/URI-Scheme/)。
- **VMess。** 现有的 Base64 JSON 链接编解码、默认值和各目标映射归 [vmess.go](../../node/protocol/vmess.go)。导入格式参见 [v2rayN 订阅示例](https://github.com/2dust/v2rayN/wiki/Description-of-subscription)，协议语义参见 [V2Fly 的 VMess 文档](https://www.v2fly.org/en_US/developer/protocols/vmess.html)。

历史兼容分支包括 YAML 导入时的 VLESS ECH 恢复，以及 URI 导出对部分旧链接编码的特殊重命名。修改这些路径时须保留现有行为和回归覆盖。新增协议专属规则应通过注册表接入。 [YAML 导入](../../node/sub.go) · [URI 渲染](../../api/clients.go) · [导入回归测试](../../node/sub_test.go)

## 各协议的上游参考

协议规范用于核对协议语义，格式文档用于核对配置或分享链接语法。表中的链接形态指 SublinkPro 识别的输入，包含别名和项目自有格式。声明某种配置或输出受支持前，须验证对应的客户端和内核。注册方式可参考 [ProtocolDemo](../../node/protocol/protocol_demo.go)。

| 协议与实现 | SublinkPro 链接形态 | 上游协议与格式参考 |
| --- | --- | --- |
| AnyTLS · [anytls.go](../../node/protocol/anytls.go) | `anytls://` | [AnyTLS 协议](https://github.com/anytls/anytls-go/blob/main/docs/protocol.md) · [AnyTLS URI](https://github.com/anytls/anytls-go/blob/main/docs/uri_scheme.md) |
| HTTP / HTTPS · [http.go](../../node/protocol/http.go) | `http://`、`https://` 代理链接共用编解码器 | [HTTP CONNECT，RFC 9110](https://datatracker.ietf.org/doc/html/rfc9110#section-9.3.6) · [Surge HTTP/HTTPS 代理配置](https://manual.nssurge.com/policies/overview.html) |
| Hysteria 1 · [hy.go](../../node/protocol/hy.go) | `hysteria://`、`hy://` | [Hysteria 1 协议](https://v1.hysteria.network/docs/protocol/) · [Hysteria 1 URI](https://v1.hysteria.network/docs/uri-scheme/) |
| Hysteria 2 · [hy2.go](../../node/protocol/hy2.go) | `hysteria2://`、`hy2://` | [Hysteria 2 协议](https://v2.hysteria.network/docs/developers/Protocol/) · [Hysteria 2 URI](https://v2.hysteria.network/docs/developers/URI-Scheme/) |
| MASQUE · [masque.go](../../node/protocol/masque.go) | 兼容的 `masque://` 链接及本项目扩展 | [CONNECT-UDP，RFC 9298](https://datatracker.ietf.org/doc/html/rfc9298) · [CONNECT-IP，RFC 9484](https://datatracker.ietf.org/doc/html/rfc9484) · [mihomo MASQUE 字段](https://wiki.metacubex.one/en/config/proxies/masque/) |
| Mieru · [mieru.go](../../node/protocol/mieru.go) | `mieru://`、`mierus://` | [Mieru 协议](https://github.com/enfein/mieru/blob/main/docs/protocol.md) · [Mieru 配置分享](https://github.com/enfein/mieru/blob/main/docs/client-install.md#sharing-client-settings) · [mihomo Mieru 字段](https://wiki.metacubex.one/en/config/proxies/mieru/) |
| NaiveProxy · [naive.go](../../node/protocol/naive.go) | `naive+https://`、`naive+quic://`。SublinkPro 另接受 `naive+http://` 及 HTTPS 别名 `naive://`、`naiveproxy://` | [NaiveProxy 上游实现](https://github.com/klzgrad/naiveproxy) · [社区分享链接格式](https://github.com/klzgrad/naiveproxy/issues/86) · [Mihomo YAML 字段](https://wiki.metacubex.one/config/proxies/naive/) · [Mihomo v1.19.36 适配器](https://github.com/MetaCubeX/mihomo/blob/v1.19.36/adapter/outbound/naive.go) · [v2rayN 链接格式](https://github.com/2dust/v2rayN/blob/master/v2rayN/ServiceLib/Handler/Fmt/NaiveFmt.cs) · [输出兼容性](../user/features/subscription-share.zh-CN.md#naiveproxy-支持) |
| OpenVPN · [openvpn.go](../../node/protocol/openvpn.go) | 项目内部 `openvpn://` | [OpenVPN 手册](https://openvpn.net/community-docs/community-articles/openvpn-2-6-manual/) · [mihomo OpenVPN 字段](https://wiki.metacubex.one/en/config/proxies/openvpn/) |
| Shadowsocks · [ss.go](../../node/protocol/ss.go) | `ss://` | [Shadowsocks SIP002 URI](https://shadowsocks.org/doc/sip002.html) · [SIP022 AEAD-2022](https://shadowsocks.org/doc/sip022.html) |
| ShadowsocksR · [ssr.go](../../node/protocol/ssr.go) | 旧版 `ssr://` | [ShadowsocksR 实现](https://github.com/shadowsocksrr/shadowsocksr) · [mihomo ShadowsocksR 字段](https://wiki.metacubex.one/en/config/proxies/ssr/) |
| Snell · [snell.go](../../node/protocol/snell.go) | 项目内部 `snell://` | [Surge 的 Snell 配置](https://manual.nssurge.com/policies/snell.html) · [mihomo Snell 字段](https://wiki.metacubex.one/en/config/proxies/snell/) |
| SOCKS5 · [socks5.go](../../node/protocol/socks5.go) | `socks5://` 代理链接 | [SOCKS5，RFC 1928](https://datatracker.ietf.org/doc/html/rfc1928) · [认证，RFC 1929](https://datatracker.ietf.org/doc/html/rfc1929) |
| Sudoku v1 · [sudoku.go](../../node/protocol/sudoku.go) | `sudoku://` 短链接及 SublinkPro YAML 扩展字段 | [Sudoku 短链格式](https://github.com/SUDOKU-ASCII/sudoku/blob/main/doc/README.md#short-link-format) · [Mihomo v1.19.35 适配器](https://github.com/MetaCubeX/mihomo/blob/v1.19.35/adapter/outbound/sudoku.go) · [Mihomo v1.19.36 适配器](https://github.com/MetaCubeX/mihomo/blob/v1.19.36/adapter/outbound/sudoku.go) · [SublinkPro 填充率兼容说明](../user/features/subscription-share.zh-CN.md#sudoku-支持) |
| Trojan · [trojan.go](../../node/protocol/trojan.go) | `trojan://` | [Trojan 协议](https://github.com/trojan-gfw/trojan/blob/master/docs/protocol.md) · [Trojan URL 工具](https://github.com/trojan-gfw/trojan-url) |
| TUIC · [tuic.go](../../node/protocol/tuic.go) | `tuic://` | [TUIC 规范](https://github.com/tuic-protocol/tuic/blob/master/SPEC.md) · [mihomo TUIC 字段](https://wiki.metacubex.one/en/config/proxies/tuic/) |
| VLESS · [vless.go](../../node/protocol/vless.go) | `vless://` | [Xray VLESS 协议](https://xtls.github.io/development/protocols/vless.html) · [Xray 分享链接提案](https://github.com/XTLS/Xray-core/discussions/716) |
| VMess · [vmess.go](../../node/protocol/vmess.go) | `vmess://`，载荷为 Base64 JSON | [V2Fly VMess 协议](https://www.v2fly.org/en_US/developer/protocols/vmess.html) · [v2rayN 订阅示例](https://github.com/2dust/v2rayN/wiki/Description-of-subscription) |
| WireGuard · [wireguard.go](../../node/protocol/wireguard.go) | `wireguard://`、`wg://`，支持手工导入 WireGuard 配置文本 | [WireGuard 协议](https://www.wireguard.com/protocol/) · [WireGuard 配置](https://www.wireguard.com/quickstart/) |

## 各客户端目标的官方参考

目标参数选择的是输出格式。验证时要记录实际消费端的平台和版本。SublinkPro 内置的 mihomo 和客户端所用内核可能版本不同。实现字段映射时先查上游文档，再对照待验证的内核或 sidecar 版本对应的源码或发布标签。

测试格式时显式传入 `client`。自动选择会检查 User-Agent 是否包含 `clash` 或 `surge`，均未命中时使用 `uri`。 [目标选择](../../api/clients.go)

| `client` 值 | SublinkPro 输出 | 官方参考 |
| --- | --- | --- |
| `clash`、`mihomo` | 共用原生 YAML 渲染器，兼容性依赖客户端实际内核。 | [mihomo 代理字段](https://wiki.metacubex.one/config/proxies/) · [mihomo VLESS](https://wiki.metacubex.one/config/proxies/vless/) · [mihomo 源码与标签](https://github.com/MetaCubeX/mihomo) |
| `surge` | 含 `[Proxy]` 节点行和模板段的原生 Surge 配置。 | [Surge 代理策略](https://manual.nssurge.com/policies/overview.html) · [Surge VLESS](https://manual.nssurge.com/policies/vless.html) |
| `v2ray` | Base64 包装的节点链接列表。使用 Xray 的客户端能消费相应链接时选此目标。 | [Xray VMessAEAD/VLESS 分享链接提案](https://github.com/XTLS/Xray-core/discussions/716) · [v2rayN 订阅格式](https://github.com/2dust/v2rayN/wiki/Description-of-subscription) · [V2Fly VMess 协议](https://www.v2fly.org/en_US/developer/protocols/vmess.html) |
| `uri` | 每行一个节点链接的明文列表，按各链接自己的 scheme 查证。 | [Xray 分享链接提案](https://github.com/XTLS/Xray-core/discussions/716) · [Shadowsocks SIP002](https://shadowsocks.org/doc/sip002.html) · [Hysteria 2 URI](https://v2.hysteria.network/docs/developers/URI-Scheme/) |
| `loon` | Sub-Store 转换为 Loon 格式。 | [Loon 节点语法](https://nsloon.app/en/docs/Node/) · [Loon 订阅指南](https://nsloon.app/en/docs/Node/subscription/) |
| `egern` | Sub-Store 转换为 Egern 格式。 | [Egern 代理配置](https://egernapp.com/docs/configuration/proxies/) |
| `stash` | Sub-Store 转换为 Stash 格式。 | [Stash 代理类型](https://stash.wiki/en/proxy-protocols/proxy-types) |
| `surfboard` | Sub-Store 转换为 Surfboard 格式。 | [Surfboard 代理配置](https://getsurfboard.com/docs/profile-format/proxy/) |
| `shadowrocket` | Sub-Store 转换为 Shadowrocket 格式，语法需用目标版本实测。 | [Shadowrocket 开发者的 App Store 页面](https://apps.apple.com/us/app/shadowrocket/id932747118) |
| `quanx` | Sub-Store 的 Quantumult X `QX` 目标。 | [Quantumult X 官方示例配置](https://github.com/crossutility/Quantumult-X/blob/master/sample.conf) |
| `sing-box` | Sub-Store 的 sing-box 目标。 | [sing-box 出站字段](https://sing-box.sagernet.org/en/docs/configuration/outbound/) |
| `json` | Sub-Store 通用 JSON 目标。 | [Sub-Store 上游项目](https://github.com/sub-store-org/Sub-Store) |

Sub-Store 需要启用 sidecar 并允许相应输出目标。SublinkPro 将桥接 YAML 交给 sidecar 转换节点，完整模板的规则、策略组和 DNS 配置不在转换范围内。用目标客户端验证转换结果。 [Sub-Store 配置](../user/configuration.zh-CN.md#sub-store-sidecar-转换) · [项目订阅输出格式](../user/features/subscription-share.zh-CN.md#订阅输出格式)

## 提交评审前验证

- 在 `<protocol>_test.go` 覆盖支持的 scheme、代表性字段值、非法输入及链接往返。变更涉及 IPv6、转义值或省略与显式默认值的区别时，也应纳入测试。使用虚构凭据。
- 格式改动要检查受影响的完整链路。例如导入 YAML、检查保存的链接、编辑字段后再次导出。验证映射字段、需要保留的额外字段和预期的等价输入去重。 [协议测试](../../node/protocol/vless_test.go) · [导入测试](../../node/sub_protocol_test.go)
- 验证受影响的 `/c/` 输出和不支持的配置。sidecar 变更要检查转换目标和桥接载荷，运行时变更要验证内置适配器。声明兼容性时记录已验证的客户端、内核和 sidecar 版本。 [订阅测试](../../api/clients_test.go) · [sidecar 测试](../../services/substore/client_test.go) · [运行时测试](../../services/mihomo/mihomo_test.go)
- 执行适用的[开发验证](development-workflow.zh-CN.md#3-本地验证)，并在同一次改动中检查中英文上游引用及支持说明是否同步。修改 `/api/v1/*` 或 `/c/` 行为时同步更新 Skill API 参考。 [跨层同步检查](../../.agents/skills/cross-layer-sync/SKILL.md)
