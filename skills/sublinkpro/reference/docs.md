# SublinkPro Documentation Map (online manual)

This turns the skill into an **online instruction manual** for SublinkPro: when the
user asks *how something works*, *how to configure it*, *what a feature does*, or
*how to operate the project itself* (not a live API call), the agent answers from
the project's official docs.

**The docs are NOT bundled into this skill.** They live in the GitHub repo and are
fetched on demand, so answers always reflect the current published documentation.
Use your web-fetch capability to read the relevant file, then answer in the user's
language — summarize and quote the doc, don't invent details.

## How to use this map

1. Match the user's question to a topic in the table below.
2. Fetch the Simplified Chinese path listed below by default. For English, use the
   corresponding path described in the language rules.
3. Read it and answer. If the answer spans multiple docs, fetch each as needed.
4. Cite the human-readable GitHub page (the `blob` URL) so the user can open it too.
5. If you can't fetch (offline / no web access), tell the user and give them the
   GitHub link to read it themselves — never fabricate the content.

## URL patterns

- **Raw (fetch this to read content):**
  `https://raw.githubusercontent.com/ZeroDeng01/sublinkPro/main/<path>`
- **Human page (give this to the user):**
  `https://github.com/ZeroDeng01/sublinkPro/blob/main/<path>`
- **Repo root:** `https://github.com/ZeroDeng01/sublinkPro`

The table lists the Simplified Chinese paths for bilingual documents. To find
English, replace `.zh-CN.md` with `.md` for detailed guides. For README files,
`CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, and `SECURITY.md`, replace `.md` with
`.en.md`. Use `AGENTS.md` directly for repository instructions.

## Topic → document map

### Overview & getting started
| User asks about | Doc path (`<path>`) |
|---|---|
| What the project is, feature overview, quick start, screenshots | `README.md` |
| First client subscription from node import through detection jobs, filters, templates, sharing, and client verification | `docs/user/quick-start.zh-CN.md` (简体中文), `docs/user/quick-start.md` (English) |
| Documentation index and separate guides for users, developers, and coding agents | `docs/README.md` |

### Install, configure, deploy
| User asks about | Doc path |
|---|---|
| Install methods (Docker, Docker Compose, one-line script), updates and removal | `docs/user/installation.zh-CN.md` |
| Environment variables, command-line flags, config precedence, CAPTCHA modes | `docs/user/configuration.zh-CN.md` |
| Build process, production build, Docker build, CI/CD, troubleshooting | `docs/development/build-and-deployment.zh-CN.md` |
| Security best practices, default credentials, sensitive config, MFA, Docker security | `docs/user/security-guidelines.zh-CN.md` |

> For deploying *through the skill* (guided, conversational), also see this skill's
> own `reference/deploy.md`. Use `docs/user/installation.zh-CN.md` + `docs/user/configuration.zh-CN.md`
> when the user wants to read the canonical project documentation.

### Feature guides
| User asks about | Doc path |
|---|---|
| Smart tag system — rule-based auto-tagging, mutually-exclusive groups, IP quality conditions | `docs/user/features/tags.zh-CN.md` |
| Speed-test system — two-stage tests, latency/speed, IP quality & unlock checks, tuning | `docs/user/features/speedtest.zh-CN.md` |
| Unlock checks — streaming & AI availability, Provider architecture, extensions | `docs/user/features/unlock-check.zh-CN.md` |
| Chain proxy — Dialer-Proxy, condition-based node selection, config flow | `docs/user/features/chain-proxy.zh-CN.md` |
| MCP transport, client connection and read/write grants | `docs/user/features/mcp.zh-CN.md` |
| AI template editing, operation sessions, server preview validation, read-only diff review, validation warnings, accept into editor, normal save | `docs/user/features/template-ai.zh-CN.md` |
| Airport management — import, scheduled updates, traffic monitoring | `docs/user/features/airport.zh-CN.md` |
| Subscription sharing — multiple links, expiration policies, access stats | `docs/user/features/subscription-share.zh-CN.md` |
| Rule providers — manual files, remote fetching, scheduled and bulk refresh, public download URLs | `docs/user/features/rule-providers.zh-CN.md` |
| Host management — domain mappings, DNS, CDN preferred IPs | `docs/user/features/host.zh-CN.md` |
| Cloudflare Tunnel — create tunnel, token, public access | `docs/user/features/cloudflare-tunnel.zh-CN.md` |
| System backup and WebDAV — configure, upload, list, restore, security boundaries | `docs/user/features/backup.zh-CN.md` |
| Proxy gateway — SOCKS5/HTTP/Mixed listeners, username routing, independent accounts, sticky sessions, curl examples, and monitoring | `docs/user/features/proxy-gateway.zh-CN.md` |
| Telegram Bot — command list, setup | `docs/user/features/telegram-bot.zh-CN.md` |
| Multi-factor auth (MFA) — TOTP setup, recovery codes, emergency reset | `docs/user/features/mfa.zh-CN.md` |
| Script support — node filtering, content post-processing, function reference | `docs/user/features/script-support.zh-CN.md` |

### For developers
| User asks about | Doc path |
|---|---|
| Project structure, local dev, scheduled-task dev, commenting standards, testing standards | `docs/development/getting-started.zh-CN.md` |
| Required code standards, package and file ownership, implementation scope, error handling, review checklist | `docs/development/code-standards.zh-CN.md` |
| Complete development workflow — task understanding to commit, mandatory post-dev validation | `docs/development/development-workflow.zh-CN.md` |
| Build process, production build, Docker build, CI/CD pipeline, build troubleshooting | `docs/development/build-and-deployment.zh-CN.md` |
| Common development patterns — add backend feature, scheduled task, mihomo changes, deployment changes | `docs/development/practical-recipes.zh-CN.md` |
| Protocol development, registration, import and export, and official protocol and client references | `docs/development/protocol-development.zh-CN.md` |
| Internationalization (i18n) contract and how translations are maintained | `docs/development/internationalization.zh-CN.md` |
| Frontend theme adaptation rules (light/dark mode, surface layering, coverage) | `docs/development/frontend-theme-guidelines.zh-CN.md` |
| Security best practices, credentials, sensitive config, MFA, incident response | `docs/user/security-guidelines.zh-CN.md` |
| Contribution workflow, branch conventions, PR process, cross-layer sync requirements | `CONTRIBUTING.md` |
| Code of Conduct | `CODE_OF_CONDUCT.md` |
| How to report a vulnerability | `SECURITY.md` |
| Architectural guidance, tech stack, mihomo integration, cross-layer contracts | `AGENTS.md` |

## Notes & guardrails

- This map links to the most common topics. If a fetch 404s, the doc may
  have been renamed/moved — open the live [documentation index](https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/README.md)
  to find the current path, and tell the user it moved. Don't guess a new path.
- These docs describe the **project** (install, features, configuration). For
  *operating a live instance* via the REST API, use `reference/api.md`. For
  *deploying* an instance step by step, use `reference/deploy.md`.
- Fetch the matching version when the user requests a documentation language.
  Answer in the user's language.
