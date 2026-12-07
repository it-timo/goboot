# Governance and Contribution Generation

The `base_governance` service creates deterministic repository ownership,
contribution, and security-policy files. It is optional and never changes
provider settings, permissions, branch protection, or repository visibility.

## Configuration

```yaml
sourcePath: "./templates/governance_base"
maintainers:
  - "@example-maintainer"
defaultBranch: "main"
```

Maintainers must be explicit provider handles. GitHub team handles such as
`@example-org/maintainers` and GitLab group handles are supported. Duplicate or
malformed entries fail validation instead of producing ambiguous ownership.

## Common output

Every enabled governance profile receives:

- `CODEOWNERS` with repository-wide ownership;
- `CONTRIBUTING.md` with local validation and review expectations;
- `SECURITY.md` with provider-appropriate private disclosure instructions.

GitHub points to its private reporting form. GitLab recommends a confidential
issue when available, or arranging a private channel with a CODEOWNER. These
templates do not enable provider settings or store private contact details in
scaffold configuration.

## Optional code of conduct

Set `conductContact` to generate `CODE_OF_CONDUCT.md` and link to it from
`CONTRIBUTING.md`. This works with any profile on GitHub or GitLab.

```yaml
conductContact: "conduct@example.org"
```

Use a monitored email alias or a private reporting form. The value is published
in the generated policy, so supply contact instructions that can be shared
publicly and keep credentials out of the config. Without this setting, goboot
leaves independently maintained policies alone. Removing the setting from a
project that already generated the policy follows the normal [regeneration
rules](./regeneration.md).

## Optional accessibility statement

Set `accessibility.contact` to generate `ACCESSIBILITY.md` and link to it from
`CONTRIBUTING.md`. This works with any profile on GitHub or GitLab. Add the
environments your project supports and any known barriers or workarounds.
Omitting those lists leaves the corresponding sections open for maintainers
to update as they evaluate the project.

```yaml
accessibility:
  contact: "accessibility@example.org"
  supportedEnvironments:
    - "Ubuntu and Windows terminals"
  knownLimitations:
    - "Screen reader compatibility is still being evaluated."
```

The contact is published in the generated statement. Use an issue tracker,
monitored email alias, or reporting form you can share publicly.

## Provider output

| Provider | Review template                              | Issue templates        |
| -------- | -------------------------------------------- | ---------------------- |
| GitHub   | `.github/PULL_REQUEST_TEMPLATE.md`           | GitHub issue forms     |
| GitLab   | `.gitlab/merge_request_templates/Default.md` | GitLab issue templates |

## Profile baselines

| Profile    | Generated issue workflows                                      |
| ---------- | -------------------------------------------------------------- |
| Minimal    | Bug report only                                                |
| Standard   | Bug report and feature request                                 |
| Enterprise | Standard plus controlled change request                        |
| OSS        | Standard plus documentation report and GitHub chooser policy   |

Profiles select only files owned by `base_governance`. They do not create labels,
enable private vulnerability reporting, enforce approvals, or overwrite explicit
repository settings.

## Operational boundary

Generated `CODEOWNERS` expresses intended reviewers, but enforcement still belongs
to the hosting provider. Maintainers must configure protected branches, required
approvals, and private reporting in GitHub or GitLab after repository creation.
