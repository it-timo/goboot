# GoBoot behavioral invariants

These IDs describe observable requirements across implementations. Use the
[verification matrix](TESTING.md#invariant-regression-matrix) when changing a
boundary. Keep an ID stable while its guarantee is unchanged. Record changes to
the guarantee in the relevant contract or ADR and update its tests together.

| ID | Guarantee | Required verification |
| --- | --- | --- |
| GB-001 | Project writes stay within the authorized project tree and its transaction workspace. A template path cannot redirect output to another resource. | Exercise aliases, links, type collisions and traversal. Check a sentinel outside the workspace. |
| GB-002 | Invalid root or enabled-service configuration fails before project publication. Validation leaves the target unchanged. | Compare the tree before and after malformed YAML, unknown fields and invalid service values. |
| GB-003 | Regeneration follows the selected [ownership policy](regeneration.md#policies). Under managed mode, edited or unowned collisions stop publication and unrelated files survive. | Compare contents, modes and ownership for changed, stale, edited and untracked paths. |
| GB-004 | Failed generation must report failure. If installing a candidate fails after moving the previous project, attempt restoration and surface rollback errors. | Inject commit failure, verify the previous tree and inspect diagnostics. Exercise retry separately. |
| GB-005 | Writers serialize target inspection and commit per project. Independent services respect the configured parallelism and finish before aggregate services run. | Contend on one project, count simultaneous workers and fail concurrent services. |
| GB-006 | Public CLI results, flags, YAML fields and schema compatibility follow the [published contract](cli-config-contract.md). | Check exit codes, JSON and diagnostics for valid requests, malformed input and failed output writes. |
| GB-007 | Generated output reflects the selected profile, explicit overrides, provider and enabled services. A profile alone cannot enable a service. | Compare generated paths, content, provider jobs, omitted services and repeated runs. |
| GB-008 | Release candidates must pass the [release gates](release-candidate.md) before promotion. Published assets must be independently verifiable. | Check upgrades, packaged templates, archive contents, checksums, SBOMs and release identity. |

## Scope of the guarantees

- GB-001 covers GoBoot-managed writes. Staging, the sibling lock, backup and
  candidate are expected working resources. Go tooling can use external caches
  and network access. Review [trusted inputs](threat-model.md) before running it.
- GB-003 allows deliberate replacement under `replace`. Review the dry-run
  plan before changing policy.
- GB-004 covers reported errors. A process killed between renames cannot run
  rollback code. Follow [interruption recovery](OPERATIONS.md#interrupted-generation).
- GB-005 bounds service concurrency. It gives no deadline for lock acquisition
  or guarantee of immediate cancellation. See [execution phases](performance.md).
