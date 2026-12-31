# Operating GoBoot

## Before generation

1. Follow the [quickstart](quickstart.md) for a release bundle or source build.
    Keep the executable, configuration, templates and schemas from the same
    release together. For source builds check the Go version in [go.mod](../go.mod).
2. Use a trusted workspace. The account needs read access to config and
    template sources, temporary space, and permission to create, copy and
    rename entries in the target parent. Allow space for both trees during
    replacement. Keep the shell outside the project being replaced.
3. From the bundle or checkout root, check the selected configuration and plan.

```bash
./goboot --version
./goboot --config ./configs/goboot.yml --validate
./goboot --config ./configs/goboot.yml --dry-run
```

Dry runs can invoke Go tooling. For offline use add `--skip-go-mod-tidy` to
both preview and generation. Resolve dependencies before building the output.
For MCP deployments also check the [workspace boundary](mcp.md).

## Conflicts and contention

Keep the project's `.goboot-manifest.yml` under version control. Review
[collision policies](regeneration.md#policies) before resolving a conflict.
Save local work, compare it with a fresh generation in a separate target,
then reconcile the template or explicitly choose what to preserve.
Preview again before applying. Treat `replace` as destructive.

The [project lock](regeneration.md#transaction-lifecycle) lives beside the
target. Its presence alone does not indicate a stuck process. Leave it in
place. Check for an active writer before retrying. Reducing
[parallelism](performance.md) limits independent services within one run.

## Interrupted generation

1. Stop other writers and preserve diagnostics. Copy the target, any sibling
    candidate and backup, including hidden files, to a safe location before
    making changes. Do not select a tree by modification time alone.
2. Check the target against the last known-good project, its manifest and
    any uncommitted edits. A missing target can indicate interruption between
    the two renames. If rollback failed, retain the backup for inspection.
3. With exclusive access, restore a verified complete tree to the original
    path if needed. If ownership or local edits are uncertain, reconcile copies
    first. Never regenerate over the only surviving copy.
4. Repeat validation and dry run. Apply the reviewed plan, check the resulting
    diff and run the generated project's tests before retiring recovery copies.

## Upgrades and release failures

Keep the previous bundle and a project snapshot until the upgrade passes
the [compatibility checks](cli-config-contract.md) and a reviewed regeneration.
On an unexpected diff, stop and compare both bundles against separate copies.
Restore the previous bundle and matching project state if rolling back.

[Release acceptance](release-candidate.md) covers Linux, macOS and Windows
archives for AMD64 and ARM64. Record the OS, architecture and actual commands
run for each candidate. Archive creation alone provides no runtime evidence.
If verification fails, stop promotion, preserve logs and digests, and validate
the release identity and checksums from a fresh download. Use the previous
verified release while investigating. Follow [release procedures](releasing.md)
for a correction.
