[简体中文](CONTRIBUTING.md) | English

# Contributing to SublinkPro

Thank you for your interest in contributing to SublinkPro! This guide will help you get started.

## Quick Start

1. **Fork and clone** the repository
2. **Set up your environment** - see [Development Guide](docs/development/getting-started.md)
3. **Create a branch** from `dev` for your changes
4. **Make your changes** following our guidelines below
5. **Test your changes** - see [Testing](#testing)
6. **Submit a pull request** to the `dev` branch

## Branch and Commit Conventions

### Branches

- `main` - Stable release branch
- `dev` - Development branch (target for PRs)
- `feature/*` - Feature branches
- `fix/*` - Bug fix branches

[Dependabot version update PRs](docs/development/getting-started.md#dependabot) also target `dev`.

### Commit Messages

Use semantic commit prefixes:

- `feat:` - New features
- `fix:` - Bug fixes
- `docs:` - Documentation changes
- `refactor:` - Code refactoring
- `test:` - Test additions or updates
- `chore:` - Build process, dependency updates, or tooling changes

Examples:
```
feat(airports): add batch subscription update support
fix(auth): enhance SSE authentication error handling
docs(i18n): update internationalization requirements
```

## Cross-Layer Synchronization

**Critical rule**: When a change affects multiple layers of the application, all impacted layers must be updated together in the same PR.

### When Backend Changes:

If your backend change affects APIs, fields, permissions, response structures, routes, or task results:

- ✅ Update frontend request layer (`webs/src/api/`)
- ✅ Update frontend views (`webs/src/views/`)
- ✅ Update documentation
- ✅ Update skill API reference (`skills/sublinkpro/reference/api.md`)

### When Frontend Changes:

If your frontend change affects API dependencies, auth behavior, field semantics, page flows, or routing:

- ✅ Verify backend implementation matches
- ✅ Update documentation if user-facing behavior changes

### When Documentation Changes:

- ✅ Update the Simplified Chinese and English versions together and list Simplified Chinese first in language links
- ✅ Keep language switches and relative links consistent

### When Configuration Changes:

- ✅ Update code, documentation, and example files together
- ✅ Update `skills/sublinkpro/reference/deploy.md` if deployment-related

## Testing

### Frontend

Run from `webs/` directory:

```bash
yarn run lint          # Required for all frontend changes
yarn run build         # Required when affecting build, routing, or assets
yarn run lint:fix      # Auto-fix linting issues
yarn run prettier      # Format code
```

### Backend

From the repository root, use `gofmt -w` on the changed Go files before running the checks below.

```bash
golangci-lint run           # Run linter
go test ./...               # Run all tests
```

### Documentation

From the repository root, run `python3 .github/scripts/check_docs.py` to check bilingual links and paths.

### Theme Changes

When modifying frontend UI colors, surfaces, or visual elements:

- ✅ Check both light and dark modes
- ✅ Check desktop and mobile views
- ✅ Check hover, active, disabled, and focus states
- ✅ See [Frontend Theme Guidelines](docs/development/frontend-theme-guidelines.md) for comprehensive rules

## Internationalization

This project maintains bilingual support (Chinese and English):

- ✅ New user-facing frontend text requires translations in both `zh-CN` and `en-US`
- ✅ Use `useTranslation()` / `Trans` components in React
- ✅ Backend responses for Web UI should include `i18nKey` + `i18nParams`
- ✅ Update both Simplified Chinese and English documentation versions

See [Internationalization Guide](docs/development/internationalization.md) for complete requirements.

## Code Quality Standards

All contributions must follow the [code standards](docs/development/code-standards.md). Complete the [review checklist](docs/development/code-standards.md#review-checklist) before opening a PR. Reviewers must require fixes for unresolved violations before merge.

### Commenting

- Add comments for complex business logic, cross-layer contracts, and non-obvious algorithms
- Comments should explain intent and constraints, not restate code
- Update comments when changing nearby code
- See [Development Guide](docs/development/getting-started.md) for detailed standards

### Testing

- Add or update tests when changing key business logic, APIs, or protocols
- Test names should describe scenario and expected outcome
- Tests must be isolated and not depend on execution order or external state
- See [Development Guide](docs/development/getting-started.md) for detailed standards

## Pull Request Process

1. **Set the PR base branch to `dev`.** The bot explains and closes PRs targeting other branches.
2. **Fill out the PR template** completely
3. **Link related issues** if applicable
4. **Verify all checks pass**:
   - Frontend: `yarn run lint` and `yarn run build`
   - Backend: `go build ./...`, `golangci-lint run`, and `go test ./...`
   - Documentation: `python3 .github/scripts/check_docs.py`
5. **Request review** from maintainers
6. **Address feedback** promptly

### PR Checks

New PRs targeting `dev` get an automatic check and a report in the PR conversation. After pushing fixes, the PR author or a repository administrator can comment `/recheck` to check the latest commit and receive a new report. A fork author can request a recheck once the automatic check has finished. See [PR automated checks](docs/development/getting-started.md#6-pr-automated-checks) for the checks and approval flow.

## Documentation Updates

When your change affects behavior visible to users or developers:

- ✅ Update relevant files in `docs/`
- ✅ Update `README.md` (Simplified Chinese) and `README.en.md` (English) when relevant
- ✅ Update feature documentation in `docs/user/features/` if applicable
- ✅ Keep the Simplified Chinese and English versions consistent

## Architecture Deep Dive

For architectural guidance and detailed contribution requirements, see [AGENTS.md](AGENTS.md), which covers:

- Project structure and boundaries
- Tech stack and mihomo integration
- Configuration rules
- Frontend-backend contracts
- High-value areas to inspect before changes

## Code of Conduct

Please read our [Code of Conduct](CODE_OF_CONDUCT.en.md) before contributing.

## Getting Help

- 📖 Read the [Development Guide](docs/development/getting-started.md)
- 🐛 Report bugs via [GitHub Issues](https://github.com/ZeroDeng01/sublinkPro/issues)
- 💬 Join discussions on [GitHub Discussions](https://github.com/ZeroDeng01/sublinkPro/discussions)
- 📱 Chat on Telegram: [SublinkPro Community](https://t.me/sublinkpro)

## License

By contributing to SublinkPro, you agree that your contributions will be licensed under the same license as the project.
