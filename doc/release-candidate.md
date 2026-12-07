# Release-Candidate Acceptance

This process verifies goboot releases against the public CLI and configuration
contracts. It exercises installation, upgrade, generation, and artifact
verification before publishing a stable tag.

## Pull-request gate

The `Release Candidate` workflow runs on every pull request and requires:

1. A current candidate binary built with the repository's pinned Go version.
2. Replacement of a binary built from the pull request base revision.
3. Successful `--version`, `--help`, and JSON configuration validation after
    replacement, plus a managed regeneration check for user edits.
4. Two complete generations from the committed goboot configuration with
    byte-identical outputs.
5. A GoReleaser snapshot for every supported OS and architecture.
6. Valid SHA-256 checksums, archive extraction, executable smoke tests, and an
    SBOM for each release archive. The extracted Linux bundle must also generate
    a project offline using the packaged templates and configs.
7. A documentation audit covering the public CLI, performance, regeneration,
    release, supply-chain, and threat-model contracts with no stale status claim.

The normal test workflow also compares base-project output paths with the
checked-in `testdata/golden/base_project.paths` contract. Intentional output
shape changes must update that file in the same pull request.

## Release assets

Tag releases publish Linux, macOS, and Windows archives for AMD64 and ARM64.
GoReleaser generates SHA-256 checksums and archive SBOMs, signs binaries and the
checksum manifest through keyless Sigstore identities, and GitHub records build
provenance attestations for the published assets.

Verify a checksum signature and GitHub provenance after downloading an asset:

```bash
tag=VERSION # Replace VERSION with the downloaded release tag, including the leading v.
cosign verify-blob \
  --certificate-identity "https://github.com/it-timo/goboot/.github/workflows/release.yml@refs/tags/${tag}" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --bundle checksums.txt.sigstore.json \
  checksums.txt
gh attestation verify goboot_VERSION_linux_amd64.tar.gz -R it-timo/goboot
```

Consumers must still compare the archive digest with `checksums.txt`. A valid
signature identifies the release workflow; it does not replace vulnerability
assessment or local policy.

## Release candidate sequence

Candidate tags use `vX.Y.Z-rc.N`, such as `v1.0.0-rc.1`. GoReleaser marks semantic-version prerelease
tags as prereleases automatically. For every candidate:

- run the full branch-protection suite and release-candidate workflow;
- review golden-output changes and the threat model;
- install one archive on a clean supported host;
- upgrade one existing installation;
- verify checksums, Sigstore bundles, provenance, and SBOM presence;
- record dogfood or external-repository feedback in the release notes.

Publish the stable tag once release-blocking defects are resolved.
Correct a published candidate with a new `rc.N`; never replace its tag or assets.

## Scope of verification

The acceptance suite tests repository-controlled configurations and supported
release targets. Compatibility history and multi-project adoption are tracked
separately in the [roadmap](../ROADMAP.md).
