[简体中文](code-standards.zh-CN.md) | English

[Guide index](README.en.md)

# Code Standards

These requirements apply to every code change, whether written by a contributor or by an AI agent. Reviewers must request fixes for violations before merging.

## Code ownership and dependencies

Trace the normal call path before editing. Identify the directory, package or module, and file that own each changed responsibility. Follow existing entry points and keep each business rule in its owning layer.

| Responsibility | Where it belongs |
| --- | --- |
| Route registration and middleware attachment | `routers/`. Reusable request middleware belongs in `middlewares/`. |
| HTTP request binding, transport validation, and response mapping | `api/`. Request and response types belong with their API or in `dto/` when shared. |
| Business rules and operations | The owning package under `services/`. HTTP handlers and background jobs call the same service when they perform the same operation. Simple data reads may use existing model entry points directly. |
| Data access, queries, schemas, and migrations | `models/` for persistence and migrations, `database/` for connection and dialect support, and `config/` for configuration loading and precedence. |
| Scheduled jobs | `services/scheduler/` for registration, scheduling, and job orchestration. Shared business operations stay in the owning service. |
| Protocol-specific parsing, defaults, validation, and mappings | Each protocol's own self-registering source file under `node/protocol/`. Other layers use registry capabilities and metadata. Follow the [protocol development guide](protocol-development.md) for import, export, and upstream reference requirements. |
| Frontend requests, routing, and feature code | `webs/src/api/` for requests through `request.js`, `webs/src/routes/` for routes, and `webs/src/views/<feature>/` for feature state, logic, and components. Components for one feature follow its existing `component/` or `components/` convention. Intentionally shared components belong in `webs/src/components/`. |

Keep dependencies directed toward the owner. A service must be callable without a Gin context, a model must be usable without importing a handler or service, and a shared frontend component must be usable without importing a feature page. Keep feature-specific code out of generic utility packages and unrelated feature modules.

See the [rule provider refresh example](practical-recipes.md#rule-provider-refresh-example) for a change that spans an HTTP handler, a scheduled job, and a service.

## Files, names, and interfaces

- Extend the existing source file when the change belongs to its responsibility. Split a file when it mixes distinct responsibilities or when an operation with a clear name becomes difficult to locate or review. Keep each resulting file in its owning package or module and name it for its feature or operation. For example, [github_proxy.go](../../services/ruleproviders/github_proxy.go) groups GitHub proxy configuration while [rule_providers.go](../../services/ruleproviders/rule_providers.go) owns rule provider operations.
- Keep functions and components focused on a single operation or UI responsibility. Use domain terms in names and follow local Go and React naming conventions. Keep normal flow easy to follow, use early returns when they simplify nesting, and explain non-obvious invariants or constraints in comments.
- Keep symbols private to their package or module by default. Introduce an export, package, interface, or shared module when a current caller needs that boundary. Share code when callers depend on the same rule or contract. Keep unrelated behaviors local even when their implementations look similar.
- Keep tests close to the owner. Put Go tests in the same directory as the implementation with an `_test.go` suffix. Follow the [testing standards](getting-started.md#-testing-standards) for when to add tests and how to organize frontend tests.

## Scope and error handling

- Implement the smallest change that meets the current requirement through the normal entry point. Reuse existing components, functions, and contracts. A refactor belongs in the same change when it is necessary to put the requested behavior in its owning layer, remove duplicated rules introduced by the change, or preserve correctness. Keep independent cleanup, formatting, hardening, and refactoring out of the diff.
- Do not add frameworks, dependencies, configuration switches, extension points, or generic abstractions without a concrete need in the current task. Review each new layer of indirection against the actual callers and behaviors it supports. Remove code made obsolete by the change once its callers and supported data paths are accounted for.
- Validate untrusted inputs at the boundary where they enter, such as an HTTP request or a file import. Enforce permissions at the appropriate boundary and keep business and data invariants with their owners. Do not add defensive checks for conditions already guaranteed by a trusted contract. Add compatibility branches only for supported clients or data with a known need, and document the conditions that require them.
- Handle errors reachable through supported inputs or dependencies. Return or translate failures with enough context for the caller to act. Preserve error identity when callers rely on it. Do not hide a failed operation behind a success response, empty value, or undocumented default. Add retries or fallbacks only for a defined recovery case. Retries must be bounded and safe for the operation's side effects.
- Preserve existing API, configuration, and stored-data behavior unless the task requires a contract change. When partial writes or overlapping operations can leave inconsistent state, define the transaction boundary, concurrency controls, or failure behavior needed to preserve consistency. Propagate cancellation for work bounded by a request or task lifetime and release owned resources on all exit paths. Verify affected older data and failure paths.

## Review checklist

Check the full diff before submitting a change. Resolve every applicable violation before handoff or merge.

- [ ] Each changed source file is in the package or module that owns its responsibility. Dependencies point toward the owner, and callers use the same implementation of shared rules.
- [ ] Each new file, exported symbol, dependency, configuration option, and abstraction has a concrete use in the current change. The diff contains only required changes.
- [ ] Validation and error handling address supported inputs and reachable failures. The change preserves required permissions, compatibility, and state consistency, and handles resource lifetimes where applicable.
- [ ] Tests or manual verification exercise the normal entry point, changed behavior, and affected failure cases. Bug fixes include regression coverage as required by the [testing standards](getting-started.md#-testing-standards). Run the applicable [validation checks](development-workflow.md#3-validate-locally).
