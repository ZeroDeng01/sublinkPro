English | [简体中文](mcp.zh-CN.md)

# Connect AI clients with MCP

Open **API Keys → MCP** in an administrator session. Enter the scheme, host, and optional port that your client can reach, switch on MCP, and save. The service uses Streamable HTTP at `/api/mcp`.

- **Same machine** can use `http://localhost:3000` or `http://127.0.0.1:8000` with the port your instance listens on.
- **Local network** can use the device's private IP address, such as `http://192.168.1.20:8000`. HTTP supports loopback, private IPv4 addresses, and IPv6 unique local addresses. Use an MCP key for these HTTP connections. A local HTTP proxy must forward the original `Host`, including the port, and the real client IP. Use HTTPS for domain names.
- **Public access and OAuth** use HTTPS, such as `https://sublink.example.com`. A TLS-terminating reverse proxy must preserve the request `Host`, set `X-Forwarded-Proto: https`, and forward the real client IP. Add the proxy address to the [trusted reverse proxy settings](../configuration.md#reverse-proxy-and-real-ip). Route `/api/mcp`, `/api/mcp/oauth/*`, the two `/.well-known/oauth-*` discovery paths, and the Web consent page to SublinkPro.

## Choose permissions

Configure module permissions independently for each MCP key and OAuth grant. **No access** hides the module's tools and rejects direct calls. **Read-only** allows queries. **Read and write** allows queries and supported changes for that module. For example, allow AI to edit nodes and subscriptions while granting read-only access to system settings.

The key dialog defaults to **Standard modules · read only**. Choose **Standard modules · read and write** to enable writes wherever supported, or expand **View or edit permissions** to change individual modules. Switching back to a preset reapplies its permissions. Sensitive exports, remote backup transfer and recovery require explicit selection in the details.

| Module | Read | Write |
| --- | --- | --- |
| Dashboard and system monitoring | Totals, node and quality statistics, runtime status | |
| Nodes | Search, filter and select nodes, inspect protocol metadata and IP cache statistics | Import and edit node links and protocol fields, update groups, fill countries, configure dialers, delete nodes and clear the IP cache |
| Subscriptions | Subscriptions and ordered selections, saved-node and chain previews | Create, edit, copy and delete subscriptions, order nodes, groups or airports, manage chain rules |
| Subscription shares | Share and device status, redacted access logs | Create, edit and delete shares individually or in batches, rotate tokens and manage devices |
| Airports | Redacted summaries, traffic usage and group ordering | Pull saved sources, refresh usage, update groups and schedules, or remove airport records while keeping imported nodes |
| Detection center | Supported checks, profiles and automatic jobs, including their latest state | Manage profiles and standalone jobs, schedule detection, or run on selected nodes and saved scopes |
| Rule providers | Rule sets, contents, published downloads and fetching proxy presets | Create, edit, delete, refresh, and configure or test the fetching proxy |
| Templates and scripts | List, content, usage, rule presets and inline ACL conversion | Create, replace and delete |
| Tags | Tags, groups, automatic rules and node assignments | Manage tags and rules, apply rules in the background, and change node assignments |
| Hosts and country rules | Host mappings, DNS preferences, country patterns, tests and exports | Manage records, replace mappings and patterns, pin entries, configure Host and DNS settings |
| Tasks | List, filters, progress, statistics and per-node traffic | Stop tasks or clean up finished tasks before a specified time |
| Webhooks and Telegram | Configuration and delivery status with credentials omitted | Update saved Webhook preferences, send test events, delete a Webhook, test or reconnect Telegram |
| Proxy gateway | Settings, health, listeners, accounts, routing and connections | Update supported settings, listeners, routing profiles and existing accounts, control the gateway and manage sessions |
| Cloudflare Tunnel | Installation, credential availability and runtime status | Set autostart, start and stop the saved tunnel |
| AI assistant | Model, request preferences and configuration status | Update preferences, discover models or test the saved provider |
| Sub-Store | Effective settings and supported targets | Test the saved connection |
| System backup and data recovery | Backup schedules and files, database type and recovery status | Schedule or create local backups, test or upload to saved remote storage, restore a retained backup |
| GeoIP | Saved proxy status, database information and download progress | Toggle proxy use, start a download from the saved source, or cancel it |
| Profile and subscription settings | User profile, version, subscription domain, deduplication, global processing and base templates | Change display name and update supported subscription settings |

Private node and subscription links require `sensitive_export:read` in addition to their module's read permission. This scope starts disabled in OAuth consent.

Credentials that start a task can use the returned ID with `tasks_get_own`. Remote uploads require `backup_transfer:write`. A restore requires `recovery:write` and `confirmReplace: true`. Database replacement revokes MCP keys and grants. Use the Web task page to check recovery after credentials are revoked. Jobs that refresh airports before detection also require `airports:write` when saved or started through MCP.

Use `web_action_open` for protected pages that handle credentials, new airport connections, gateway passwords and template AI editing sessions. The Web UI also handles backup ZIP downloads, raw migration file uploads and remote ACL conversion. MCP subscription previews use saved subscriptions. The [route coverage table](../../../services/mcp/coverage.tsv) identifies full tool coverage, partial coverage and Web workflows. Disabling MCP immediately stops remote access.

## Codex and Claude Code

Create an MCP key with the modules you want to use. The secret is displayed once. Choose a future expiry or select **Never expires**. Leaving the date empty with that option cleared uses 90 days. You can revoke any key from the management page. Set `SUBLINK_MCP_TOKEN` in your client's environment. The management page copies the following configurations with your saved endpoint.

Codex `config.toml`

```toml
[mcp_servers.sublinkpro]
url = "https://sublink.example.com/api/mcp"
bearer_token_env_var = "SUBLINK_MCP_TOKEN"
```

Claude Code `.mcp.json`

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

[Codex MCP configuration](https://learn.chatgpt.com/docs/extend/mcp?surface=cli) · [Claude Code MCP configuration](https://code.claude.com/docs/en/mcp)

## ChatGPT OAuth

In a workspace with access to custom MCP connectors, choose OAuth and dynamic tool discovery. Copy the callback ChatGPT provides and register it under **API Keys → MCP → OAuth clients**. Set the maximum module permissions, then enter the generated client ID and secret in ChatGPT. When you connect, sign in to SublinkPro and approve the permissions you want to grant. The consent page starts with read access for the requested modules and lets you explicitly allow writes where the client registration permits them.

SublinkPro uses authorization code with S256 PKCE and `client_secret_basic`. Access tokens expire after 15 minutes and grants after 30 days. Changing the public origin revokes the OAuth grants. Revoke a key, a grant, or a client from the MCP page. Database replacement revokes MCP keys and authorization state while retaining the destination instance's MCP settings and OAuth clients.

[ChatGPT custom MCP guide](https://developers.openai.com/api/docs/guides/custom-mcp-server)
