[简体中文](protocol-development.zh-CN.md) | English

[Guide index](README.en.md)

# Protocol Development

## Required ownership

- Add each new protocol as a self-registering `node/protocol/<protocol>.go` file. Put protocol-specific types, aliases, link codecs, field metadata, defaults, validation, format mappings, and runtime and client compatibility rules in that implementation. Keep tests beside it in `<protocol>_test.go`. Add an option, alias, or transport variant to the existing file when it uses the same protocol identity.
- Shared code owns container detection, registry dispatch, template assembly, persistence orchestration, UI rendering, and adapter lifecycle. Do not add protocol-name branches to handlers, subscription renderers, models, runtime services, or UI code. When an existing capability cannot express a requirement, add the smallest reusable registry capability for that requirement and keep its implementation with the protocol. Add a shared field to `Proxy` only when it belongs to the common representation. See the [registry](../../node/protocol/protocol_meta.go) and [Clash YAML codec](../../node/protocol/clash_extra.go).
- Before declaring support, identify the input format, output target, and tested client or core version. A protocol can be editable or exportable even when a particular client or the bundled runtime cannot execute it. Document representational limits and add tests for any skipped or rejected configuration. Do not silently drop connection-critical options or change the transport or security mode.

## Where each path enters

| Path | Existing integration |
| --- | --- |
| Paste a node link | The node handler uses the registry to identify and read the link. The protocol owns URI parsing, encoding, and `LinkIdentity`. Manual Clash YAML and WireGuard configuration also have format detection at this entry point. [Node handler](../../api/node.go) |
| Import an airport subscription | The importer tries Clash/mihomo YAML, including supported providers, and can parse Base64 or plain node links. Links go through `LinkToProxy`. Proxy entries are converted to a stored node link through `GenerateProxyLink` and normally `EncodeProxyLink`. The manual YAML path also calls `GenerateProxyLink`. [Subscription importer](../../node/sub.go) |
| Edit protocol fields | Raw node parsing and editing use the registered decoder, encoder, and field paths. The frontend consumes `/api/v1/nodes/protocol-ui-meta` for protocol metadata. [Raw node codec](../../node/protocol/node_raw.go) · [API handlers](../../api/node_raw.go) · [Node editor](../../webs/src/views/nodes/component/NodeRawProtocolDialog.jsx) |
| Export a subscription | `/c/` resolves the format and invokes the renderer. The `clash` and `mihomo` renderers share `EncodeClash` and `LinkToProxy`. Surge uses `EncodeSurge` and the registered `SurgeCapable` implementation. `v2ray` filters links using `SupportsClientForLink` and Base64-encodes the list. `uri` returns plain links. [Renderers](../../api/clients.go) · [Clash](../../node/protocol/clash.go) · [Surge](../../node/protocol/surge.go) |
| Create a server-side adapter | `GetMihomoAdapterForCheck` builds a `Proxy` via `LinkToProxy`, converts the YAML representation to a map, and passes it to the bundled mihomo parser. Verify against the version in `go.mod` when changing runtime-facing fields. [Adapter](../../services/mihomo/mihomo.go) · [Go dependencies](../../go.mod) |

## Add a protocol

1. Start with the upstream share-link format, the target client's configuration reference, and synthetic examples for the formats in scope. If the project needs an internal link format, document its scope and keep it out of incompatible outputs. Snell is an example of a SublinkPro link form used for editing and round trips. [Snell implementation](../../node/protocol/snell.go) · [Surge Snell reference](https://manual.nssurge.com/policies/snell.html)
2. In the new file, define the typed model, decoder, encoder, and `LinkIdentity`. Register the canonical name, real input aliases, and capabilities in `init()` with `MustRegisterProtocol`. Keep the filter key and metadata field paths stable. Use `WithClientSupportAliases` only when a prefix identifies a protocol for client filtering without becoming a decodable alias. Follow the [registration example](../../node/protocol/protocol_demo.go).
3. Select a registration constructor based on the implemented conversions. `newProtocolSpec` provides the link codec and metadata. `newProxyProtocolSpec` adds `ProxyCapable` for `link → Proxy` and `Proxy → link`. `newProxySurgeProtocolSpec` also adds `SurgeCapable` for Surge node lines. Review the constructor's defaults and apply `WithClientSupport` for actual compatibility. The base, proxy, and proxy-plus-Surge constructors default to `v2ray`, `clash`/`mihomo`/`v2ray`, and `clash`/`mihomo`/`v2ray`/`surge` respectively. [Constructors](../../node/protocol/protocol_meta.go) · [Mieru support declaration](../../node/protocol/mieru.go)
4. Supply `FieldMeta` when editable fields need labels, groups, options, secret handling, or multiline presentation. Set `Name` to the Go field path, such as `Query.Type`. When explicit metadata is omitted, the registry infers fields from the prototype. Verify the editor can display and save fields that are part of the supported editing contract. [Field metadata](../../node/protocol/protocol_meta.go)
5. In the same change, add the protocol to the upstream reference table in both languages. Record the implementation file, the protocol specification or official upstream source, the source for each supported import format, the intended output targets, and applicable version constraints. Use the client or core's official format documentation for target mappings. When upstream has no published format specification, identify the relevant upstream implementation and tag or commit, or explicitly document a SublinkPro-owned format and its compatibility limits. Update these references when adding formats or changing their semantics.

## Change a protocol or extend a format

- **Change a field, default, or transport.** Trace the affected directions before editing, including parsing, re-encoding, raw edits, YAML conversion, content hashes, and client rendering. Keep accepted aliases and existing stored links readable. Preserve differences among omitted, explicitly `false`, and zero values when the upstream format distinguishes them.
- **Extend YAML import or export.** Reuse existing `Proxy` fields and implement `proxyYAMLCodec` in the protocol file for its additional typed fields. Declare the YAML keys it owns so they are excluded from retained `ClashExtra`. Unmodeled top-level fields can round trip through `ClashExtra` for native Clash/mihomo export. The sidecar bridge and server-side adapter do not restore those stored extras. Use `proxyHashNormalizer` in the protocol file when equivalent settings from different inputs need the same content hash. [YAML codec](../../node/protocol/clash_extra.go) · [Hash dispatch](../../node/protocol/protocol_hash.go) · [Sudoku implementation](../../node/protocol/sudoku.go)
- **Extend export to an existing target.** Implement its field mapping and per-configuration rejection in the protocol implementation. `SupportsClient` records protocol-level compatibility and currently drives `v2ray` filtering. YAML and Surge dispatch through their capability interfaces, so changing the declaration alone does not enable or disable those conversions. `uri` may include project-specific links and its output makes no client compatibility guarantee. Surge node line export does not implement Surge profile import. [Registry](../../node/protocol/protocol_meta.go) · [Subscription renderers](../../api/clients.go)
- **Add an output target or input container.** Keep container parsing, template assembly, response headers, and target selection in their shared layers. For a Sub-Store target, use the existing conversion bridge and update the target mapping, selectable settings, share details, batch export, and contract documentation as applicable. Keep protocol field mappings behind registry dispatch. [Sub-Store client](../../services/substore/client.go) · [Target settings](../../services/substore/settings.go) · [Share details](../../webs/src/views/subscriptions/component/ShareManageDialog.jsx) · [Batch export](../../webs/src/views/subscriptions/component/ShareExportDialog.jsx)

## Existing implementations

- **VLESS.** Link query fields and transport-specific YAML and Surge mappings belong in [vless.go](../../node/protocol/vless.go). See the [existing XHTTP mapping notes](getting-started.md#vless-xhttp-mapping-conventions), [Xray XHTTP reference](https://xtls.github.io/en/config/transports/xhttp.html), and [mihomo transport reference](https://wiki.metacubex.one/en/config/proxies/transport/#xhttp-opts).
- **Hysteria 2.** The `hysteria2://` and `hy2://` schemes, URI authentication, port ranges, and target mappings belong in [hy2.go](../../node/protocol/hy2.go). See the [official URI reference](https://v2.hysteria.network/docs/developers/URI-Scheme/).
- **VMess.** The existing Base64-JSON link codec, defaults, and target mappings belong in [vmess.go](../../node/protocol/vmess.go). See [v2rayN's subscription examples](https://github.com/2dust/v2rayN/wiki/Description-of-subscription) for the consumer format and [V2Fly's VMess reference](https://www.v2fly.org/en_US/developer/protocols/vmess.html) for protocol semantics.

Existing compatibility branches include VLESS ECH restoration during YAML import and special rewrites for legacy link encodings in URI export. Preserve their behavior and regression coverage when touching those paths. Put new protocol-specific rules behind the registry. [YAML import](../../node/sub.go) · [URI renderer](../../api/clients.go) · [Import regression tests](../../node/sub_test.go)

## Upstream references by protocol

Use the protocol reference for protocol behavior and the format reference for configuration or share syntax. The recognized link forms describe SublinkPro input, including aliases and project-specific forms. Check the relevant client and core before claiming support for an output or a configuration variant. The repository's [ProtocolDemo](../../node/protocol/protocol_demo.go) illustrates registration.

| Protocol and implementation | SublinkPro link forms | Upstream protocol and format references |
| --- | --- | --- |
| AnyTLS · [anytls.go](../../node/protocol/anytls.go) | `anytls://` | [AnyTLS protocol](https://github.com/anytls/anytls-go/blob/main/docs/protocol.md) · [AnyTLS URI](https://github.com/anytls/anytls-go/blob/main/docs/uri_scheme.md) |
| HTTP / HTTPS · [http.go](../../node/protocol/http.go) | `http://`, `https://` proxy links use a shared codec | [HTTP CONNECT, RFC 9110](https://datatracker.ietf.org/doc/html/rfc9110#section-9.3.6) · [Surge HTTP/HTTPS policy syntax](https://manual.nssurge.com/policies/overview.html) |
| Hysteria 1 · [hy.go](../../node/protocol/hy.go) | `hysteria://`, `hy://` | [Hysteria 1 protocol](https://v1.hysteria.network/docs/protocol/) · [Hysteria 1 URI](https://v1.hysteria.network/docs/uri-scheme/) |
| Hysteria 2 · [hy2.go](../../node/protocol/hy2.go) | `hysteria2://`, `hy2://` | [Hysteria 2 protocol](https://v2.hysteria.network/docs/developers/Protocol/) · [Hysteria 2 URI](https://v2.hysteria.network/docs/developers/URI-Scheme/) |
| MASQUE · [masque.go](../../node/protocol/masque.go) | Compatible `masque://` links with project-specific extensions | [CONNECT-UDP, RFC 9298](https://datatracker.ietf.org/doc/html/rfc9298) · [CONNECT-IP, RFC 9484](https://datatracker.ietf.org/doc/html/rfc9484) · [mihomo MASQUE fields](https://wiki.metacubex.one/en/config/proxies/masque/) |
| Mieru · [mieru.go](../../node/protocol/mieru.go) | `mieru://`, `mierus://` | [Mieru protocol](https://github.com/enfein/mieru/blob/main/docs/protocol.md) · [Mieru sharing configuration](https://github.com/enfein/mieru/blob/main/docs/client-install.md#sharing-client-settings) · [mihomo Mieru fields](https://wiki.metacubex.one/en/config/proxies/mieru/) |
| OpenVPN · [openvpn.go](../../node/protocol/openvpn.go) | `openvpn://` internal form | [OpenVPN manual](https://openvpn.net/community-docs/community-articles/openvpn-2-6-manual/) · [mihomo OpenVPN fields](https://wiki.metacubex.one/en/config/proxies/openvpn/) |
| Shadowsocks · [ss.go](../../node/protocol/ss.go) | `ss://` | [Shadowsocks SIP002 URI](https://shadowsocks.org/doc/sip002.html) · [SIP022 AEAD-2022](https://shadowsocks.org/doc/sip022.html) |
| ShadowsocksR · [ssr.go](../../node/protocol/ssr.go) | Legacy `ssr://` | [ShadowsocksR implementation](https://github.com/shadowsocksrr/shadowsocksr) · [mihomo ShadowsocksR fields](https://wiki.metacubex.one/en/config/proxies/ssr/) |
| Snell · [snell.go](../../node/protocol/snell.go) | `snell://` internal form | [Surge Snell policy](https://manual.nssurge.com/policies/snell.html) · [mihomo Snell fields](https://wiki.metacubex.one/en/config/proxies/snell/) |
| SOCKS5 · [socks5.go](../../node/protocol/socks5.go) | `socks5://` proxy link | [SOCKS5, RFC 1928](https://datatracker.ietf.org/doc/html/rfc1928) · [Authentication, RFC 1929](https://datatracker.ietf.org/doc/html/rfc1929) |
| Sudoku · [sudoku.go](../../node/protocol/sudoku.go) | `sudoku://` short links | [Sudoku upstream](https://github.com/SUDOKU-ASCII/sudoku) · [mihomo Sudoku fields](https://wiki.metacubex.one/en/config/proxies/sudoku/) |
| Trojan · [trojan.go](../../node/protocol/trojan.go) | `trojan://` | [Trojan protocol](https://github.com/trojan-gfw/trojan/blob/master/docs/protocol.md) · [Trojan URL tooling](https://github.com/trojan-gfw/trojan-url) |
| TUIC · [tuic.go](../../node/protocol/tuic.go) | `tuic://` | [TUIC specification](https://github.com/tuic-protocol/tuic/blob/master/SPEC.md) · [mihomo TUIC fields](https://wiki.metacubex.one/en/config/proxies/tuic/) |
| VLESS · [vless.go](../../node/protocol/vless.go) | `vless://` | [Xray VLESS protocol](https://xtls.github.io/en/development/protocols/vless.html) · [Xray share-link proposal](https://github.com/XTLS/Xray-core/discussions/716) |
| VMess · [vmess.go](../../node/protocol/vmess.go) | `vmess://` with Base64 JSON | [V2Fly VMess protocol](https://www.v2fly.org/en_US/developer/protocols/vmess.html) · [v2rayN subscription examples](https://github.com/2dust/v2rayN/wiki/Description-of-subscription) |
| WireGuard · [wireguard.go](../../node/protocol/wireguard.go) | `wireguard://`, `wg://` and manual WireGuard config import | [WireGuard protocol](https://www.wireguard.com/protocol/) · [WireGuard configuration](https://www.wireguard.com/quickstart/) |

## Official references by client target

The target key selects an output format. Verify it against the consuming client's platform and version. The bundled mihomo dependency and the client's core can be different versions. For implementation work, use upstream documentation for the field semantics and check the source or release tag matching the core or sidecar being tested.

Set `client` explicitly in format tests. Automatic selection checks the User-Agent for `clash` or `surge` and defaults to `uri` when neither matches. [Target selection](../../api/clients.go)

| `client` value | SublinkPro output | Official reference |
| --- | --- | --- |
| `clash`, `mihomo` | Native YAML via the same renderer. Check compatibility with the client's actual core. | [mihomo proxy fields](https://wiki.metacubex.one/en/config/proxies/) · [mihomo VLESS](https://wiki.metacubex.one/en/config/proxies/vless/) · [mihomo source and tags](https://github.com/MetaCubeX/mihomo) |
| `surge` | Native Surge profile containing `[Proxy]` lines and template sections. | [Surge proxy policies](https://manual.nssurge.com/policies/overview.html) · [Surge VLESS](https://manual.nssurge.com/policies/vless.html) |
| `v2ray` | Base64-wrapped node links. Use this target for Xray-oriented clients that consume the supported links. | [Xray VMessAEAD/VLESS share-link proposal](https://github.com/XTLS/Xray-core/discussions/716) · [v2rayN subscription formats](https://github.com/2dust/v2rayN/wiki/Description-of-subscription) · [V2Fly VMess protocol](https://www.v2fly.org/en_US/developer/protocols/vmess.html) |
| `uri` | Plain text with one link per line. Check each link's scheme. | [Xray share-link proposal](https://github.com/XTLS/Xray-core/discussions/716) · [Shadowsocks SIP002](https://shadowsocks.org/doc/sip002.html) · [Hysteria 2 URI](https://v2.hysteria.network/docs/developers/URI-Scheme/) |
| `loon` | Sub-Store conversion for Loon. | [Loon node syntax](https://nsloon.app/en/docs/Node/) · [Loon subscription guide](https://nsloon.app/en/docs/Node/subscription/) |
| `egern` | Sub-Store conversion for Egern. | [Egern proxies](https://egernapp.com/docs/configuration/proxies/) |
| `stash` | Sub-Store conversion for Stash. | [Stash proxy types](https://stash.wiki/en/proxy-protocols/proxy-types) |
| `surfboard` | Sub-Store conversion for Surfboard. | [Surfboard proxy section](https://getsurfboard.com/docs/profile-format/proxy/) |
| `shadowrocket` | Sub-Store conversion for Shadowrocket. Verify syntax with the actual client version. | [Shadowrocket publisher listing](https://apps.apple.com/us/app/shadowrocket/id932747118) |
| `quanx` | Sub-Store `QX` target for Quantumult X. | [Quantumult X sample configuration](https://github.com/crossutility/Quantumult-X/blob/master/sample.conf) |
| `sing-box` | Sub-Store sing-box target. | [sing-box outbound schemas](https://sing-box.sagernet.org/en/docs/configuration/outbound/) |
| `json` | Sub-Store generic JSON target. | [Sub-Store upstream](https://github.com/sub-store-org/Sub-Store) |

Sub-Store targets require an enabled sidecar and an allowed output target. SublinkPro passes bridge YAML to the sidecar for node conversion. Full template rules, policy groups, and DNS configuration stay outside this conversion. Check the sidecar output with the intended client. [Sub-Store configuration](../user/configuration.md#sub-store-sidecar-conversion) · [Project subscription formats](../user/features/subscription-share.md#subscription-output-formats)

## Verification before review

- In `<protocol>_test.go`, cover the supported schemes, representative field values, invalid input, and link round trips. Include IPv6, escaped values, and unset versus explicit defaults where they affect the change. Use synthetic credentials.
- For format changes, check the affected end-to-end path. For example, import YAML, verify the saved link, edit a field, and export it again. Assert that mapped fields and required retained fields survive and that equivalent inputs deduplicate when intended. [Protocol tests](../../node/protocol/vless_test.go) · [Import tests](../../node/sub_protocol_test.go)
- Test the affected `/c/` output and unsupported configurations. For a sidecar change, check the target and bridge payload. For a runtime change, exercise the bundled adapter. For compatibility claims, record the client, core, and sidecar versions actually verified. [Subscription tests](../../api/clients_test.go) · [Sidecar tests](../../services/substore/client_test.go) · [Runtime tests](../../services/mihomo/mihomo_test.go)
- Run the applicable [development checks](development-workflow.md#3-validate-locally). Review the bilingual upstream references and support documentation as part of the same change. Update the Skill API reference when changing `/api/v1/*` or `/c/` behavior. See the [cross-layer checklist](../../.agents/skills/cross-layer-sync/SKILL.md).
