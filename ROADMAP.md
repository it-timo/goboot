# goboot — Project Roadmap

Deterministic scaffolding for long-lived Go repositories.

This roadmap describes goboot as a service-oriented CLI generator with explicit,
ADR-backed contracts per capability.

Priority is reproducibility and long-term maintainability over one-click convenience.

---

## Design Principles (Invariant)

- Deterministic generation (same input → same output)
- Explicit service composition via YAML
- No reflection, no hidden globals, no magic defaults
- Dockerized tooling for reproducible quality gates
- Secure filesystem model (root confinement + path validation)
- Documentation as architecture (ADR-driven design)

Generated projects are expected to be **lint-clean and test-passing on the first commit**.

---

## Released Milestones

### v0.0.0 — Bootstrap (Released)

- CLI entrypoint and flag handling
- YAML config loader
- Initial project scaffolding
- ADR framework introduced

---

### v0.0.1 — Tooling Baseline (Released)

- Dockerized linting stack (golangci-lint, yamllint, markdownlint, shellcheck, shfmt, checkmake)
- Makefile and Taskfile generation
- Pre-commit hooks (container-based)
- Base services: `baseproject`, `baselint`, `baselocal`
- Template system with strict `.tmpl` policy

---

### v0.0.2 — Testing & Validation (Released)

- `basetest` service with automatic test scaffolding
- stdlib or Ginkgo/Gomega BDD support
- ~90% coverage with race detection
- Conditional linter configuration (BDD-aware)
- Hardened filesystem model
- Internal utils/types refactor
- End-to-end validation: generated projects pass all quality gates
- 33 ADRs documenting architecture

---

### v0.1.0 — CI/CD Foundation (Released)

**Focus:** reproducible automation

- CI pipeline for goboot itself
  - lint, test, coverage
- CI scaffolding for generated projects
- Status badges (tests, coverage, lint)

---

### v0.1.1 — Structured Logging & Release Hardening (Released)

**Focus:** observability without noise

- Replace `fmt` usage with structured logging
- Configurable logging in generated projects
- ADR update for log handling
- Refreshed Go, tool, action, and Docker image versions
- Stronger config validation and generated-output guardrails
- Release checks aligned across Make, Task, pre-commit, and CI canaries

---

### v0.2.0 — Containerization

**Focus:** deployment-ready outputs

- Dockerfile templates (multi-stage)
- docker-compose for CLI-container execution
- Container build and compose validation
- Local dev parity with CI

---

### v0.2.1 — Release Automation

- GoReleaser v2 integration for goboot and generated projects
- Explicit semantic versioning through immutable `v*` Git tags
- Automated changelogs, archives, and checksum manifests
- GitHub and GitLab release jobs generated through `base_ci`
- Linux, macOS, and Windows binary distribution for AMD64 and ARM64

---

### v0.3.0 — Template Profiles

**Focus:** controlled flexibility

- Profiles: minimal / standard / enterprise / OSS
- Profile-specific lint/test baselines
- Profile-aware documentation

---

### v0.4.0 — Governance & Contribution

- Issue / PR templates
- CODEOWNERS
- SECURITY.md
- Contribution workflows

---

### v0.5.0 — Supply Chain Security (Released)

- CodeQL
- License compliance scanning
- Dependency vulnerability checks
- SBOM generation

---

### v0.6.0 — Performance & Scale (Released)

- Template rendering and atomic-file benchmarks
- 500-service config parsing benchmark
- Large-project CPU and memory profiling workflow
- Bounded parallel service execution with deterministic failure semantics
- Thread-safe CI and local registries

---

### v0.7.0 — Regeneration Safety (Released)

- Generated ownership manifest with content and mode digests
- Complete dry-run change plans
- Managed, replace, and preserve policies
- User-modification and stale-file conflict detection
- Isolated staging and rollback-capable project transactions

---

### v0.8.0 — Stable CLI & Configuration (Shipped in v0.9.0)

- Freeze the v1 CLI and YAML schema
- Configuration validation without generation
- Published schemas and editor completion
- Deprecation and migration policy
- Stable exit codes and machine-readable output
- Linux, macOS, and Windows compatibility matrix

---

### v0.9.0 — Release Candidate Hardening (Released)

- Golden-output regression suite
- Signed binaries, provenance, checksums, and release SBOM
- Installation and upgrade testing
- Documented performance limits
- Threat-model and documentation audit
- Real-repository dogfooding and v1 release candidates

---

### v0.9.1 — Dependency Refresh (Released)

- Refresh Go, Node.js, Go modules, CI tooling, and pinned images
- Sync documentation and configuration examples with the refreshed defaults

---

## In Progress

### v1.0.0 — Stable Public Release

- Release-bundled templates, starter configs, and schemas with stable service IDs
  and backward-compatible local template overrides
- Hardened documentation
- Public announcement

**Exit criteria:**

- More than 85% Go statement coverage with race detection
- No breaking changes for 6 months
- Real-world usage across multiple projects
- Performance baselines established

---

## Stable release evidence

Use the [release candidate checklist](doc/release-candidate.md) for each
candidate. Keep the existing stability, coverage and performance criteria above.
Record evidence against a specific candidate before announcing v1.

- [ ] Record the start and end revisions of the compatibility window. Review
  flag, exit code, JSON, YAML and template override changes against the
  [public contract](doc/cli-config-contract.md).
- [ ] Generate disposable projects for a CGO-backed CLI, a pure Go CLI and an
  embedded web UI. For each, save the config, first failed check if any,
  manual corrections and time to the first passing build. Use synthetic data.
- [ ] Repeat generation from the installed archive offline. Edit one managed
  file, run the dry run and confirm the conflict leaves the edit intact.
  Follow the documented upgrade path and compare the resulting tree.
- [ ] Attach the compatibility matrix, race coverage, benchmark comparison,
  archive checksums, signature verification and SBOM results to the release
  review. Reproduce any failure on the same revision before changing defaults.
- [ ] Have a fresh user follow the quickstart and upgrade instructions without
  a source checkout. Fix each undocumented prerequisite and repeat.

## Beyond 1.0

### First experiments after stabilization

Choose one experiment at a time based on repeated consumer requests. Keep
the minimal profile unchanged. Each experiment needs a generated example,
an upgrade fixture, an opt-out test and a maintenance owner.

1. **Quality checks.** Compare generated local and hosted checks on two
    consumers. Inject formatting, module and documentation failures. Require
    consistent exit behavior before extracting a reusable check.
2. **Testing and observability.** Try an optional HTTP example with readiness,
    shutdown, structured logs and service metrics. Add one disposable integration
    fixture. Demonstrate teardown after cancellation and verify that opting out
    leaves no service dependencies in the generated module.
3. **Distribution.** If two CLI consumers need Debian packages, generate an
    optional packaging example through the existing release toolchain. Verify
    install, upgrade, checksum and removal in a clean environment. Defer
    repository hosting until someone owns key management and updates.

### Longer-term options

- External service plugins
- Community templates
- `goboot doctor` (project health checks)
- Optional TUI
- Declarative init pipelines
