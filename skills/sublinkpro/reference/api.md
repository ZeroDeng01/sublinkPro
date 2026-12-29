# SublinkPro API Reference

Complete, verified endpoint catalog for the SublinkPro REST API. Base URL: `http://<host>:8000` (default port).

Every command below was cross-checked against the backend handlers (`api/*.go`, `routers/*.go`) **and** the live frontend calls (`webs/src/api/*.js`), which are the authoritative source for paths, methods, content types, and exact field names.

All routes under `/api/v1/...` require authentication via the `X-API-Key` header. The subscription-consume path `/c/` uses a share token instead (see Shares).

---

## How to Call (curl)

The primary, dependency-free way to call the API is **curl**, which ships on virtually every macOS, Windows 10+, and Linux system. (A Python convenience wrapper also exists — see "Optional helper script" below — but it is not required.)

Set these once per session:

```bash
export SUBLINK_BASE_URL=http://localhost:8000   # your instance address
export SUBLINK_API_KEY=prefix_xxx_yyy           # your API key
```

Four call patterns cover every endpoint:

```bash
# 1. GET (query params go in the URL)
curl -s -H "X-API-Key: $SUBLINK_API_KEY" \
  "$SUBLINK_BASE_URL/api/v1/nodes/get?page=1&pageSize=50"

# 2. POST form-encoded  (endpoints marked "form" below)
curl -s -H "X-API-Key: $SUBLINK_API_KEY" \
  --data-urlencode 'link=vless://...' \
  --data-urlencode 'group=US' \
  "$SUBLINK_BASE_URL/api/v1/nodes/add"

# 3. POST/PUT JSON  (endpoints marked "JSON" below)
curl -s -H "X-API-Key: $SUBLINK_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"name":"MyAirport","url":"https://...","cronExpr":"0 */6 * * *","enabled":true}' \
  "$SUBLINK_BASE_URL/api/v1/airports"

# 4. DELETE (often a query param)
curl -s -X DELETE -H "X-API-Key: $SUBLINK_API_KEY" \
  "$SUBLINK_BASE_URL/api/v1/nodes/delete?id=123"
```

**Critical — judge success by the body's `code`, not the HTTP status.** A failure commonly comes back as **HTTP 200 with `code:500`** in the body. Always parse the JSON and check `.code` (200 = success; 400/403/404/500 = failure, read `.msg`). For example: `... | python3 -c 'import sys,json;d=json.load(sys.stdin);sys.exit(0 if d.get("code")==200 else 1)'`, or just read the `code` field directly from the response.

For non-envelope responses (subscription output at `/c/`, public rule files at `/ruleset/:name`, SSE streams) there is no `{code,msg,data}` wrapper — read the raw body as-is.

Before calling, make sure `$SUBLINK_BASE_URL` and `$SUBLINK_API_KEY` are set; if not, guide the user to set them (see SKILL.md "Error Handling Playbook") rather than sending a broken request.

### Optional helper script

If Python 3 is available, `scripts/sublink.py` wraps the four patterns above (auth header, form-vs-JSON routing, and the `code` check with a non-zero exit on failure):

```bash
python scripts/sublink.py GET  /api/v1/nodes/get --query page=1
python scripts/sublink.py POST /api/v1/nodes/add --form link='vless://...' --form group='US'
python scripts/sublink.py POST /api/v1/airports --json name='MyAirport' --json enabled=true
```

It is a convenience only — everything it does can be done with curl. Use whichever is available.

---

## Response Envelope

Most JSON endpoints use this response envelope:
```json
{
  "code": 200,
  "msg": "Success",
  "data": null
}
```
Check `code` in the body for the business result. A failure can have HTTP status 200 and a body with `code: 500`. `data` carries the endpoint-specific payload when present. Some responses include `i18nKey` and `i18nParams` for translation.

## Content-Type Trap (read this — it's the #1 cause of "参数错误" failures)

Endpoints are NOT consistent. Sending the wrong body shape produces `参数错误` / validation errors. The rule, verified per-endpoint below:

- **Form-encoded** (`--form`): auth login, node add/update, subscription add/update, template add/update/delete. These read `c.PostForm(...)`.
- **JSON** (`--json`): access keys, **node batch operations**, **subscription preview**, subscription sort/batch-sort, chain rules, airports, tags, scripts, hosts, geoip, group-sort, node-check, settings, AI template endpoints. These use `c.ShouldBindJSON(...)`.
- **Query string** (`--query`): all GET lists/filters, plus several deletes and a few POSTs that take their args in the query (`copy`, `refresh`, `trigger`).

When a call fails with a parameter error, the most likely cause is form-vs-JSON mismatch or a wrong field name — re-check against the exact entry below before retrying.

Field-name casing is inconsistent across modules (e.g. node filters are lowerCamel query params, but subscription form fields and the preview JSON body are UpperCamel). Use the exact casing shown.

---

## Authentication & Access Keys

### Login (JWT) — usually not needed; prefer X-API-Key
**POST** `/api/v1/auth/login` — **form-encoded**
- Fields: `username`, `password`, `captchaKey`, `captchaCode`, `rememberMe`, optional `turnstileToken`
- Returns a JWT or an MFA challenge. The lifetime of newly issued login JWTs follows `SUBLINK_EXPIRE_DAYS` (14 days by default). Captcha is on by default, which is why headless login is impractical — use an API key instead.

### Get Captcha
**GET** `/api/v1/auth/captcha`

### Passkey Sign-in (WebAuthn)
- **GET** `/api/v1/auth/passkey/status` — returns whether any passkeys are registered (`{enabled: bool}`)
- **POST** `/api/v1/auth/passkey/login/begin` — **JSON** (`{"username": ""}` optional); returns `{challengeId, options}`
- **POST** `/api/v1/auth/passkey/login/finish` — **JSON** (`{"challengeId": "...", "credential": {...}}`); requires user verification (UV) and returns a Passkey-bound JWT whose lifetime follows `SUBLINK_EXPIRE_DAYS` (14 days by default)

### Create API Key
**POST** `/api/v1/accesskey/add` — **JSON** (demo-restricted)
```json
{
  "username": "admin",
  "description": "AI skill"
}
```
`username` must be an existing user. `description` and `expiredAt` are optional. Use a future RFC3339 timestamp if you set `expiredAt`. The response data contains `accessKey`, which is shown only once.

### List API Keys
**GET** `/api/v1/accesskey/get/{userId}` (query: `?page=1&pageSize=20`)

### Delete API Key
**DELETE** `/api/v1/accesskey/delete/{accessKeyId}` (demo-restricted)

---

## Users

Base: `/api/v1/users`

- **GET** `/users/me` — current user info
- **POST** `/users/update` — **form** `username`, `password` (updates login credentials)
- **POST** `/users/change-password` — **JSON** (change password with old-password check)
- **POST** `/users/update-profile` — **JSON** (username / nickname)
- **GET** `/users/mfa` — TOTP and Passkey status (includes `passkeyCount`)
- **POST** `/users/mfa/totp/begin` — **JSON**
- **POST** `/users/mfa/totp/confirm` — **JSON**
- **POST** `/users/mfa/totp/disable` — **JSON**
- **POST** `/users/mfa/recovery-codes/regenerate` — **JSON**
- **GET** `/users/mfa/passkeys` — list current user's passkeys
- **POST** `/users/mfa/passkeys/register/begin` — **JSON** (`password`, optional `code` when TOTP enabled; demo-restricted)
- **POST** `/users/mfa/passkeys/register/finish` — **JSON** (`challengeId`, optional `name`, `credential`; demo-restricted)
- **PATCH** `/users/mfa/passkeys/{id}` — **JSON** (`{"name": "..."}`; demo-restricted)
- **DELETE** `/users/mfa/passkeys/{id}` — **JSON** (`password`, optional `code` when TOTP enabled; immediately revokes sessions signed in with that passkey; demo-restricted)

---

## Nodes

Base: `/api/v1/nodes`

Demo mode restricts node mutations, IP detail lookups, and clearing the IP cache.

### Add Node
**POST** `/nodes/add` — **form**
- **Required:** `link` (proxy URI, WireGuard config text, or Clash YAML containing `proxies:`)
- Optional: `name`, `nameMode` (`link` = use upstream name, `remark` = use custom `name`; `custom` is accepted as an alias of `remark`), `dialerProxyName`, `dialerProxyMode`, `dialerProxyNodeId`, `group`
- Mieru accepts standard `mieru://` and simple `mierus://` share links. One share link adds one node. Clash/mihomo subscription export skips nodes whose bindings cannot be expressed as one server, one transport and one port or contiguous port range. Clash/mihomo YAML imports generate simple links.
- Sudoku v1 accepts official `sudoku://` short links and Clash/mihomo YAML `type: sudoku` entries. The protocol filter value is `sudoku`. `/c?client=clash` and `/c?client=mihomo` export `padding-rate` for Mihomo v1.19.36 and the legacy `padding-min` and `padding-max` for earlier cores. An explicit rate, including zero, takes precedence on v1.19.36. The native v2ray and Surge outputs skip these nodes.
- MASQUE accepts compatible `masque://` links and Mihomo YAML `type: masque` entries. The protocol filter value is `masque`. Use `client=clash` or `client=mihomo` for YAML and `client=uri` for node links. These outputs carry the client private key. The native v2ray and Surge outputs skip MASQUE.
- NaiveProxy accepts `naive+https://` and `naive+quic://` links and Mihomo YAML `type: naive` entries. The protocol filter value is `naive`.

### Update Node
**POST** `/nodes/update` — **form**
- Located by `oldlink` (and/or `oldname`), NOT by id.
- Fields: `oldname`, `oldlink`, `link` (required, the new/confirmed link), `name`, `nameMode`, `dialerProxyName`, `dialerProxyMode`, `dialerProxyNodeId`, `group`, `tags`

The dialer mode may be `shared` for checks and the subscription default, `test_only` for checks only, `group` for a subscription policy group, `inherit` for the airport check default, or `off` to clear the node’s default and skip inheritance. Use `dialerProxyNodeId` for a saved node, such as `dialerProxyMode=test_only` and `dialerProxyNodeId=17`. Use `dialerProxyName` for a policy-group name or legacy name. Omit the dialer fields to retain the existing setup. Database upgrade assigns `shared` to nodes with a saved dialer name and `inherit` to nodes without a dialer. New nodes without a dialer use `inherit`. A valid subscription chain rule takes priority over the node default. With `test_only` and no rule, Clash/Mihomo output omits the target node’s `dialer-proxy`.

### Delete Node
**DELETE** `/nodes/delete` (query: `?id=123`)

### Batch Delete
**DELETE** `/nodes/batch-delete` — **JSON** `{"ids": [1,2,3]}`

### Batch Update Group / Dialer-Proxy / Source / Country (all JSON)
- **POST** `/nodes/batch-update-group` — `{"ids":[...], "group":"US"}`
- **POST** `/nodes/batch-update-dialer-proxy` — `{"ids":[1,2], "dialerProxyMode":"test_only", "dialerProxyNodeId":17}`. Omit the mode to keep each node’s existing usage when changing its dialer.
- **POST** `/nodes/batch-update-source` — `{"ids":[...], "source":"..."}`
- **POST** `/nodes/batch-update-country` — `{"ids":[...], "country":"US"}` manually assigns the same country code to selected nodes. Empty `country` clears the country marker.
- **POST** `/nodes/batch-fill-country` — **JSON** `{"airportId":123, "onlyEmpty":true}` fills node countries from enabled country rules by matching each node name. `airportId` is optional; when omitted, it scans all nodes. This is rule-based filling of empty/missing country values, not landing-IP detection. Use `/nodes/batch-update-country` when you already know the exact country code to set.

### List / Get Nodes
**GET** `/nodes/get` — query filters (all lowerCamel): `search`, `group`, `source`, `protocol`, `maxDelay`, `minSpeed`, `sortBy`, `sortOrder`, `page`, `pageSize`, array filters `countries[]`, `tags[]`. Returns `{items, total, page, pageSize, totalPages}` when paginated.

### Node Selector (compact picker list)
**GET** `/nodes/selector` — same query filters as `/nodes/get`; returns `{items:[{ID, Name, Group, Source, LinkCountry, ...}], total, ...}`. Use this to present nodes as a numbered pick list.

### Node Selector by IDs
**GET** `/nodes/selector/by-ids` (query: `?ids=1,2,3`)

### Get Node IDs (for "select all matching")
**GET** `/nodes/ids` — same filters as `/nodes/get`; returns the matching id array.

### Discovery lists (for building choices)
- **GET** `/nodes/groups` — all group names
- **GET** `/nodes/sources` — all sources
- **GET** `/nodes/countries` — all country codes present
- **GET** `/nodes/protocols` — all protocols in use
- **GET** `/nodes/group-stats` — per-group counts

### Other
- **GET** `/nodes/ip-info` (query: `?ip=1.2.3.4`)
- **GET** `/nodes/ip-cache/stats`
- **DELETE** `/nodes/ip-cache`
- **GET** `/nodes/protocol-ui-meta` returns registered protocol metadata with `name`, `label`, `color`, `icon`, `fields`, and `aliases` when the protocol defines additional link prefixes.
- **GET** `/nodes/parse-link` (query: `?link=vless://...`)
- **GET** `/nodes/raw-info` (query: `?id=123`)
- **POST** `/nodes/update-raw` — **JSON** `{"nodeId":123, "fields":{...}}` (demo-restricted)

### VLESS REALITY optional capability

VLESS and Trojan URL parameters `spx` and `pqv` map to raw fields `Query.SpiderX` and `Query.Mldsa65Verify`. Both support string updates; an empty string clears the parameter. Parsing, editing, URL export and Clash YAML import/export preserve them as `reality-opts.spider-x` and `reality-opts.mldsa65-verify` for REALITY nodes. Xray consumers use `client=v2ray` (no separate `xray` client type). Configuration preservation does not imply core support; existing internal probe behavior is unchanged. Surge skips VLESS REALITY with nonempty `pqv` and all Trojan REALITY, and omits crawler-only `spx`. See [REALITY compatibility](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/subscription-share.md#vless-reality-compatibility).

Subscription conversion preserves `reality-opts.support-x25519mlkem768` via the VLESS and Trojan URL parameter `support-x25519mlkem768`. Values `true` and `false` remain distinct from omission. Node raw fields expose `Query.SupportX25519MLKEM768`; updates accept booleans or strings `"true"` / `"false"`, and `""` or `null` clears the override. Plain TLS output does not gain REALITY options from this parameter.


---

## Subscriptions

Base: `/api/v1/subcription` (note the spelling — missing the second "s").

Demo mode restricts subscription and chain-rule mutations. Node and chain previews are available.

### Add Subscription
**POST** `/subcription/add` — **form**
- **Required:** `name` AND at least one of `nodeIds` (comma-separated node IDs), `groups` (comma-separated group names), or `airports` (comma-separated airport IDs).
- Output template: `config` = a template **filename** (the `file` value from `GET /template/get`, e.g. `clash.yaml`); empty = raw node list.
- Other optional form fields (UpperCamel unless noted): `airports` (comma-separated airport IDs), `scripts` (comma-separated script IDs), `IPWhitelist`, `IPBlacklist`, `DelayTime`, `MinSpeed`, `CountryWhitelist`, `CountryBlacklist`, `NodeNameRule`, `NodeNamePreprocess`, `NodeNameWhitelist`, `NodeNameBlacklist`, `TagWhitelist`, `TagBlacklist`, `ProtocolWhitelist`, `ProtocolBlacklist`, `DeduplicationRule`, `RefreshUsageOnRequest`, `UpdateInterval`, `MaxFraudScore`, `OnlyResidential`, `OnlyNative`, `ResidentialType`, `IPType`, `QualityStatus`, `UnlockProvider`, `UnlockStatus`, `UnlockKeyword`, `UnlockRules`, `UnlockRuleMode`.
- Name must be unique (duplicate → `订阅名称不能重复`).

### Update Subscription
**POST** `/subcription/update` — **form**, located by `oldname` (current name). Same field set as add, plus `oldname`.

### Get Subscriptions
**GET** `/subcription/get` (query: `?page=1&pageSize=20`). Paginated → `{items, total, ...}`; without paging → array. Each subscription includes ordered `Nodes`, `Groups`, `Airports`, and `Scripts` relation arrays when present.
Supported clients can pass `includeLogs=false` to skip reading `SubLogs`. Demo mode omits access logs from the list.

### Get Subscription Access Logs
**GET** `/subcription/:id/access-logs` — returns the selected subscription's access log records, including client IP, region, visit count, and last visit. Requires authentication and is restricted in demo mode.

Both this endpoint and `GET /shares/logs?shareId=123` return a legacy array when called without paging. Pass `page=1&pageSize=20` to receive `{items, total, filteredTotal}` inside `data`. `pageSize` accepts 1–100 and defaults to 20. The optional `keyword` filters IP and region across all records. `sortBy` accepts `ip`, `region`, `count`, and `date`, and `sortOrder` accepts `asc` and `desc`. The default sort is newest first.

### Delete Subscription
**DELETE** `/subcription/delete` (query: `?id=123`)

### Copy Subscription
**POST** `/subcription/copy` (query: `?id=123`)

### Sort Nodes
**POST** `/subcription/sort` — **JSON** `{"ID":123, "NodeSort":[{"ID":1,"Name":"...","Sort":0,"IsGroup":false,"IsAirport":false}, ...]}`. Airport sort items use the airport ID and `"IsAirport":true`; group sort items use `Name` and `"IsGroup":true`.

### Batch Sort
**POST** `/subcription/batch-sort` — **JSON** `{"ID":123, "sortBy":"delay", "sortOrder":"asc"}` (`sortBy`: source|name|protocol|delay|speed|country)

### Preview Nodes (which nodes survive the filters)
**POST** `/subcription/preview` accepts JSON with UpperCamel field names. To preview a saved subscription, send `{"SubscriptionID":123}`. To preview an unsaved form, omit `SubscriptionID` and send the form fields.

Each entry in `data.Nodes` includes the node fields and the rendered `PreviewName` and `PreviewLink`, along with `OriginalName` and `CountryFlag`.
```json
{
  "NodeIDs": [1,2,3], "NodeSorts": [0,1,2],
  "Groups": ["US"], "GroupSorts": [0],
  "AirportIDs": [10], "AirportSorts": [2],
  "Scripts": [1],
  "DelayTime": 300, "MinSpeed": 5,
  "CountryWhitelist": "", "CountryBlacklist": "",
  "TagWhitelist": "", "TagBlacklist": "",
  "ProtocolWhitelist": "", "ProtocolBlacklist": "",
  "NodeNameWhitelist": "", "NodeNameBlacklist": "",
  "MaxFraudScore": 0, "OnlyResidential": false, "OnlyNative": false,
  "ResidentialType": "", "IPType": "", "QualityStatus": "",
  "UnlockProvider": "", "UnlockStatus": "", "UnlockKeyword": "",
  "UnlockRules": "", "UnlockRuleMode": ""
}
```

### Metadata helpers
- **GET** `/subcription/protocol-meta`
- **GET** `/subcription/node-fields-meta`

### NodeNameRule variables
`NodeNameRule` is evaluated when subscription output names are rendered. Country-related variables are based on the node's stored country code:

- `$LinkCountry` — country code, such as `HK` or `US`; empty values render as `未知`.
- `$LinkCountryName` — country name looked up from Country Rules by `$LinkCountry`; falls back to the code when no matching country-rule name exists.
- `$Flag` — flag emoji generated from the country code.
- `$DuplicateIndex` — empty for the first duplicate-name occurrence, then `1`, `2`, `3`, and so on.

Other supported variables include `$Name`, `$LinkName`, `$Group`, `$Source`, `$Protocol`, `$Index`, `$Tags`, `$TagGroup(name)`, speed/delay variables, IP quality variables, and unlock variables such as `$Unlock` and `$Unlock(netflix)`.

Use `$ServiceMarks(...)` for short labels based on a service's saved unlock status. Put a JSON object inside the parentheses. `services` lists entries with `provider`, `label`, and one or more `acceptedStatuses`. Set `region: true` on a service to append its saved region. The block accepts optional `prefix`, `suffix`, and `separator` strings. The default separator is ` · `, and the whole block disappears when no service matches.

```text
$Name$ServiceMarks({"prefix":" · ","services":[{"provider":"youtube_premium","label":"YT","acceptedStatuses":["available"]},{"provider":"openai","label":"GPT","acceptedStatuses":["available","partial"]}]})
```

Pass this rule as `NodeNameRule` in the existing subscription add, update, or preview request. Invalid mark blocks return an application code of `400` with `i18nKey` and `i18nParams` identifying the block. Use `GET /node-check/meta` to discover provider and status keys.

### Chain Proxy Rules (all under a subscription id; bodies are JSON)
- **GET** `/subcription/{id}/chain-rules` — list
- **POST** `/subcription/{id}/chain-rules` — **JSON** create
- **PUT** `/subcription/{id}/chain-rules/sort` — **JSON** `{"ruleIds":[...]}` (must be defined before the `:ruleId` route)
- **PUT** `/subcription/{id}/chain-rules/{ruleId}` — **JSON** update
- **DELETE** `/subcription/{id}/chain-rules/{ruleId}`
- **PUT** `/subcription/{id}/chain-rules/{ruleId}/toggle`
- **GET** `/subcription/{id}/chain-options`
- **GET** `/subcription/{id}/chain-rules/preview` — full chain graph and node matches in the existing `none` script context. Pass `?view=export-dialers` for the Clash/Mihomo node and chain settings before protocol link parsing and `subMod` scripts, including `exportDialer` and `exportSource` (`rule`, `node`, or `none`). In either view, `entryProxy` is the first hop.

`/c?client=clash`, `/c?client=mihomo`, and `/c?client=stash` return HTTP `502` and a diagnostic when the dependency graph cannot be rendered safely. Depending on the group definition, this can report a cycle path, an unavailable reference, or a missing configured fallback. Automatic member lists exclude candidates that would close a cycle.

---

## Shares

Base: `/api/v1/shares`

All management endpoints under this base path are demo-restricted, including token and access-log reads.

### Get Shares (for a subscription)
**GET** `/shares/get` (query: `?subId=123`) — `subId` is **required**. Optional paginated filters: `page`, `pageSize`, `keyword`, `ipFilter`, `sortBy`, `sortOrder`. `sortBy` accepts `access_count` or natural numeric-aware `name`; `sortOrder` accepts `asc` or `desc`.

### Add Share
**POST** `/shares/add` — **JSON**
```json
{
  "subscription_id": 123,
  "name": "Public Link",
  "expire_type": 0
}
```

`subscription_id` is required. `name` and `token` are optional. The server generates a token when it is omitted or empty. An `expire_type` of `0` means no expiry. Use `1` with `expire_days` for a relative expiry, or `2` with an RFC3339 `expire_at` value for a fixed expiry.

### Update Share
**POST** `/shares/update` — **JSON** (same fields as add + `id` + `enabled`)

### Delete Share
**DELETE** `/shares/delete` (query: `?id=123`)

### Refresh Share Token
**POST** `/shares/refresh` (query: `?id=123`)

### Get Share Logs
**GET** `/shares/logs` (query: `?shareId=123`)

### Consume Subscription (the actual output a client fetches)
**GET** `/c/` (query: `?token=<shareToken>&client=<idx>`)
- Use `--raw` to read the subscription body directly.
- `client=v2ray` includes compatible HTTPS and QUIC NaiveProxy links with `security=tls` for v2rayN and a Naive-capable sing-box core. Plain HTTP, custom CA, enabled ECH, and extra CONNECT headers use `client=clash` or `client=mihomo` with Mihomo v1.19.36 or later. Surge skips NaiveProxy.
- `client=uri` returns the built-in `text/plain; charset=utf-8` output, one stored node URI per line, with subscription filtering, ordering and renaming applied. Existing `v2ray-uri` and `v2rayuri` aliases also select this format. Import compatibility depends on the client's support for the individual URI schemes.
- `client=clash` and `client=mihomo` preserve configured VLESS XHTTP padding, uplink, session, sequence, connection reuse, and download settings in `xhttp-opts`.
- `client=surge` includes VLESS (Surge iOS 6.0.0+ / Mac 6.12.0+): TCP/RAW, WS/HTTPUpgrade, TLS/REALITY, Vision, gRPC and XHTTP. Unsupported combinations, ECH and XHTTP `downloadSettings` are skipped. See [subscription compatibility](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/subscription-share.md#vless-in-surge).
- `token` is the **share token** (from `/shares/get` or `/shares/add`), NOT the API key.
- Client type auto-detected from User-Agent, or force with `client`.

---

## Templates

Base: `/api/v1/template`

Demo mode restricts reading template contents, creating, updating, and deleting template files, converting rules, and using AI edit sessions.

### Get Templates
**GET** `/template/get` (query: `?page=1&pageSize=20`) — returns each template's `file`, `text`, `category` (clash|surge), `ruleSource`, etc. The `file` value is what a subscription's `config` field references.

For add and update, send JSON to preserve the line endings in `text`. In JSON, `useProxy` and `enableIncludeAll` are booleans, not strings. Existing form requests are also accepted.

### Add Template
**POST** `/template/add` — **JSON**: `filename`, `text`, `category`, `ruleSource`, `useProxy` (`true`/`false`), `proxyLink`, `enableIncludeAll` (`true`/`false`)

### Update Template
**POST** `/template/update` — **JSON**: `filename`, `oldname`, `text`, `category`, `ruleSource`, `useProxy`, `proxyLink`, `enableIncludeAll`

### Delete Template
**POST** `/template/delete` — **form**: `filename`

### Template Usage
**GET** `/template/usage` (query: `?filename=...`)

### ACL4SSR Presets
**GET** `/template/presets`

### Convert Rules
**POST** `/template/convert` — **JSON** (demo-restricted)

### AI Template Editing (edit sessions, all JSON; require the server's AI assistant to be configured in the web UI)

The current Template AI contract is an edit-session preview flow. The model must return structured operations, not a full replacement template. The server applies those operations to the current template, validates the candidate preview, then the client can accept the preview into the editor. Accepting does **not** save the template. Save through `/template/update` after the candidate is copied into the editor.

Short-lived session limits:

- Session TTL: `15m`
- Cleanup interval: `5m`
- Max active sessions per authenticated user: `10`
- Sessions are in memory only and are not persistent edit history

#### Start Edit Session Stream

**POST** `/api/v1/template/ai/edit-sessions/stream`, **SSE** (use `--raw`)

Request body:

```json
{
  "filename": "clash.yaml",
  "category": "clash",
  "currentText": "mixed-port: 7890\n...",
  "userPrompt": "Add a Hong Kong auto select policy group",
  "ruleSource": "",
  "useProxy": false,
  "proxyLink": "",
  "enableIncludeAll": false
}
```

SSE event names:

- `template.edit.session.created`
- `template.edit.model.delta`
- `template.edit.operations.ready`
- `template.edit.preview.validating`
- `template.edit.preview.ready`
- `template.edit.warning`
- `template.edit.error`
- `template.edit.completed`

Final preview payload fields include:

```json
{
  "sessionId": "unguessable-id",
  "status": "preview_ready",
  "baseHash": "sha256-or-revision-hash",
  "candidateHash": "sha256-or-revision-hash",
  "candidateText": "mixed-port: 7890\n...",
  "operations": [
    {
      "op": "insert",
      "anchor": "proxy-groups:\n",
      "position": "after",
      "newString": "  - name: HK Auto\n",
      "description": "Add Hong Kong auto group"
    }
  ],
  "validation": {
    "errors": [],
    "warnings": [],
    "detectedType": "clash",
    "protectedTokensFound": []
  },
  "warningFingerprint": "",
  "expiresAt": "2026-06-24T12:15:00Z"
}
```

`candidateText` here is the server-materialized preview after operations were applied and validated. It is not AI model output.

#### Get Edit Session

**GET** `/api/v1/template/ai/edit-sessions/:sessionId`

Returns the current session preview state, including `sessionId`, `status`, `filename`, `category`, `baseHash`, `candidateText` when available, `operations`, `validation`, `warningFingerprint`, `createdAt`, `expiresAt`, and `lastError`.

#### Accept Edit Session

**POST** `/api/v1/template/ai/edit-sessions/:sessionId/accept`, **JSON**

Request body:

```json
{
  "currentText": "mixed-port: 7890\n..."
}
```

`currentText` is optional, but clients should send the editor's current text when accepting a preview, especially after a previous accepted preview has not been saved yet. It is used only as editor base proof: when its revision hash matches the session `baseHash`, accept can proceed even if the template file on disk still contains an earlier saved version. It is not the candidate, is never persisted, and does not replace the server-built `candidateText` returned by accept.

If `currentText` is absent or doesn't match the session base, the server falls back to the saved template file freshness check. If the saved file changed since the session was created, accept fails with `AI_EDIT_STALE_BASE`. Validation errors still block acceptance. Validation warnings remain in the session payload as review metadata, but clients don't send warning-related request fields when accepting.

Response data:

```json
{
  "sessionId": "unguessable-id",
  "candidateText": "mixed-port: 7890\n...",
  "candidateHash": "sha256-or-revision-hash",
  "validation": {
    "errors": [],
    "warnings": []
  }
}
```

Accept verifies the owner, session expiry, `preview_ready` status, base hash freshness through either matching `currentText` or saved file content, and that validation has no errors. It returns the candidate text for the editor. It does not persist the template.

#### Discard Edit Session

**POST** `/api/v1/template/ai/edit-sessions/:sessionId/discard`

Marks the session discarded. It does not change the template or editor content.

#### Operation Schema

AI output must be an operation array. Supported v1 operations are exact-match only. `match` is optional and defaults to `unique` when omitted:

```json
[
  {
    "op": "replace",
    "oldString": "old exact text",
    "newString": "new text",
    "match": "unique",
    "description": "optional human summary"
  },
  {
    "op": "insert",
    "anchor": "exact anchor text",
    "position": "before",
    "newString": "inserted text",
    "description": "optional human summary"
  },
  {
    "op": "delete",
    "oldString": "exact text to remove",
    "match": "all",
    "description": "optional human summary"
  }
]
```

Rules:

- `replace` requires non-empty `oldString`, allows any `newString`, allows optional `match` of `unique` or `all` (empty is treated as the default unique mode), and forbids `anchor` and `position`.
- `insert` requires non-empty `anchor`, non-empty `newString`, and `position` of `before` or `after`, and forbids `oldString` and any explicit non-empty `match`. Anchors must stay exact and unique.
- `delete` requires non-empty `oldString`, allows optional `match` of `unique` or `all` (empty is treated as the default unique mode), and forbids `newString`, `anchor`, and `position`.
- In default `unique` mode, every target or anchor must match exactly once after line endings are normalized for matching.
- In explicit `all` mode, `replace` and `delete` apply to every exact occurrence of `oldString`; zero occurrences still fail with `PATCH_NO_MATCH`.
- `all` mode is intended only when the user clearly asks for all/every/全部/所有 exact occurrences. It does not enable fuzzy, regex, YAML-path, AST, or line-number matching.
- Operation application is atomic. If one operation fails, no preview is ready.

#### Error Codes

Common edit-session error codes:

- `AI_EDIT_INVALID_OPERATION`: operation type or fields are invalid
- `AI_EDIT_EMPTY_OPERATIONS`: model returned no operations
- `AI_EDIT_MALFORMED_OUTPUT`: model output was not valid contract JSON
- `AI_EDIT_LEGACY_OUTPUT`: model tried to return legacy full-template output
- `AI_EDIT_SESSION_LIMIT`: user has too many active sessions
- `AI_EDIT_SESSION_NOT_FOUND`: session id doesn't exist
- `AI_EDIT_SESSION_EXPIRED`: session expired, generate a new preview
- `AI_EDIT_STALE_BASE`: template base changed since the session was created, or the supplied `currentText` doesn't prove the editor still matches the session base while the saved file has also changed
- `AI_EDIT_VALIDATION_FAILED`: validation errors block acceptance
- `PATCH_NO_MATCH`: operation target or anchor was not found
- `PATCH_AMBIGUOUS_MATCH`: operation target or anchor matched more than once in default `unique` mode
- `PATCH_EMPTY_TARGET`: operation target was empty
- `PATCH_NOOP`: operation would not change content
- `PATCH_INVALID_INSERT_POSITION`: insert position was not `before` or `after`
- `PATCH_INVALID_MATCH_MODE`: operation used an unsupported `match` value or requested `match: "all"` for an insert at patch-application time

#### Breaking Change From Legacy Full-Template Generation

The old full-template AI endpoints are removed or return `AI_EDIT_LEGACY_REMOVED`:

- `POST /api/v1/template/ai/generate`
- `POST /api/v1/template/ai/generate-stream`
- `POST /api/v1/template/ai/validate`
- `POST /api/v1/template/ai/apply`

There is no supported fallback that accepts AI-generated full-template `candidateText` as the source of truth. Clients should use `/api/v1/template/ai/edit-sessions/*` and save accepted text through the normal template save flow.

> If `/api/v1/template/ai/edit-sessions/stream` returns an upstream or credential error, the server's AI assistant isn't configured, or its provider failed. The `/api/v1/settings/ai-assistant*` config endpoints reject API-key auth (login-session only), so this must be set up in the web UI.

---

## Rule Providers

Manage rule files in the dashboard; clients download their content without API credentials.

| Method | Path | Input / result |
|---|---|---|
| GET | `/api/v1/rule-providers/list` | `data`: provider records without `content` |
| GET | `/api/v1/rule-providers/:id` | `data`: one provider, including `content` |
| POST | `/api/v1/rule-providers/add` | JSON provider fields |
| POST | `/api/v1/rule-providers/update` | JSON provider fields plus `id` |
| DELETE | `/api/v1/rule-providers/delete?id=123` | Delete a provider and stop publishing its file |
| POST | `/api/v1/rule-providers/:id/refresh` | Fetch one remote provider |
| POST | `/api/v1/rule-providers/refresh-all` | Fetch all remote providers; manual records are skipped |
| GET | `/api/v1/rule-providers/proxy` | `data`: `{server,presets}` for the global GitHub fetch mode |
| PUT | `/api/v1/rule-providers/proxy` | JSON `{server}`; `data`: saved `{server,presets}` |
| POST | `/api/v1/rule-providers/proxy/test` | Test built-in servers against a fixed public file; `data.results`: `{server,ok,ms,error?}` |
| GET / HEAD | `/ruleset/:name` | Public file content / headers; no API key, JWT or share token |

Provider input fields: `name`, `display_name`, `source` (`manual` or `remote`), `remote_url`, `refresh_minutes`, `content_kind` (`text` or `binary`), `content`. New records default to `text`; JSON updates that omit `content_kind` retain the existing kind; multipart file uploads must explicitly set it to `binary`. For remote records, the refresh interval is at least 5 minutes. For manual records, the remote URL and interval are cleared.

Provider metadata includes `id`, `size` (bytes), `content_available`, `last_fetch_at`, `last_fetch_error`, `created_at` and `updated_at`. The server generates creation and update timestamps. Listing records omits file content. A remote save immediately attempts a fetch; a failed fetch retains the record and any previous content and records the error. Check `last_fetch_error` instead of treating a successful save as a successful fetch.

Bulk-refresh `data` contains `total`, `succeeded`, `failed` and `results`. Each result has `id`, `name`, `success` and an optional `error` on failure; one failure does not prevent the remaining remote providers from being updated. Failed updates keep the last content available for public downloads. Canceling the batch stops pending work; caller cancellation does not advance provider retry times. A bulk response with `code:200` reports that the batch completed; inspect `failed` and `results` to determine whether every fetch succeeded.

All management endpoints require authentication and are restricted by demo mode. Public file URLs are independent of `SUBLINK_WEB_BASE_PATH`. Content is public: do not publish credentials or subscription tokens in rule files.

Filenames use `[A-Za-z0-9][A-Za-z0-9._-]{0,63}` and must be unique. Text must be UTF-8; text and binary content are each limited to 4 MiB. Binary uploads and downloads preserve raw bytes; binary bodies are never included in JSON responses. Manual empty text files are valid and return HTTP 200. Binary files must not be empty. Empty remote responses fail the fetch. If `content_available` is false, public downloads return HTTP 503; an unknown name returns HTTP 404. Available files support HEAD and `Last-Modified` / `If-Modified-Since` conditional requests.

Fetching uses validated HTTP(S) connections, with destination checks on redirects too. Loopback, private-network and cloud-metadata destinations are rejected. URLs containing username/password credentials are rejected. The scheduler checks due records every minute, using the last update attempt for interval timing.

The global GitHub fetch setting uses `server:""` for direct fetching (default), `server:"auto"` for the first successful built-in accelerator, or one exact URL from `presets` for a fixed accelerator. Other values are rejected; custom proxy servers are not accepted. A fixed server failure is reported without a direct fallback. Settings persist in the database. Only recognized GitHub repository file links are rewritten; ordinary sources and existing CDN URLs are unchanged. All save/refresh/bulk/scheduled paths share this setting and retain the original `remote_url`. Proxy errors and HTML error pages do not replace existing content. Accelerators are third parties; do not use private token-bearing URLs.

Availability testing uses a fixed public file, not a caller-supplied destination. The results indicate only that test's success and elapsed milliseconds. As with the other management endpoints, saving and testing require authentication and are demo-restricted.

```bash
curl -s -H "X-API-Key: $SUBLINK_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"name":"office.yaml","display_name":"Office","source":"manual","content":"payload:\n  - DOMAIN,example.org\n"}' \
  "$SUBLINK_BASE_URL/api/v1/rule-providers/add"

curl -s -X POST -H "X-API-Key: $SUBLINK_API_KEY" \
  "$SUBLINK_BASE_URL/api/v1/rule-providers/refresh-all"
```

### Binary files / MRS

The existing add/update endpoints also accept `multipart/form-data`: `metadata` is the JSON provider object and `file` is the raw binary upload. Use `source:"manual"` and `content_kind:"binary"`. A new manual binary provider requires a non-empty file; updating an existing binary provider without a file retains its cached body. JSON metadata updates remain supported. A manual change from text to binary requires a file. Remote binary providers use the same JSON configuration as remote text providers, with `content_kind:"binary"`.

Changing a remote provider's content kind fetches the new file before saving; failure leaves the previous configuration and body unchanged. Downloading a binary provider returns `application/octet-stream`. MRS is hosted as a file, not compiled or converted. Lists omit both stored bodies; details and mutation responses never expose the binary body as Base64.

```bash
curl -s -H "X-API-Key: $SUBLINK_API_KEY" \
  -F 'metadata={"name":"example.mrs","source":"manual","content_kind":"binary"}' \
  -F 'file=@example.mrs' \
  "$SUBLINK_BASE_URL/api/v1/rule-providers/add"
```

See the [rule-provider guide](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/rule-providers.md) for the template example and refresh behavior.

---

## Airports

Base: `/api/v1/airports` (all write bodies are JSON)

All airport endpoints are demo-restricted, including the list and detail reads.

List and detail responses include `priority`, a signed 32-bit integer. Lists are ordered by descending `priority` and then ascending `id` before pagination, including filtered lists. Existing airports and new airports created without `priority` default to `0`. On update, omit `priority` to retain its current value or send `0` to reset it.

- **GET** `/airports` (query: `?page=1&pageSize=20`) — list. Each item includes `nodeStats.hasTestedNodes`: whether any current node has a latency/speed check timestamp or terminal status (`success`, `timeout`, `error`), including failed checks. `delayPassCount` / `speedPassCount` remain latency/download pass counts; `0 / 0` does not imply untested. This is current-node evidence, not task progress or run completion; removed nodes no longer contribute.
- **GET** `/airports/{id}` — one
- **POST** `/airports` — **JSON** create. Key fields (see `dto.AirportRequest`): `name`(required), `url`(required, valid URL), `cronExpr`(required), `priority`, `enabled`, `group`, `downloadWithProxy`, `proxyLink`, `testDialerNodeId`, `userAgent`, `fetchUsageInfo`, `skipTLSVerify`, plus filter/rename/dedup fields (`nodeNameWhitelist`, `nodeNameBlacklist`, `protocolWhitelist`, `protocolBlacklist`, `nodeNamePreprocess`, `deduplicationRule`, `nodeNameUniquify`, ...), and country-fill fields (`autoFillCountry`, `backfillExistingCountry`).
- **PUT** `/airports/{id}` — **JSON** update (same schema). `testDialerNodeId` sets the default for inherited node checks. Omit it to retain the setting or send `0` to clear it. It does not set a subscription dialer.
- **POST** `/airports/batch-update` — **JSON** `{ids:[...], applyGroup, group, applySchedule, cronExpr}`
- **DELETE** `/airports/{id}` (query: `?deleteNodes=false`)
- **POST** `/airports/pull-all` — pull all enabled airports now
- **POST** `/airports/{id}/pull` — pull one now
- **POST** `/airports/{id}/refresh-usage`

Pull endpoints enqueue a task. A partial upstream response can import usable entries while retaining unmatched existing nodes, and the task result identifies the partial refresh. A failed database write rolls the refresh back. See [airport subscription management](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/airport.md) for node preservation behavior.

Airport create, update, list, and detail support the `nodeRetention` object:

```json
{
  "nodeRetention": {
    "delayMode": "below",
    "maxDelayMs": 250,
    "speedMode": "above",
    "minSpeedMBps": 5,
    "match": "any",
    "maxAgeHours": 24
  }
}
```

- `delayMode`: `off`, `passed`, or `below`. `below` requires a positive integer `maxDelayMs`.
- `speedMode`: `off`, `passed`, or `above`. `above` requires a positive `minSpeedMBps`. Both threshold modes require success and use strict comparisons.
- `match`: `any` (default) or `all`. `maxAgeHours`: nonnegative integer, default `24`, with `0` meaning unlimited. The age limit is inclusive and applied to each test's saved timestamp.
- Both modes default to `off`. An update that omits `nodeRetention` keeps the stored policy. Supplying the object replaces the policy, using defaults for omitted fields.

Retention applies only during complete pulls and only to nodes missing from the original upstream list. Existing filter and deduplication results take precedence. Historical protocol-field deduplication uses the nodes actually synced to the same airport. When retention is enabled, the completed pull task reports the number kept as `retained`.

Country-fill fields apply during airport pulls and use Country Rules against upstream node names:

- `autoFillCountry`: fills the country code for newly imported nodes whose country is empty.
- `backfillExistingCountry`: fills the country code for every existing node from the same airport whose country is still empty, including nodes that otherwise do not need a name/link/order update. Saving an airport with `backfillExistingCountry:true` also persists `autoFillCountry:true`.

Neither field overwrites an existing country code, and neither performs landing-IP detection.

---

## Country Rules

Base: `/api/v1/country-rules`

Country Rules define how SublinkPro parses country codes from node names and how it resolves country names for naming variables. Enabled rules are regex-based, sorted by `priority` descending, and matching stops at the first rule that matches the node name.

Fields:

| Field | Meaning |
|:---|:---|
| `countryCode` | Country code stored on the node, usually ISO-style codes such as `HK`, `US`, `JP` |
| `countryName` | Display name used by `$LinkCountryName` and country-related UI |
| `pattern` | Regular expression matched against the node name; use `(?i)` for case-insensitive patterns |
| `priority` | Integer priority from `0` to `1000`; higher numbers match first |
| `enabled` | Whether the rule participates in matching |

Endpoints:

- **GET** `/country-rules` — list rules. Query supports `page`, `pageSize`, and `keyword`.
- **POST** `/country-rules` — **JSON** create, for example `{"countryCode":"HK","countryName":"香港","pattern":"(?i)香港|HK|Hong Kong|🇭🇰","priority":100,"enabled":true}`.
- **PUT** `/country-rules/{id}` — **JSON** update.
- **DELETE** `/country-rules/{id}` — delete.
- **POST** `/country-rules/test` — **JSON** test one pattern against one node name, for example `{"pattern":"(?i)香港|HK","testName":"HK Premium 01"}`.
- **POST** `/country-rules/batch-test` — **JSON** test enabled rules against multiple node names.
- **POST** `/country-rules/batch` — **JSON** import or replace rule lists.
- **GET** `/country-rules/export` — export all country rules as text.
- **POST** `/country-rules/sync` — **JSON** full sync from text, `{"text":"..."}`.

Text export/sync format is one rule per line:

```text
countryCode countryName priority enabled pattern
HK 香港 100 true (?i)香港|HK|Hong Kong|🇭🇰
```

Use Country Rules together with airport `autoFillCountry` / `backfillExistingCountry`, `/nodes/batch-fill-country`, and subscription `NodeNameRule` variables such as `$LinkCountryName`.

---

## Tags

Base: `/api/v1/tags`

Demo mode restricts changes to tags, tag rules, and node tag assignments, and running tag rules.

- **GET** `/tags/list` — all tags
- **POST** `/tags/add` — **JSON**
- **POST** `/tags/update` — **JSON**
- **DELETE** `/tags/delete` (query: `?name=<tagName>`) — note: deletes by **name**, not id
- **GET** `/tags/groups` — tag groups
- **GET** `/tags/rules` — rule list
- **POST** `/tags/rules/add` — **JSON**
- **POST** `/tags/rules/update` — **JSON**
- **DELETE** `/tags/rules/delete` (query: `?id=<ruleId>`)
- **POST** `/tags/rules/trigger` (query: `?id=<ruleId>`) — apply a rule
- **POST** `/tags/node/add` — **JSON** add a tag to a node
- **POST** `/tags/node/remove` — **JSON**
- **POST** `/tags/node/batch-add` — **JSON**
- **POST** `/tags/node/batch-set` — **JSON** (overwrite mode)
- **POST** `/tags/node/batch-remove` — **JSON**
- **GET** `/tags/node/tags` (query: `?nodeId=123`)

---

## Scripts

Base: `/api/v1/script`

- **GET** `/script/list` (query: `?page=1&pageSize=20`) (demo-restricted)
- **POST** `/script/add` — **JSON** (demo-restricted)
- **POST** `/script/update` — **JSON** (demo-restricted)
- **DELETE** `/script/delete` — **JSON** (demo-restricted)
- **GET** `/script/usage` (query: `?...`)

---

## Tasks

Base: `/api/v1/tasks`

- **GET** `/tasks` (query: `?page=...&pageSize=...`) — list (path is exactly `/api/v1/tasks`, no trailing segment)
- **GET** `/tasks/stats`
- **GET** `/tasks/running`
- **GET** `/tasks/{id}`
- **GET** `/tasks/{id}/traffic` (query: filters/paging)
- **POST** `/tasks/{id}/stop` (demo-restricted)
- **DELETE** `/tasks` — **JSON** body for clearing history (demo-restricted)

---

## Node Check (speed test / unlock check)

Base: `/api/v1/node-check`

- **GET** `/node-check/meta`
- **GET** `/node-check/profiles` — list profiles
- **GET** `/node-check/profiles/{id}`
- **POST** `/node-check/profiles` — **JSON** create (demo-restricted)
- **PUT** `/node-check/profiles/{id}` — **JSON** (demo-restricted)
- **DELETE** `/node-check/profiles/{id}` (demo-restricted); rejects independent-job and airport references, including paused automation. Clear/change references first.
- **POST** `/node-check/profiles/{id}/run` — run a profile (demo-restricted)
- **POST** `/node-check/run` — **JSON** `{"profileId":1, "nodeIds":[...]}` (positive existing profile ID required) — general run entry (demo-restricted)

### Detection-center jobs

All endpoints use the same authenticated node-check route group; job writes/runs are demo-restricted.

- **GET** `/node-check/jobs` → `{items, timezone}`. Positive IDs identify independent jobs; negative IDs map existing profile schedules directly (read-only `legacy: true`). No duplicate scheduler registration is made. Runtime view adds `running` and `nextRunTime` for independent jobs.
- **POST** `/node-check/jobs` and **PUT** `/node-check/jobs/{id}` — JSON configuration below. PUT replaces all job configuration; runtime columns are not writable. `name` is at most 191 bytes, references must exist, and Cron is five-field server-local time. An invalid replacement does not remove the old schedule.
- **DELETE** `/node-check/jobs/{id}` — independent running jobs must finish first. Deleting a negative-ID compatibility job clears the original profile schedule only, not the plan.
- **POST** `/node-check/jobs/{id}/run` — manual execution can run paused jobs, but rejects overlapping independent job executions. Airport events arriving during a run are coalesced for a follow-up, using fresh configuration.

Example independent job:

```json
{
  "name": "Morning node check",
  "profileId": 1,
  "enabled": true,
  "trigger": "scheduled",
  "cronExpr": "30 5 * * *",
  "scope": "filtered",
  "airportIds": [3],
  "groups": [],
  "tags": [],
  "updateBeforeCheck": true
}
```

`trigger` is `scheduled` or `airport_update`. `scope` is `all` or `filtered`. All-node scope cannot contain hidden filters. Filtered scope requires a nonempty airport/group/tag constraint. Airport, group and tag constraints intersect. Pre-update requires explicitly selected airports and a scheduled trigger; all selected updates must succeed before scope resolution/checks. It suppresses the same updates' legacy detection hooks to avoid recursive/duplicate checks. Airport-event jobs only check matching nodes from the updated airport. Empty results skip rather than falling back to all nodes. Different jobs and legacy automation remain independent.

Compatibility-job updates retain the original profile ID and support only scheduled trigger, source groups and tags; name follows the profile. Create an independent job for pre-update orchestration. Profile-only PUT can omit `enabled`, `cronExpr`, `groups` and `tags` without clearing compatibility scheduling/scope.

`POST /node-check/run` additionally accepts `scope: "nodes"` (nonempty existing `nodeIds`), `scope: "all"`, or `scope: "filtered"` with nonempty `groups`/`tags`. Omitted scope preserves the legacy range behavior; the node UI always sends explicit selected-node scope. Results and task history remain on the existing node and task endpoints.

---

## Hosts

Base: `/api/v1/hosts`

All Host and DNS endpoints under this base path are demo-restricted.

- **GET** `/hosts/list`
- **POST** `/hosts/add` — **JSON**
- **POST** `/hosts/update` — **JSON**
- **DELETE** `/hosts/delete` (query: `?id=123`)
- **DELETE** `/hosts/batch-delete` — **JSON** `{"ids":[...]}`
- **GET** `/hosts/export` — hosts as text
- **POST** `/hosts/sync` — **JSON** `{"text":"..."}`
- **GET** `/hosts/settings`
- **POST** `/hosts/settings` — **JSON**
- **POST** `/hosts/pin` — **JSON** `{"id":123, "pinned":true}`

---

## GeoIP

Base: `/api/v1/geoip`

- **GET** `/geoip/config` (demo-restricted)
- **PUT** `/geoip/config` — **JSON** (demo-restricted)
- **GET** `/geoip/status`
- **POST** `/geoip/download` (demo-restricted)
- **POST** `/geoip/stop` (demo-restricted)

---

## Group Sort

Base: `/api/v1/group-sort`

- **GET** `/group-sort/groups`
- **GET** `/group-sort/detail` (query: `?group=<name>`)
- **POST** `/group-sort/save` — **JSON** `{"groupName":"...", "airportSorts":[...]}` (demo-restricted)

---

## Settings

Base: `/api/v1/settings` (write bodies are JSON unless noted).

All writes are demo-restricted. Demo mode also restricts reads for webhooks, base templates, Telegram configuration and status, AI assistant settings, Cloudflared status, and Sub-Store settings.

**Webhooks:** **GET** `/settings/webhooks` · **POST** `/settings/webhooks` · **PUT** `/settings/webhooks/{id}` · **DELETE** `/settings/webhooks/{id}` · **POST** `/settings/webhooks/{id}/test`

**Base templates:** **GET** `/settings/base-templates` · **POST** `/settings/base-templates` (`{category, content}`)

**System domain:** **GET** `/settings/system-domain` · **POST** `/settings/system-domain`

**Node dedup:** **GET** `/settings/node-dedup` · **POST** `/settings/node-dedup`

**Global node processing:** **GET** `/settings/global-node-processing` · **POST** `/settings/global-node-processing` (`{nodeNameWhitelist, nodeNameBlacklist, protocolWhitelist, protocolBlacklist, nodeNamePreprocess}`)

**Telegram:** **GET** `/settings/telegram` · **POST** `/settings/telegram` · **POST** `/settings/telegram/test` · **GET** `/settings/telegram/status` · **POST** `/settings/telegram/reconnect`

**Cloudflared:** **GET** `/settings/cloudflared` · **POST** `/settings/cloudflared` · **POST** `/settings/cloudflared/start` · **POST** `/settings/cloudflared/stop` · **DELETE** `/settings/cloudflared/token`

These endpoints require a login session and are restricted in demo mode. The status payload includes the saved `protocol` (`auto` by default), `running` while the connector process is active, and `retrying` while an automatic retry is pending. `lastError` retains the latest redacted connector diagnostic. Stopping the connector cancels pending retries and disables automatic startup.

- Save settings with `POST /settings/cloudflared`, for example `{"enabled":true,"protocol":"http2"}`. An optional `token` replaces the saved credential when supplied and nonempty.
- Start with `POST /settings/cloudflared/start`, for example `{"protocol":"http2"}` to save and use HTTP/2 with the existing token. The request also accepts an optional `token`.
- Both writes accept `auto`, `http2`, or `quic`. Omitting `protocol` keeps the saved selection. An invalid value returns application code `500` with `i18nKey` set to `settings.cloudflareTunnel.messages.invalidProtocol`.

**Sub-Store:** **GET** `/settings/substore` · **POST** `/settings/substore` · **POST** `/settings/substore/test`

### Proxy gateway (SOCKS5 / HTTP / Mixed)

Proxy gateway management requires an authenticated administrator. Demo mode restricts writes and the active connection list. The retired `/api/v1/settings/socks5` namespace returns `404`. Update clients to the new paths. The former `/profiles`, `/routing`, and `/routing/reset` move to `/routing-profiles`, `/node-stats`, and `/node-stats/reset` under the new prefix.

- **GET** `/api/v1/proxy-gateway/settings` — read public gateway settings. The plaintext password is never returned.
- **POST** `/api/v1/proxy-gateway/settings` — save and apply JSON settings:
  `enabled`, `listenAddress`, `port`, `username`, optional `password`, `clearPassword`, `nodeId`,
  `selection` (`best`, `random`, `round_robin`, `smart`, or `specific`), `requireAuth`, `maxAttempts` (1-5),
  `dialTimeoutSeconds` (1-120), `failureCooldownSeconds` (0-3600), `specificFallback`,
  `maxConnections` (1-10000), `maxConnectionsPerClient` (1..maxConnections),
  `idleTimeoutSeconds` (0-86400), `maxConnectionDurationSeconds` (0-604800), `healthCheckEnabled`,
  `healthCheckIntervalSeconds` (10-3600), `healthCheckTimeoutSeconds` (1-30), and candidate-pool arrays
  `candidateGroups`, `candidateSources`, `candidateProtocols`, `candidateCountries`, `candidateTags`, `stickySessionEnabled`,
  `stickySessionMode` (`client_ip`, `username`, or `target_host`), and `stickySessionTtlSeconds` (60-604800).
  Candidate-pool fields combine with AND; values inside one field combine with OR. Empty arrays do not restrict the pool.
  `candidateTags` contains full, case-sensitive node tag names from `GET /api/v1/tags/list`.
  Optional fields may be omitted to preserve saved values for legacy clients. `0` disables either connection timeout.
  If applying the saved settings fails, the application error includes the latest saved public configuration in `data.settings`.
- **POST** `/api/v1/proxy-gateway/start` — resume using saved settings. Both the gateway and at least one listener must be enabled.
- **POST** `/api/v1/proxy-gateway/stop` — stop all listeners and keep saved settings. Start and stop return the status response shape.
- **GET** `/api/v1/proxy-gateway/status` — read `data.enabled`, `data.running`, `data.listeners`, aggregate connection and traffic counters in `data.stats`, and health counts deduplicated across running listeners in `data.health`. Running listeners include `effectiveRequireAuth`, the actual authentication requirement of the active listener.
- **GET** `/api/v1/proxy-gateway/health` — read sweep timing and counts plus up to 200 node details, including status, latency, cooldown, a bounded error message, and the reporting `listenerId`.
- **GET/POST** `/api/v1/proxy-gateway/listeners` — list or create listener endpoints (`id`, `protocol`: `socks5|http|mixed`, `enabled`, `listenAddress`, `port`, `defaultProfileId`, nullable `requireAuth`).
- **PUT/DELETE** `/api/v1/proxy-gateway/listeners/:id` — replace or delete a listener endpoint.
- **GET/POST** `/api/v1/proxy-gateway/accounts` — list or create independent credentials bound to routing profiles. Plaintext passwords are never returned.
- **PUT/DELETE** `/api/v1/proxy-gateway/accounts/:id` — replace or delete an independent account; an omitted/empty update password keeps the saved password.
- **GET** `/api/v1/proxy-gateway/routing-profiles` — list the virtual `default` routing profile and saved custom profiles.
- **POST** `/api/v1/proxy-gateway/routing-profiles` — create a custom routing profile with an independent candidate pool and routing settings, including `candidateTags`. Custom profiles accept `stickySessionMode` as `profile_account` (the default for new and existing profiles) or `target_host`. Set `stickySessionEnabled: true` to use the selected mode.
- **PUT** `/api/v1/proxy-gateway/routing-profiles/:id` — replace a custom profile. Omit `candidateTags` or pass `[]` to clear its tag filter. Omit `stickySessionMode` to preserve the saved mode.
- **DELETE** `/api/v1/proxy-gateway/routing-profiles/:id` — delete a custom profile; the reserved `default` profile cannot be deleted.
- **GET** `/api/v1/proxy-gateway/node-stats` — return a server-paginated page of candidate nodes. Omit `listenerId` to sum forwarding counts across running listeners, or pass an ID to scope them. Pass `allProfiles=true` to include candidates from all enabled profiles. Otherwise `profileId` selects the candidate pool and defaults to `default`. Counts cover all traffic to those nodes within the selected listeners. Supports `keyword`, `status`, `sortBy`, `sortOrder`, `page`, and `pageSize` (maximum `100`). Items include health state, latency source, active/success/failure counters, smart score, cooldown, and last-routed time. `healthListenerId` identifies the listener supplying health, latency, and smart score. `probeRunning` indicates an active sweep on any selected listener.
- **POST** `/api/v1/proxy-gateway/stats/reset` — reset connection and traffic totals across running listeners while keeping live connections. Counts reflect traffic after the reset. Returns business code `409` if the gateway is stopped.
- **POST** `/api/v1/proxy-gateway/node-stats/reset` — reset successful and failed outbound dials and last-routed times across all running listeners. Active forwards, gateway totals, and node health remain available.
  Stats include `activeConnections`, `totalConnections`, `successfulConnections`, `failedConnections`, `uploadBytes`, and `downloadBytes`.
- **POST** `/api/v1/proxy-gateway/health/probe` — trigger an immediate health sweep. Optional `listenerId` and `profileId` narrow the scope. Each listener runs at most one sweep at a time.
- **GET** `/api/v1/proxy-gateway/connections` — return the current active connection array. Each item includes
  `id`, `clientAddress`, `target`, `nodeName`, `profileId`, `profileName`, optional `account`, optional `listenerId`, `protocol` (actual `socks5`/`http`; briefly `mixed` or empty before identification), optional `method` (e.g. `CONNECT`), `phase`, `startedAt`, `lastActivity`, `uploadBytes`, and `downloadBytes`.
- **DELETE** `/api/v1/proxy-gateway/connections/:id` — disconnect one active connection by ID.
- **DELETE** `/api/v1/proxy-gateway/connections` — disconnect all active connections.

Read the saved configuration from `/settings`. The public settings contain `hasPassword`, optional `maskedPassword`, `running`, and optional `boundAddress`. Omitting `password` preserves the saved password, while `clearPassword: true` clears it. Status counters, active connections, and in-memory sticky leases belong to the current gateway server lifetime and reset after stop/reapply. TCP CONNECT supports multiple listeners, independent profile-bound accounts, adapter reuse, pre-reply candidate retry, exponential failure cooldown, smart P2C load balancing, sticky sessions, connection limits, idle/duration timeouts, active health probing, and live monitoring. UDP ASSOCIATE and BIND are not implemented.

With `target_host`, clients and accounts accessing the same requested hostname or literal IP share a sticky lease within the same listener and routing policy. The key ignores ports and URL paths, and uses the full hostname. Each successful outbound dial refreshes the TTL.

Listener `protocol` is stored inside the existing listener JSON. Old entries and omitted create fields default to `socks5`; PUT with omitted protocol preserves its current value. Unknown values fail validation. The saved gateway address and port provide the initial SOCKS5 listener `default` when no explicit listener list is saved. Edit its endpoint or protocol through the listener API. This field is unrelated to outbound `candidateProtocols`. No top-level protocol setting, additional fixed service port, new environment variable, or external proxy process is required.

HTTP supports absolute `http://` requests and HTTPS CONNECT (not inbound TLS/HTTP2/Upgrade). It consumes `Proxy-Authorization: Basic` using the same account/profile rules, returns 407 on failed authentication and never forwards proxy credentials to the origin. Usernames containing colons are SOCKS5-only. Each keep-alive request authenticates/routes anew, without cross-request upstream pooling; retries only cover dialing before request bytes. Non-loopback authentication restrictions apply to all modes. TCP counts remain per client connection; ordinary HTTP traffic counters measure forwarded bodies, tunnel counters measure payload. Connection metadata describes the current/latest request; `idle` means waiting for another request. Gateway controls cover HTTP and hijacked CONNECT lifetimes. See the [Proxy Gateway guide](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/proxy-gateway.md) for username formats, sticky sessions, and curl examples.

**Database migration:** **POST** `/settings/database-migration/import` — **multipart/form-data** (upload a system backup ZIP or a SQLite .db, .sqlite or .sqlite3 file)

Database migration and WebDAV restore import the source API encryption key with the original ciphertext. A missing source key adds a task warning and preserves the current data key. An explicit encryption key in the environment or config file still takes precedence on restart.

**AI assistant (login-session only — reject API key with 403 by design):**
- **GET** `/settings/ai-assistant` — if the saved AI API Key cannot be decrypted, the response still includes the other settings, with `hasKey: false`, `configured: false`, and an empty `maskedKey`. Supply a new `apiKey` to test or save an enabled configuration.
- **POST** `/settings/ai-assistant` (`{baseUrl, model, requestType, apiKey, temperature, maxTokens, extraHeaders}`; `requestType` is `responses` or `chat_completions`)
- **POST** `/settings/ai-assistant/models`
- **POST** `/settings/ai-assistant/test` (accepts the same provider fields and uses `requestType` to test `/responses` or streamed `/chat/completions`)

> These four AI settings endpoints require a logged-in web session. In normal mode, an API-key call to them returns HTTP 403. After configuring the AI assistant in the web UI, template AI edit sessions accept API-key authentication in normal mode.

---

## Dashboard / Stats

Base: `/api/v1/total`

- **GET** `/total/sub` — subscription count
- **GET** `/total/node` — node count
- **GET** `/total/fastest-speed` — fastest node
- **GET** `/total/lowest-delay` — lowest-delay node
- **GET** `/total/country-stats`
- **GET** `/total/dashboard-country-stats`
- **GET** `/total/protocol-stats`
- **GET** `/total/system-stats` (demo-restricted)
- **GET** `/total/tag-stats`
- **GET** `/total/group-stats`
- **GET** `/total/source-stats`
- **GET** `/total/dashboard-grouped-stats`
- **GET** `/total/quality-stats`

---

## Other Endpoints

### Version (public — no API key needed; ideal health check)
**GET** `/api/v1/version`

The response includes `data.version` and `data.features`. Official builds identify their channel in `version` with a stable number such as `v1.3.0`, a prerelease tag such as `pre-261125093045`, or a development build such as `dev-30c5f25`. Local builds can report an empty value, `dev`, or a plain commit hash.

### System backup
All endpoints below require an administrator account and are disabled in demo mode.

- **GET** `/api/v1/backup/download` — generate a fresh system backup ZIP and download it immediately, without reading or retaining a historical backup.
- **GET** `/api/v1/backup/webdav` — get WebDAV settings. The password is never returned; use `hasPassword` and `maskedPassword`.
- **POST** `/api/v1/backup/webdav` — save JSON settings: `baseUrl`, `username`, optional `password` (empty preserves the saved password), `clearPassword` (explicitly removes it), `remotePath`, `timeoutSeconds`, `allowInsecureHttp`, `allowPrivateNetwork`, `scheduleEnabled`, optional `retentionCount` (0 unlimited, default 0), and `cronExpr` (standard 5-field cron expression, required when scheduling is enabled). Saving reloads the schedule without a restart.
- **POST** `/api/v1/backup/webdav/test` — test the submitted JSON settings without saving them.
- **POST** `/api/v1/backup/webdav/upload` — generate the current backup ZIP and upload it using the saved settings.
- **GET** `/api/v1/backup/webdav/files` — list up to 200 remote ZIP backups, newest first.
- **POST** `/api/v1/backup/webdav/restore` — download and restore a remote ZIP. JSON fields: `filename`, `includeAccessKeys` (default `true`), `includeSubLogs` (default `false`). Returns `taskId`; follow the existing task APIs for progress.

Local storage endpoints (same admin and demo-mode restrictions):
- **GET/POST** `/api/v1/backup/local` — load/save `scheduleEnabled`, `cronExpr`, optional `retentionCount` (default 10, 0 unlimited).
- **POST** `/api/v1/backup/local/create` — create a persistent ZIP under the configured local backup directory (by default `backups/` alongside the data directory) and apply retention.
- **GET** `/api/v1/backup/local/files` — list local ZIP files, newest first.
- **GET** `/api/v1/backup/local/download?filename=<name>` — authenticated ZIP download.
- **POST** `/api/v1/backup/local/restore` — restore a saved local ZIP using the same JSON body and task lifecycle as WebDAV. The saved ZIP is retained.

S3-compatible storage endpoints:
- **GET/POST** `/api/v1/backup/s3` — load/save `provider` (`s3` default or `aliyun`), `endpoint`, `region`, `bucket`, `accessKeyId`, optional `secretAccessKey` (empty preserves the saved secret), `clearSecretAccessKey`, `prefix`, optional `publicBaseUrl`, `pathStyle`, `allowInsecureHttp`, `allowPrivateNetwork`, `timeoutSeconds`, `scheduleEnabled`, `cronExpr`, optional `retentionCount` (default 0, unlimited). Public settings return secret metadata only.
- **POST** `/api/v1/backup/s3/test` — test submitted settings without saving by performing PutObject on the fixed `connection-test.txt` under the configured object prefix. Alibaba Cloud OSS uses `https://s3.oss-<region>.aliyuncs.com` when the endpoint is blank.
- **POST** `/api/v1/backup/s3/upload` — create a ZIP and upload it.
- **GET** `/api/v1/backup/s3/files` — list up to 200 ZIPs from the configured prefix. When publicBaseUrl is supplied, responses include an optional `publicUrl` for each file.
- **GET** `/api/v1/backup/s3/download?filename=<name>` — download privately via SublinkPro.
- **POST** `/api/v1/backup/s3/restore` — restore with the same JSON body and task lifecycle as WebDAV.

Immediate downloads and manual or scheduled local, WebDAV and S3 backups support SQLite, MySQL and PostgreSQL. MySQL and PostgreSQL export application table definitions and data to `db/mysql.sql` and `db/postgresql.sql` respectively. The SQL can initialize an empty database of the same engine. MySQL backup requires `mysqldump` or `mariadb-dump`. PostgreSQL backup requires a compatible `pg_dump`. Restore a SublinkPro ZIP through the migration flow on any supported database. The importer accepts current SQL, older data-only SQL and historical SQLite backup archives. Before storage or rotation, generated ZIPs must fit the restore limits: 10,000 entries, 2 GiB per file and 4 GiB total uncompressed. A private S3 bucket/prefix is recommended. Public links reflect existing permissions; SublinkPro does not modify ACLs. Retention (0–1000) runs only after a successful new backup and removes only generated ZIPs; remote deletion requires permission. Manual backup generation and uploads create task records.

Local, WebDAV and S3 restore reuse the database migration workflow and overwrite current business data. It preserves the current instance's JWT and the local credentials and settings for Cloudflare Tunnel, local/remote backup, and the SOCKS5 gateway (accounts, listeners, routing profiles). Restoring disconnects active SOCKS5 connections and reloads the gateway against the restored nodes. HTTPS is required unless `allowInsecureHttp` is explicitly enabled. Private, loopback, and reserved targets require `allowPrivateNetwork`. Uploads and downloads are limited to 1 GiB.

### Server-Sent Events
**GET** `/api/se` (query: `?token=<jwt>`) — SSE stream (auth-protected).

---

## Notes

- **Demo mode** blocks authenticated requests to endpoints marked demo-restricted. These requests return HTTP 200 with JSON `code: 500` and a demo-mode error message.
- **Pagination:** most list endpoints accept `?page=&pageSize=` and then return `{items, total, page, pageSize, totalPages}`.
- **Content type is per-endpoint** — see the Content-Type Trap section above. When in doubt, match the exact entry here rather than guessing.

## Share link device limits / 分享链接设备限额

Subscription create/update multipart field: `DefaultMaxDevices` (integer, 0–10000). Create defaults to 0 (unlimited); omitted update fields preserve stored values. It is the default for future shares, not a shared subscription-wide quota. Records created before this feature default to 0 on migration; configured limits are preserved. There is no client-specific access restriction.

Share `/api/v1/shares/add`, `/batch-add`, `/update`, `/batch-update` accept optional JSON `max_devices`. Omitted create fields inherit the parent subscription default; omitted update fields remain unchanged. Explicit 0 is supported. Positive limits cannot be reduced below the active bound count. Share list items include `max_devices` and `device_count`. Updates write only explicitly provided fields inside the share transaction; omit `token` when keeping the existing Token, including when changing a device limit.

`/batch-update` commits each share independently. All-success responses retain HTTP 200 / `code: 200`; partially failed batches retain HTTP 400 / `code: 400` and the existing `msg`. Both include `data` (successful share IDs), `results` (one `{id, success, error?}` per requested share), `success_count` and `failed_count`. Successful updates remain committed. Refresh the share list and retry only failed IDs; an omitted field keeps its original value.

Example of a partially failed batch:

```json
{
  "code": 400,
  "msg": "...",
  "data": [12],
  "success_count": 1,
  "failed_count": 1,
  "results": [
    {"id": 12, "success": true},
    {"id": 13, "success": false, "error": "..."}
  ]
}
```

All device management endpoints require the existing administrator/API-key authentication:

| Method | Path | Parameters | Result |
| --- | --- | --- | --- |
| GET | `/api/v1/shares/devices` | query `shareId` | `data` array of devices |
| POST | `/api/v1/shares/device-update` | query `shareId`; JSON `id`, optional `name` (max 100 characters), `revoked` | Updates note or revokes/restores a device |
| POST | `/api/v1/shares/devices-reset` | query `shareId` | Revokes all IDs, rotates Token, returns `data.token` |

Device fields: `id`, `share_id`, `name`, `os`, `model`, `revoked`, `created_at`, `last_access_at`. Raw HWIDs and their stored digests are never included. Restore consumes capacity; revoke frees capacity while retaining a deny record. Ordinary `/refresh` preserves bindings.

`GET /c/?token=...` requires a valid, single `X-HWID` header when `max_devices > 0`, regardless of client brand. Query parameters cannot supply device identity. Bindings are allocated atomically only after successful generation. Unlimited shares use the ordinary download path without a device registration transaction. Token and share availability are rechecked before sending a response. `HEAD /c/` validates access without allocating slots. Responses use `Cache-Control: private, no-store`.

HTTP 403 JSON codes: `hwid_required`, `hwid_invalid`, `device_revoked`, `device_limit_exceeded`, `share_unavailable`. HTTP 503 `device_check_unavailable` means validation failed; HTTP 502 `subscription_generation_failed` means no device was bound. Clients may show a generic HTTP failure rather than the server message. An unbound link forwarded early may have its slots claimed by someone else. Revocation affects only future downloads; already downloaded nodes remain usable. This does not prevent exported node use or forged device identifiers.

Reverse proxies and subscription sidecars must preserve `User-Agent`, `X-HWID`, `X-Device-OS`, and `X-Device-Model` on `/c/`. Do not replace missing identities. Repeated HWID headers and comma-separated values produced by proxy merging are both rejected as `hwid_invalid`. Validate header forwarding with a `HEAD` request through the public subscription URL; health checks on `/api/v1/version` cannot verify this path. See [subscription share troubleshooting](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/subscription-share.md#reverse-proxies-and-http-403-troubleshooting).

Database migration and WebDAV restoration import bound and revoked devices together with their shares and clear target device records during replacement. Old backups without a device table remain supported and restore without device bindings.

## MCP access

MCP clients send Streamable HTTP requests to `POST /api/mcp` with an MCP key in `Authorization: Bearer` or `X-API-Key`, or an OAuth access token in `Authorization: Bearer` over HTTPS. Each request accepts one authentication source. A matching localhost or private-IP HTTP endpoint accepts keys from local sources. Missing, invalid and expired credentials get HTTP 401. The HTTPS challenge includes protected resource metadata for OAuth. `tools/list` shows permitted tools and `tools/call` checks the same module and access level.

`tools/list` returns the complete authorized catalog in one response without a continuation cursor. The tool call quota returns a structured `RATE_LIMITED` tool result. Initialization and tool discovery use the transport budget. An HTTP 429 from SublinkPro includes `Retry-After` and `X-Sublink-MCP-Rate-Limit` with the value `authentication`, `transport`, or `oauth`.

Administrator Web management uses `/api/v1/mcp`. Send the Web session in the Authorization header.

| Method and path below `/api/v1/mcp` | Contract |
| --- | --- |
| GET `/settings` | Read `settings` and `modules`. A module has `name` and `write` fields. `explicit: true` indicates opt-in modules such as sensitive exports, backup transfer and recovery. |
| PUT `/settings` | Save `enabled` and `publicOrigin`, optionally with `rateLimits`. An omitted `rateLimits` retains the saved limits. Invalid addresses return HTTP 400 with `mcp.errors.origin` or `mcp.errors.httpsRequired`. |
| GET / POST `/keys` | List your keys or create one with `name`, `permissions` and either RFC 3339 `expiresAt` or `permanent: true`. Omit both for the 90-day default. The creation response includes the one-time `token`. Permanent keys have `expiresAt: null` and remain revocable. |
| DELETE `/keys/:id` | Revoke your key |
| DELETE `/keys/:id/record` | Permanently delete your revoked or expired key |
| GET / POST `/oauth-clients` | List clients or register one with `name`, `redirectUri` and maximum `permissions`. The creation response includes its one-time `secret`. |
| DELETE `/oauth-clients/:id` | Revoke the client and its grants |
| DELETE `/oauth-clients/:id/record` | Permanently delete a revoked client and its grants, tokens and pending authorizations |
| GET `/grants`, DELETE `/grants/:id` | List or revoke your OAuth grants |
| DELETE `/grants/:id/record` | Permanently delete your inactive grant and its tokens |
| GET / POST `/consents/:id` | Bind and read an authorization request, or reply with `approve` and `permissions`. A successful decision returns `redirectUrl`. |

The `rateLimits` object contains `transport` and `tools`, each with integer `perSecond` and `burst` fields. The defaults are `{"transport":{"perSecond":30,"burst":120},"tools":{"perSecond":5,"burst":30}}`. Transport allows up to 120 per second with a burst of 480. Tools allow up to 60 per second with a burst of 240. Each field has a minimum of 1. Invalid limits return HTTP 400 with `mcp.errors.rateLimits`.

Deleting an active record returns HTTP 409 with `mcp.errors.recordActive`. Missing records return HTTP 404 with `mcp.errors.recordMissing`.

For example, `{"nodes":"write","subscriptions":"read"}` grants node reads and writes, plus subscription reads. Omitted modules grant no access. See the [MCP connection guide](https://github.com/ZeroDeng01/sublinkPro/blob/dev/docs/user/features/mcp.md) for OAuth discovery and client configuration.
