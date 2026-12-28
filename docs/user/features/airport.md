[简体中文](airport.zh-CN.md) | English

[Guide index](../README.en.md)

# Airport Subscription Management

SublinkPro provides complete airport subscription management. It can convert subscriptions into nodes, and also monitor and manage airport services in detail.

---

## 💡 Core Features

| Feature | Description |
|:---|:---|
| **📥 Multi format import** | Automatically parses Clash/mihomo and proxy-link subscriptions, including official Mieru and Sudoku share links |
| **⏱️ Smart scheduled updates** | Built in Crontab level scheduler, with interval or Cron expression updates, keeping nodes fresh |
| **📊 Traffic usage monitoring** | Parses the `Subscription-Userinfo` response header and shows **used upload**, **used download**, **total traffic**, and **expiration time** |
| **🚀 Update now** | One click “fetch now” plus real time callbacks, so latest traffic data and node lists appear without refreshing the page |
| **⚡ Post update check** | Airports can bind node check profiles. After a subscription update succeeds, the airport's nodes can be checked immediately |
| **🤖 Bot integration** | Telegram Bot can query remaining traffic, expiration time, and trigger update tasks remotely |

### Clash / mihomo boolean compatibility

Recognized node boolean fields (`udp`, `tls`, `skip-cert-verify`, `tfo`, `mptcp`, `disable-sni`, `remote-dns-resolve`) and group fields (`include-all`, `include-all-providers`) accept native YAML booleans or the quoted lowercase strings `"true"` / `"false"`. This applies to inline nodes and HTTP provider imports, including YAML aliases and merges. Prefer native booleans when generating subscriptions.

Names, passwords and unknown extension values retain their original string types. Other invalid boolean values still produce a parsing error rather than being silently converted.

### Node test summary

The two numbers in the test column are **latency pass count / download speed pass count**, not success/failure counts. A current node's latency or speed check timestamp, or a terminal test status (`success`, `timeout`, `error`), is evidence of a check even when both pass counts are zero. Such airports show **0 / 0**; only airports without check records show **Not tested**. Airports with zero nodes show **No nodes**. A zero speed pass count does not by itself mean download tests ran: latency-only checks also leave this count at zero.

These statistics summarize the airport's current nodes, not a completed run or permanent availability. They do not indicate that a task is running or that every node has been checked. Subscription updates retain results for retained nodes; newly imported/replaced nodes have no check history, and deleted nodes no longer contribute.

### Subscription refresh and node preservation

Changing YAML formatting, comments, or node order preserves matching node IDs, remarks, tags, test results, and direct subscription selections. This also applies to existing nodes whose links match on the first refresh after upgrading.

If a selected HTTP provider fails or some entries cannot be converted, the refresh imports the usable nodes and keeps unmatched existing nodes. The task result indicates that the snapshot was incomplete. A refresh with no usable nodes fails and keeps existing nodes. A database write failure rolls back the refresh.

#### Keep historical nodes based on test results

Configure **Historical node retention** in the airport editor. It is disabled by default. A complete refresh evaluates only saved nodes that disappeared from the original upstream subscription and would otherwise be removed. Usual filtering and deduplication still apply to entries that appear upstream. When a historical node conflicts with a node actually synced to the same airport, the synced node takes precedence. Upstream entries skipped by cross-airport deduplication do not participate in that airport's historical protocol-field deduplication.

- The latency condition accepts a successful latest check, optionally below a threshold in ms. The download condition accepts a successful latest speed test, optionally above a threshold in MB/s. A value equal to the threshold does not qualify.
- When both conditions are enabled, match either by default or choose to require both. Set both conditions to Off to disable retention.
- Test results are valid for the last **24 hours** by default. Change the number of hours or select Unlimited. Each condition uses its own latest saved result.

Kept nodes retain their IDs, tags, test results, and downstream subscription selections. The task summary shows how many historical nodes were kept. The next complete refresh reevaluates nodes after a settings change, failed retest, or result expiry. A scheduled node check or a post-update check of the entire airport can retest historical nodes. Post-update checks limited to changed and new nodes exclude nodes that were only kept.

### Clash / mihomo `proxy-providers` compatibility

- Airport subscription import supports `proxy-providers` in Clash / mihomo YAML. If top level `proxies` is missing but providers contain nodes, those provider nodes are expanded and imported as normal nodes.
- The system currently fetches remote providers with `type: http`, reusing the airport subscription's proxy download and ignore TLS certificate verification behavior. Provider requests always carry User-Agent. Custom Header values are inherited only when the provider URL and root subscription URL have the same host. Cross host providers and cross host redirects do not carry custom Header values.
- The system first expands providers referenced by `proxy-groups[].use`. If groups enable `include-all` / `include-all-providers`, or if no group references any provider, all HTTP providers are expanded in declared order.
- Provider responses support standard YAML top level `proxies`. If a provider returns base64 or plaintext URI line lists, they are parsed with normal subscription link compatibility.
- Local `file` providers, provider cache, scheduled health checks, full mihomo override semantics, and a provider's own `proxy` routing are not implemented. These runtime features should still be handled by Clash / mihomo clients.

### VLESS / XHTTP compatibility

- Airport subscription import now supports `type=xhttp` in `vless://` links.
- When the upstream subscription is Clash / mihomo YAML and a node is `type: vless` with `network: xhttp`, the system reads `xhttp-opts` and writes it back as a VLESS URL.
- Supported top level URL fields include `type`, `encryption`, `path`, `host`, `mode`, `extra`, and `ech`.
- The VLESS URL's `extra` carries XHTTP headers, padding, session, sequence, uplink, connection reuse, and download options through to Clash/mihomo output. After upgrading, refresh the airport subscription to recover omitted options from the upstream configuration.
- Top level `ech` maps first to mihomo top level `ech-opts`: fixed base64 ECHConfig values are written to `config`, while Xray DNS / URI style values are mapped on a best effort basis to what mihomo can express.
- When the airport subscription itself is Clash/mihomo YAML and import can only restore `query-server-name` from top level `ech-opts`, the system rebuilds the saved node link before storage as `ech=<query-server-name>+https://dns.alidns.com/dns-query` using local compatibility rules.
- `extra.downloadSettings.echOpts` still maps only to mihomo `xhttp-opts.download-settings.ech-opts`. It is not mixed with top level `ech-opts`.

### Mieru compatibility

- Airport subscriptions accept `type: mieru` in Clash/mihomo YAML and both official share-link formats in plaintext or Base64 node lists. Subscription import stores single-server Mieru nodes as official simple links (`mierus://`). See [Mieru output notes](subscription-share.md#mieru-output-notes).
- Mieru is not output to v2ray or Surge. Those clients are currently outside SublinkPro's Mieru support scope.

### Sudoku compatibility

Airport subscriptions accept `type: sudoku` entries in Clash/mihomo YAML and official `sudoku://` short links in plaintext or Base64 node lists. Select `Sudoku` in the airport protocol filter to limit imports to those nodes. [Sudoku support](subscription-share.md#sudoku-support)

### NaiveProxy compatibility

Airport subscriptions accept `type: naive` entries in Clash/mihomo YAML and `naive+https://` or `naive+quic://` share links in plaintext or Base64 node lists. Select **NaiveProxy** in the airport protocol filter. [NaiveProxy support](subscription-share.md#naiveproxy-support)

### OpenVPN compatibility

- Airport subscription import supports `type: openvpn` nodes in Clash/mihomo YAML and preserves the Mihomo OpenVPN fields, including transport, cipher/auth, certificate and key blocks, TLS static keys, credentials, keepalive, IP stack, DNS, and shared connection-layer options.
- SublinkPro stores the node as an internal `openvpn://server:port?...#name` round-trip link. It is not an official OpenVPN share-link format and direct `.ovpn` file import is not included.
- OpenVPN is output to Clash/mihomo only. v2ray and Surge outputs skip it. Certificate and private-key content is URL-encoded, not encrypted, in the internal link.

### Snell compatibility

- Airport subscription import supports `type: snell` nodes in Clash/mihomo YAML, preserving official mihomo fields: `server`, `port`, `psk`, `version`, `udp`, `obfs-opts` (`mode`, `host`), and the shared connection-layer options `tfo`, `mptcp`, `interface-name`, `routing-mark`, and `ip-version`.
- Snell has no official share-link schema. When saving nodes, the system uses an internal editable form, `snell://server:port?psk=...&version=...&obfs=...&obfs-host=...#name`, for Clash/mihomo YAML import write back, Surge output, and later export.
- Snell is output to Clash/mihomo and Surge only. v2ray is currently outside SublinkPro's Snell support scope.

---

## 📱 UI Display

The subscription list clearly shows the state of each airport, including:

- Last update time
- Next scheduled update time
- Visual traffic progress bar

This gives a direct overview of airport usage.

---

## Usage Flow

### Add an airport subscription

1. Open the “Airport Management” page.
2. Click “Add Airport”.
3. Fill in the subscription link and name.
4. Configure request settings as needed, such as User-Agent, custom Header, and proxy download.
5. Configure an update policy, optional. To check nodes immediately after subscription update, enable “post update check” in advanced options and choose a node check profile.
6. Save and fetch nodes.

After “post update check” is enabled, checks are triggered only when the current airport subscription updates successfully. The check range is limited to nodes from this airport's latest update. It does not wait for the node check profile's own schedule, and it does not expand to nodes from other airports. If “only check changed and new nodes” is enabled, SublinkPro checks only nodes that were added or whose proxy configuration changed during this fetch. Display-name, sort-order, country-backfill and `ClashExtra`-only changes update stored metadata without requesting a new check; when no node needs a check, it skips the post update check instead of falling back to all airport nodes. Node check tasks triggered by this feature are marked as “airport update” in Task Center, so they can be distinguished from “manual” and “scheduled” triggers.

### Sort airports

Set **Sort priority** in **Basic Information** when adding or editing an airport. The default is `0` and both positive and negative integers are accepted. Higher priorities appear first. Airports with the same priority are ordered by ID, lowest first.

The order applies across filtered and paginated results, as well as to the airport lists in the dashboard, subscription editor, node checks, and Telegram.

### Node processing: filters and rename rules

In “Node Processing, applied during fetch” inside the airport edit dialog, you can configure:

- **Node name filters**: whitelist and blacklist rules to filter nodes by name (text match or regex).
- **Protocol filters**: whitelist and blacklist to filter nodes by protocol type (ss, vmess, trojan, etc.).
- **Node name preprocessing**: rename rules to transform node names (text replacement or regex).
- **Deduplication rules**: custom deduplication logic to remove duplicate nodes within the same airport.

**Global node processing rules**: In addition to airport-specific rules, you can configure global rules in “Settings → Global Node Processing”. Global rules apply to all airports and stack with airport-specific rules:

- **Rule application order**: Global filters → Airport filters → Deduplication → Global rename → Airport rename → Name uniqueness
- **Filter stacking**: Global and airport blacklists/whitelists are merged.
- **Rename stacking**: Global rename rules apply first, then airport rename rules.

Notes:

- All node processing rules take effect **when fetching subscriptions**. After changes, refetch the airport to apply them to existing nodes.
- Filtered nodes are not stored in the database.
- Global rules can be accessed from the airport management page via the “Global Rules” button in the toolbar.

### Node processing: unique names

In “Node Processing, applied during fetch” inside the airport edit dialog, you can configure unique node names:

- **Unique node names**: add a stable prefix to nodes imported from the current airport to avoid name conflicts between airports.
- **Unique names inside airport**: when duplicate names exist inside the same airport, append `-1`, `-2`, `-3`, and so on to the current node name.

Notes:

- Both switches take effect **when fetching subscriptions**. After changes, refetch the airport to apply them to existing nodes.
- Airport prefix uniqueness and within airport sequence numbering can be enabled together. The system first generates the airport prefix, then appends `-1`, `-2`, and so on for duplicates inside the same airport.
- Within airport sequence numbering can be enabled alone. In that case, no airport prefix is added, and only same airport duplicates get numeric suffixes.
- Numbering is calculated **per duplicate name group**, not as one continuous sequence for the whole airport. For example, duplicated `HK` nodes become `HK-1`, `HK-2`, while duplicated `US` nodes start separately from `US-1`.

### Node processing: country pre auto-fill and backfill

Airport advanced options include two country fill switches. They use the country rules configured in `Settings -> Country Rules` to read country keywords, city names, country codes, or flag emoji from the upstream node name, then write the matched country code to the node.

- **Auto-fill country for new nodes**: when an airport is fetched, newly imported nodes with an empty country field are matched against enabled country rules. If a rule matches the upstream node name, the node stores that rule's country code, such as `HK`, `US`, or `JP`.
- **Backfill country for existing nodes**: when an airport is fetched, every existing node from the same airport that still has an empty country field is matched against the current upstream node name, including nodes that otherwise do not need a name, link, or order update. This is useful after enabling country rules on an airport that already has nodes. Enabling this option also enables **Auto-fill country for new nodes**.

Country fill is name-based rule matching, not landing-IP detection. It does not dial the node, test the exit IP, or overwrite a country code that already exists. If no enabled country rule matches the node name, the country field stays empty.

Recommended usage:

1. Open `Settings -> Country Rules` and confirm the default rules cover the node names used by your airports. Add or adjust regex patterns when a provider uses custom names.
2. Enable **Auto-fill country for new nodes** on airports where future imported nodes should get country codes automatically.
3. Enable **Backfill country for existing nodes** when old nodes from the same airport already exist without country codes. The Web UI will turn on new-node auto-fill at the same time. Fetch the airport once; you can disable backfill afterward if you only needed a one-time fill.

Example: if the `HK` country rule pattern matches `香港`, `HK`, `Hong Kong`, or the Hong Kong flag emoji, a node named `香港 01` or `HK Premium 01` will be stored with country code `HK` during airport fetch.

### Node names and remarks

Nodes fetched from airports store two names:

- **Original name**: comes from the airport subscription link and refreshes when the airport updates.
- **Remark name**: a custom name maintained by users in the node edit dialog. Airport updates do not overwrite it. Global node remarks must be unique.

When editing a node in “Node Management”, use “Actual use name” to choose which name is used by subscription output, node rename rules, chain proxy, and node scripts:

- **Use original name**: operate on the original name from the airport subscription. Suitable when you want to follow upstream naming exactly.
- **Use remark name**: operate on the user remark as the actual node name. Suitable for custom naming that should survive airport updates.

Switching back to “Use original name” restores use of the airport subscription name. The remark name is kept, so you can switch back later.

Note: Manual remark edits are rejected if they duplicate another node remark. When airport automatic import produces duplicate remarks, the system first generates `original name@airport name`. If that is still duplicated, it appends numbering, for example `香港 01@机场B-2`. Automatic imports without an airport source use normal numbering to keep global uniqueness.

### Request settings

Airport “Request Settings” configure request parameters used when fetching subscriptions:

- `User-Agent`: set with a dedicated input for common client UAs or manual input.
- **Custom Header**: add multiple headers with `Header name` + `Header value`, useful for airports that need extra auth or source identification.
- `Use proxy download`: fetch subscriptions through a specified node or automatically selected best node.

Notes:

- Custom Header values are sent with airport subscription requests.
- If “fetch usage information” is enabled, the system reuses the same custom Header values when refreshing airport usage.
- `User-Agent` is managed as a separate field. Custom Header does not allow another `User-Agent` entry.

If your provider requires a device ID, select **Enable X-HWID** under **Request Settings → Custom request headers**. The button generates a fixed ID for this airport. You can also enter an ID authorized by your provider in the resulting header. Save the airport and use **Pull now** to verify the setup. Manual pulls, scheduled updates, and enabled usage checks reuse the same ID. The first registration may use a device slot with your provider. Delete the `X-HWID` row and save to stop sending the ID.

### Set a default check dialer

In the airport editor’s advanced settings, select **Default check dialer**. Existing and newly imported nodes from that airport can inherit this setting. Edit an individual node to choose another dialer or select **Use no node dialer**. Clearing the airport setting removes the inherited dialer for the next run.

The default covers latency and download checks, along with IP and unlock checks enabled for the run. **Use proxy download** controls upstream fetching. [Chain rules and node subscription defaults](chain-proxy.md#node-dialers-and-subscription-export) control the user subscription. A missing configured dialer causes the check to report an error.

### Configure scheduled updates

Two scheduled update methods are supported:

| Method | Description |
|:---|:---|
| **Interval update** | Set a fixed interval, such as every 6 hours |
| **Cron expression** | Flexible Cron expression, such as `0 */6 * * *` |

### Traffic monitoring

The system automatically parses `Subscription-Userinfo` from subscription response headers and extracts:

- `upload`: used upload traffic
- `download`: used download traffic
- `total`: total traffic quota
- `expire`: expiration timestamp

---

## Telegram Bot Integration

Telegram Bot can:

- Query remaining traffic for each airport
- View expiration time
- Trigger subscription updates remotely

See [Telegram Bot documentation](telegram-bot.md).
