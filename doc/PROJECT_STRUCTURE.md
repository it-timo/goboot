# 📁 Project Structure — `goboot` (v0.9.0)

This document reflects the current repository structure for `goboot` at `v0.9.0`.
It documents what exists now; planned additions live in [`ROADMAP.md`](../ROADMAP.md).

## ✅ Implemented Directories and Files

### `/cmd/`

- `cmd/goboot/main.go` — CLI entry point

### `/pkg/`

- `pkg/baseproject/` — Base project scaffolding service
- `pkg/baselint/` — Lint configuration service (dockerized linters)
- `pkg/baselocal/` — Local development scripts service
- `pkg/basetest/` — Testing scaffold service (Ginkgo/Gomega suites and helpers)
- `pkg/baseci/` — CI scaffolding service (GitLab/GitHub generation with policy modes)
- `pkg/basedocker/` — CLI containerization service (Dockerfile, compose, dockerignore)
- `pkg/baserelease/` — GoReleaser and provider release automation service
- `pkg/basegovernance/` — Ownership, contribution, and security-policy service
- `pkg/basesupplychain/` — Dependency policy, vulnerability, and SBOM service
- `pkg/config/` — Config types and loading logic
- `pkg/goboot/` — Core execution engine
- `pkg/goboottypes/` — Shared constants and interfaces (service IDs, linter definitions, etc.)
- `pkg/gobootutils/` — Path/FS safety, template helpers, secure root handling
- `pkg/regeneration/` — Ownership manifests, change planning, and transactional apply

### `/configs/`

- `goboot.yml` — Main config entry point
- `base_project.yml` — Base project service config
- `base_lint.yml` — Lint service config (dockerized linters incl. shellcheck/shfmt/editorconfig-checker)
- `base_local.yml` — Local scripts config
- `base_test.yml` — Test scaffold config
- `base_logger.yml` — Logger scaffold settings config
- `base_ci.yml` — CI scaffold config
- `base_docker.yml` — Docker scaffold config
- `base_release.yml` — Release automation config
- `base_governance.yml` — Maintainer ownership and contribution-policy config
- `base_supplychain.yml` — Supply-chain scanner versions and license policy

### `/schemas/`

- `goboot.schema.json` — Root YAML contract
- `base_*.schema.json` — Built-in service YAML contracts and editor completion

### `/templates/`

- `project_base/` — Project scaffolding templates
- `lint_base/` — Lint configuration templates (golangci-lint, yamllint, checkmake, markdownlint, shellcheck, shfmt, editorconfig-checker)
- `local_base/` — Local helper scripts/templates
- `test_base/` — Testing templates (suite bootstrap, utils, sample specs)
- `ci_base/` — CI templates (GitLab and GitHub providers)
- `docker_base/` — Dockerfile, compose, and dockerignore templates
- `release_base/` — GoReleaser and release guide templates
- `governance_base/` — Common and provider-native governance templates
- `supplychain_base/` — Generated supply-chain policy documentation

### `/doc/adr/`

- ADRs (architecture decision records) for key technical choices  
  Example: config structure, service registry, no reflection, etc.

### `/doc/img/` and `/doc/diagram/`

- Visual documentation (Draw.io `.drawio` files and `.png` exports)

### `/.github/`

- GitHub workflow, issue, pull request, and sponsor metadata
- Container workflow for building and smoke-testing the `goboot` image
- Release workflow for tag-driven binary distribution
- Security workflow for CodeQL, dependency policy, and SBOM generation
- Performance workflow for pull-request benchmark evidence
- Linux, macOS, and Windows compatibility workflow
- Release-candidate installation, upgrade, dogfood, archive, and SBOM workflow

### `/scripts/`

- `verify_dogfood.sh` — repeat generation from the real committed configuration
- `verify_install_upgrade.sh` — baseline binary replacement acceptance
- `verify_release_artifacts.sh` — checksum, SBOM, extraction, and binary smoke gate
- `verify_docs.sh` — release-candidate documentation coverage audit
- Developer and verification scripts (`lint.sh`, `test.sh`, `verify_introproject.sh`,
  `verify_ci_canary.sh`)

### `/testdata/golden/`

- `base_project.paths` — reviewed generated-output shape contract

### Tests

- BDD test suites (Ginkgo/Gomega) co-located with packages, covering services, utilities, and secure FS handling
- Co-located Go benchmarks for templates, config parsing, and service execution
- Testing guide at [`doc/TESTING.md`](./TESTING.md)

### Top-Level Files

- `README.md` — Project description and purpose
- `ROADMAP.md` — Versioned goals and features
- `doc/VERSIONING.md` — Semantic version strategy
- `doc/WORKFLOW.md` — Project lifecycle & contributor expectations
- `doc/TESTING.md` — Testing philosophy, commands, and coverage notes
- `CONTRIBUTING.md`, `SECURITY.md`, `CODEOWNERS` — Repository governance contracts
- `LICENSE`, `NOTICE` — Legal OSS declarations
- `.editorconfig`, `.gitignore`, `.gitattributes` — Development consistency
- `Dockerfile`, `.dockerignore` — Container image definition for the `goboot` CLI
- `.goreleaser.yml` — Cross-platform binary release definition
- `.nvmrc` — Tooling hints
- `go.mod`, `go.sum` — Go module metadata
- **`Makefile` — Common developer tasks**
- **`Taskfile.yml` — Task runner configuration**
- **`.golangci.yml` — Go linting configuration**
- **`.markdownlint.yml` — Markdown linting configuration**
- **`.yamllint.yml` — YAML linting configuration**
- **`.shellcheckrc` — Shell lint configuration**
- **`.pre-commit-config.yaml` — Optional pre-commit hooks metadata**
- **`.version` — Current project version**

---

## 🔜 Not Yet Present (Planned in Later Versions)

These directories are **not yet introduced** but are part of the intended long-term structure.  
See [`ROADMAP.md`](../ROADMAP.md) for targeted milestones.

- `test/` — Additional integration/e2e harnesses
- `benchmarks/` — Performance regression tracking

---

## 🔄 Philosophy

This structure is:

- ✅ **Minimal by default**
- ✅ **Expanded only when needed**
- ✅ **Documented at every versioned step**

`goboot` aims to remain **predictable**, **clear**, and **scalable**,
without overwhelming new contributors or hiding logic behind automation.

---

_Last updated: v0.9.0 — matches real files in the repository._
