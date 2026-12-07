# Release Automation

`goboot` and projects generated with `base_release` use GoReleaser v2 for
tag-driven binary releases. Version calculation is deliberately explicit: the
Git tag is the release version. The automation does not guess the next version
or commit version bumps to the repository.

## Generated Output

The service writes:

- `.goreleaser.yml` with reproducible build targets, archives, checksums, and
  changelog rules
- `RELEASE.md` with the project release procedure
- a provider job registered with `base_ci` as either
  `.github/workflows/release.yml` or `.gitlab/ci/release.yml`

Linux, macOS, and Windows binaries are built for AMD64 and ARM64. Release notes
are derived from Git history, and GoReleaser publishes a SHA-256 checksum manifest.

The goboot repository’s GitHub release also publishes archive SBOMs and
build-provenance attestations. Its binaries and checksum manifest receive
keyless Sigstore bundles.

## Creating a Release

Run the normal release gates, create an annotated semantic-version tag, and
push the tag. Replace the example version with the intended release version.

```bash
make release_check
tag=v1.0.0
git tag -a "${tag}" -m "Release ${tag}"
git push origin "${tag}"
```

GitHub publishes through the repository `GITHUB_TOKEN`. GitLab requires a
masked `GITLAB_TOKEN` with API permission for GoReleaser publishing.

Test the configuration without publishing:

```bash
goreleaser check
goreleaser release --snapshot --clean
```

Snapshot acceptance, installation, upgrade, and dogfood procedures are defined
in [`release-candidate.md`](./release-candidate.md). Snapshot builds skip signing
because pull requests do not receive release identity; real tag releases require
OIDC signing and attestation permissions.

After downloading a goboot release from GitHub, verify the checksum bundle and
provenance:

```bash
tag=VERSION # Replace VERSION with the downloaded release tag, including the leading v.
cosign verify-blob \
  --certificate-identity "https://github.com/it-timo/goboot/.github/workflows/release.yml@refs/tags/${tag}" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --bundle checksums.txt.sigstore.json \
  checksums.txt
gh attestation verify goboot_VERSION_linux_amd64.tar.gz -R it-timo/goboot
sha256sum --check checksums.txt
```

Tags are immutable release inputs. Correct mistakes with a new patch version;
do not replace a published tag.
