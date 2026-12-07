# Versioning Strategy

`goboot` follows [Semantic Versioning 2.0.0](https://semver.org),
with backward compatibility for the public contract within each stable major
version. The [CLI and configuration contract](./cli-config-contract.md) defines
what v1 protects and how deprecations work.

---

## 📦 Format

`MAJOR.MINOR.PATCH` — e.g., `0.4.0`, `1.0.0`, `1.2.3`

---

## Release History

The v0 series introduced the features and contracts that v1 builds on.

| Version Range | Purpose                                                        |
|---------------|----------------------------------------------------------------|
| `v0.0.x`      | Structural core: services, config, linting, testing, FS safety |
| `v0.1.x`      | CI/CD & infrastructure: pipelines, release flow, templates     |
| `v0.2.x`      | Packaging: Docker images, release artifacts                    |
| `v0.3.x`      | Template profiles and profile-aware scaffolding                |
| `v0.4.x`      | Governance: contribution workflow, CODEOWNERS, security docs   |
| `v0.5.x`      | Supply chain & security checks                                 |
| `v0.6.x`      | Benchmarking & performance                                     |
| `v0.7.x`      | Safe regeneration, ownership, and transactional apply          |
| `v0.8.x`      | Stable CLI and configuration contracts                         |
| `v0.9.x`      | Release-candidate hardening and adoption evidence              |
| `v1.0.0`+     | Stable public CLI with backward compatibility guarantees       |

## Release Rules

- Patch releases contain backward-compatible fixes.
- Minor releases add backward-compatible functionality and may announce deprecations.
- Major releases may change the public contract. Follow the documented
  deprecation and migration policy before removing supported behavior.
- Stable tags use `vX.Y.Z`. Tags such as `v1.0.0-rc.1` identify prerelease builds.

---

## 📚 See Also

- [ROADMAP.md](../ROADMAP.md)
