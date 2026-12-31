# Template Profiles

Template profiles provide named lint, test, governance, and documentation baselines without
changing goboot's explicit service composition model.

Select a profile in the root configuration:

```yaml
profile: standard
```

Supported values are `minimal`, `standard`, `enterprise`, and `oss`. If the
field is omitted, goboot uses `standard`.

## Baselines

| Profile      | Default tests    | Test command                                     | Governance                         |
| ------------ | ---------------- | ------------------------------------------------ | ---------------------------------- |
| `minimal`    | Standard library | Fast tests without race or coverage              | Bug workflow                       |
| `standard`   | Ginkgo/Gomega    | Race detection and coverage                      | Bug and feature workflows          |
| `enterprise` | Ginkgo/Gomega    | Race detection, shuffled order, coverage         | Standard plus controlled changes   |
| `oss`        | Ginkgo/Gomega    | Race detection and atomic coverage               | Standard plus documentation intake |

Go lint baselines remain a small complexity-20 set for `minimal`, a balanced
complexity-10 set for `standard` and `oss`, and a stricter complexity-8 set for
`enterprise`.

## Precedence

Profiles fill defaults and provide template baselines. Explicit service values
remain authoritative. For example, setting `useStyle: go` or a custom
`testCmd` in `base_test.yml` overrides the selected profile default.

Profiles do not enable or disable services. The root `services` list remains the
only source of service composition, preserving deterministic and auditable runs.

Generated projects contain `PROFILE.md` so the chosen baseline remains visible
after generation.

## Generated engineering guides

The bundled templates select guides from the enabled services after configuration
validation. All four profiles follow the same rules. The selected test style
includes explicit overrides. No new YAML fields are required.

| Output at the project root | Selection |
| --- | --- |
| `INVARIANTS.md` | Always with `base_project` |
| `TESTING.md` | With `base_test`, including standalone test scaffolding |
| `CONTRACTS.md` | With `base_project` and either `base_ci` or an operations boundary below |
| `OPERATIONS.md` | With `base_project` and either `base_release` or `base_docker` selecting `dockerfile` or `compose` |

A Docker ignore file alone adds no runtime guidance. For a stateful service
without these integrations, supply application-specific recovery procedures
in your own template. The bundled `CONTRACTS.md.tmpl` and
`OPERATIONS.md.tmpl` opt into service selection with a leading
`{{/* goboot:optional */ -}}` comment. Custom templates with those root names
remain unconditional without the marker.

The guides follow [manifest ownership](regeneration.md). Review the first
dry run on existing projects for name collisions. Disabling a service retires
its unchanged stale guides under managed mode. Keep project-specific edits in
your template source or review the conflict before regenerating.
