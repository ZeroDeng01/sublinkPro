---
name: doc-sync-check
description: "Documentation synchronization checklist for API, configuration, and feature changes. Invoked by post-dev-workflow when code affects documentation. Not for direct user invocation."
user-invocable: false
metadata:
  version: "1.0.0"
  author: "SublinkPro Team"
---

# Documentation Sync Check Skill

Checklist for ensuring documentation stays synchronized with code changes.

## When to use this skill

Use this skill when changes affect:
- User-visible behavior or features
- API contracts or endpoints
- Configuration options or environment variables
- Deployment or installation procedures
- Developer workflows or contribution processes
- Build or validation processes

## Core Principle

Documentation must be updated **in the same PR** as the code change. Outdated docs are a maintenance burden and user pain point.

## Prerequisites

Before running this checklist:
1. Identify which documentation files might be affected
2. Read AGENTS.md section "Documentation expectations"
3. Review CONTRIBUTING.md for documentation standards

## Quick Reference: Which Docs to Update

| Change Type | Docs to Check |
|---|---|
| User-facing feature | `README.md` + `README.en.md`, both versions under `docs/user/features/` |
| Configuration option | `docs/user/configuration.md` + `.zh-CN.md`, example configs |
| Installation/deployment | `docs/user/installation.md` + `.zh-CN.md`, `skills/sublinkpro/reference/deploy.md` |
| API endpoint | `skills/sublinkpro/reference/api.md` |
| Developer workflow | `docs/development/getting-started.md` + `.zh-CN.md`, `CONTRIBUTING.md` + `CONTRIBUTING.en.md` |
| Architecture/guidelines | `AGENTS.md` |
| New documentation | `skills/sublinkpro/reference/docs.md` (documentation map) |

## Feature Documentation Checklist

### When user-facing features change:

#### README updates
- [ ] Updated `README.md` (Simplified Chinese) if the feature overview changed
- [ ] Updated `README.en.md` (English)
- [ ] Updated feature list if new feature added
- [ ] Updated screenshots/GIFs if UI changed significantly

#### Feature docs
- [ ] Updated relevant `docs/user/features/*.md` file
- [ ] Updated corresponding `.zh-CN.md` file
- [ ] Added new feature doc if new feature (both languages)
- [ ] Updated examples and usage instructions
- [ ] Verified code samples are accurate

#### Cross-references
- [ ] Updated links from README to feature docs
- [ ] Updated internal cross-references in docs
- [ ] Added new doc to `docs/` index/TOC (if applicable)

## Configuration Documentation Checklist

### When configuration options change:

#### Configuration guide
- [ ] Updated `docs/user/configuration.md`
- [ ] Updated `docs/user/configuration.zh-CN.md`
- [ ] Documented new environment variables
- [ ] Documented new config file options
- [ ] Updated config precedence order (if changed)
- [ ] Updated default values

#### Example files
- [ ] Updated `.env.example` (if env vars changed)
- [ ] Updated `config.example.yaml` (if config file changed)
- [ ] Updated `docker-compose.example.yml` (if Docker config changed)

#### Deployment docs
- [ ] Updated `skills/sublinkpro/reference/deploy.md` if deployment-related
- [ ] Updated Docker/install instructions if needed

## API Documentation Checklist

### When API endpoints change:

#### Skill API reference
- [ ] Updated `skills/sublinkpro/reference/api.md`
- [ ] Documented new endpoints
- [ ] Updated changed endpoints
- [ ] Marked deprecated endpoints
- [ ] Updated request/response examples
- [ ] Updated error codes and messages
- [ ] Updated authentication requirements

#### Skill workflows
- [ ] Updated `skills/sublinkpro/SKILL.md` if workflow affected
- [ ] Updated usage examples
- [ ] Updated error handling examples

#### Skill README
- [ ] Updated `skills/sublinkpro/README.md` if needed
- [ ] Updated `skills/sublinkpro/README.en.md`

## Installation/Deployment Documentation Checklist

### When installation or deployment changes:

#### Installation guide
- [ ] Updated `docs/user/installation.md`
- [ ] Updated `docs/user/installation.zh-CN.md`
- [ ] Updated Docker installation steps
- [ ] Updated docker-compose instructions
- [ ] Updated one-line script instructions
- [ ] Updated update/upgrade instructions

#### Deployment guide
- [ ] Updated `skills/sublinkpro/reference/deploy.md`
- [ ] Updated environment variable setup
- [ ] Updated port mappings
- [ ] Updated volume mounts
- [ ] Updated default credentials
- [ ] Updated security recommendations

#### Build process
- [ ] Updated production build instructions (if changed)
- [ ] Updated CI/CD documentation (if changed)

## Developer Documentation Checklist

### When developer workflows change:

#### Development guide
- [ ] Updated `docs/development/getting-started.md`
- [ ] Updated `docs/development/getting-started.zh-CN.md`
- [ ] Updated local setup instructions
- [ ] Updated validation commands
- [ ] Updated testing instructions
- [ ] Updated protocol extension guide (if protocol system changed)

#### Contributing guide
- [ ] Updated `CONTRIBUTING.md`
- [ ] Updated `CONTRIBUTING.en.md`
- [ ] Updated branch conventions
- [ ] Updated PR process
- [ ] Updated testing requirements

#### Architecture guide
- [ ] Updated `AGENTS.md` if architectural boundaries changed
- [ ] Updated project structure documentation
- [ ] Updated cross-layer sync requirements (if changed)

#### Theme/i18n guidelines
- [ ] Updated `docs/development/frontend-theme-guidelines.md` + `.zh-CN.md` (if theme rules changed)
- [ ] Updated `docs/development/internationalization.md` + `.zh-CN.md` (if i18n rules changed)

## Bilingual Documentation Checklist

### For every documentation change:

#### Both languages
- [ ] Updated both Simplified Chinese and English versions
- [ ] Used `.md` for Simplified Chinese entry points and `.en.md` for their English versions
- [ ] Used `.zh-CN.md` and `.md` for Simplified Chinese and English detailed guides
- [ ] Content semantically equivalent (not just machine-translated)
- [ ] Examples work in both language contexts

#### Language switches
- [ ] Language switch links at top of document work
- [ ] Listed Simplified Chinese first and linked to the other language in both versions

#### Internal links
- [ ] Relative links work in both language files
- [ ] Cross-references point to correct language variants
- [ ] No broken links in either version

## Documentation Map Updates

### When documentation structure changes:

#### Adding new docs
- [ ] Added new doc path to `skills/sublinkpro/reference/docs.md`
- [ ] Added description/topic in the documentation map
- [ ] Added both English and Chinese variants to map

#### Renaming/moving docs
- [ ] Updated path in `skills/sublinkpro/reference/docs.md`
- [ ] Updated all references in other docs
- [ ] Verified old paths return 404 (on GitHub)

#### Removing docs
- [ ] Removed from `skills/sublinkpro/reference/docs.md`
- [ ] Checked for incoming links from other docs
- [ ] Redirected or updated incoming links

## Code Examples in Documentation

### When documenting code:

#### Accuracy
- [ ] Code examples actually work
- [ ] Commands match what exists in repo
- [ ] File paths are correct
- [ ] Configuration examples are valid

#### Completeness
- [ ] Required context is provided
- [ ] Output examples are realistic
- [ ] Error handling shown where relevant

#### Maintenance
- [ ] Examples use current API
- [ ] Examples use current configuration format
- [ ] Examples reflect current project structure

## Common Documentation Files

### Project-level
- `README.md` / `README.en.md` - Project overview
- `CONTRIBUTING.md` / `CONTRIBUTING.en.md` - How to contribute
- `CODE_OF_CONDUCT.md` / `CODE_OF_CONDUCT.en.md` - Community standards
- `SECURITY.md` / `SECURITY.en.md` - Security policy
- `AGENTS.md` - AI agent architectural guide

### Core documentation
- `docs/user/installation.md` / `.zh-CN.md` - Installation guide
- `docs/user/configuration.md` / `.zh-CN.md` - Configuration reference
- `docs/development/getting-started.md` / `.zh-CN.md` - Developer guide
- `docs/development/internationalization.md` / `.zh-CN.md` - i18n guidelines
- `docs/development/frontend-theme-guidelines.md` / `.zh-CN.md` - Theme adaptation rules

### Feature documentation
- `docs/user/features/*.md` / `.zh-CN.md` - Feature-specific guides
- `docs/user/features/script-support.md` / `.zh-CN.md` - Script support documentation

### Skill documentation
- `skills/sublinkpro/SKILL.md` - Skill definition
- `skills/sublinkpro/README.md` / `skills/sublinkpro/README.en.md` - Skill overview
- `skills/sublinkpro/reference/api.md` - API reference
- `skills/sublinkpro/reference/deploy.md` - Deployment guide
- `skills/sublinkpro/reference/docs.md` - Documentation map

## Verification Checklist

### Before committing:

#### Link checking
- [ ] All internal links work (test by clicking in preview)
- [ ] No broken references to code files
- [ ] No references to removed/renamed files
- [ ] Language switch links work

#### Formatting
- [ ] Markdown renders correctly
- [ ] Code blocks have correct syntax highlighting
- [ ] Tables render properly
- [ ] Lists and indentation correct

#### Consistency
- [ ] Both language versions have same structure
- [ ] Terminology consistent across docs
- [ ] Examples match actual codebase
- [ ] Commands match repo's actual commands

## When Only Documentation Changed

### Pure documentation commits:

#### No build required
- ✅ No need to run `yarn run lint` or `yarn run build`
- ✅ No need to run Go validation

#### Manual verification required
- [ ] Links work
- [ ] Both languages updated
- [ ] Command examples accurate
- [ ] No conflicts with AGENTS.md cross-layer rules

## Documentation Anti-Patterns

Avoid these common mistakes:

- ❌ Documenting commands that don't exist (`yarn test` when no test script)
- ❌ Only updating English docs
- ❌ Describing old behavior after code changed
- ❌ Copy-pasting from generic templates without adapting
- ❌ Leaving broken links
- ❌ Documenting "future features" not yet implemented
- ❌ Outdated screenshots showing old UI

## Delivery Requirements

Before marking documentation changes complete:

1. **Bilingual verification**: Both Simplified Chinese and English versions updated
2. **Link verification**: All links tested and working
3. **Accuracy verification**: Examples/commands tested
4. **Consistency verification**: No conflicts with code behavior

## Exit Criteria

✅ Can exit when:
- All affected documentation files updated
- Both English and Chinese versions synchronized
- Links verified
- Examples tested
- Code behavior matches documentation

❌ Cannot exit when:
- Only one language updated
- Documentation still describes old behavior
- Broken links remain
- Examples are inaccurate
- New documentation not added to map
