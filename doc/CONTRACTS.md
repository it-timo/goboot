# GoBoot interface contracts

Start with the authoritative source for the affected boundary. Follow the
implementation link to trace the request, then use the [test matrix](TESTING.md#invariant-regression-matrix)
to verify the observable result.

| Boundary | Authoritative source | Implementation |
| --- | --- | --- |
| Flags, exit status, JSON | [CLI contract](cli-config-contract.md), [ADR-042](adr/adr-042-stable-cli-config-contract.md) | [CLI](../cmd/goboot/main.go), [output](../cmd/goboot/contract.go) |
| YAML configuration | [Schemas](../schemas/README.md), [ADR-010](adr/adr-010-config-safety.md), [ADR-012](adr/adr-012-config-validation.md) | [Loader](../pkg/config/goboot.go), [registration](../pkg/config/manager.go) |
| Template evaluation and naming | [ADR-014](adr/adr-014-template-engine.md), [ADR-030](adr/adr-030-template-suffix-policy.md) | [Renderer](../pkg/gobootutils/template.go), [project walker](../pkg/baseproject/baseProject.go) |
| Filesystem containment | [ADR-015](adr/adr-015-secure-root-output-model.md), [threat model](threat-model.md) | [Root helpers](../pkg/gobootutils/utils.go) |
| Ownership, locking and replacement | [Regeneration](regeneration.md), [ADR-041](adr/adr-041-manifest-based-regeneration.md) | [Planner](../pkg/regeneration/planner.go), [transaction](../pkg/regeneration/transaction.go), [lock](../pkg/regeneration/project_lock.go) |
| MCP workspace and tools | [MCP guide](mcp.md) | [Server](../cmd/goboot/mcp.go) |
| Service lifecycle | [ADR-017](adr/adr-017-service-model.md), [ADR-018](adr/adr-018-service-registration.md), [ADR-019](adr/adr-019-execution-matching.md), [ADR-040](adr/adr-040-bounded-parallel-generation.md) | [Service manager](../pkg/goboot/service.go) |
| Profiles and document selection | [Profiles](profiles.md), [ADR-037](adr/adr-037-explicit-template-profiles.md) | [Project settings](../pkg/config/baseProject.go), [test scaffolding](../pkg/basetest/baseTest.go) |
| CI providers | [CI policy](ci.md), [ADR-033](adr/adr-033-ci-policy-and-provider-layout.md) | [CI generator](../pkg/baseci/baseCI.go), [provider templates](../templates/ci_base/) |
| Release acceptance | [Candidate gates](release-candidate.md), [ADR-043](adr/adr-043-release-candidate-gates.md) | [Artifact verifier](../scripts/verify_release_artifacts.sh) |
