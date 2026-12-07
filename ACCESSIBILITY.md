# Accessibility

We want people with disabilities and people who use assistive technology to
be able to run goboot, follow its documentation, and contribute. This
statement covers the goboot CLI and its project documentation.

## What we prioritize

- Keep validation, generation, and dry runs operable from a keyboard.
- Express errors and conflicts in text. Keep JSON output available for
  automation, with logs on stderr.
- Use clear headings, descriptive links, and text alternatives for images
  and diagrams that convey information.

When changing terminal output or documentation, review the result as plain
text and describe any accessibility checks in your pull request.

## Supported environments

The compatibility workflow builds the CLI on Linux, macOS, and Windows and
tests portable configuration and regeneration behavior. Goboot runs in a
terminal and offers human-readable and JSON output. Project documentation is
available as Markdown in the repository.

## Known limitations

- The compatibility workflow does not test specific screen readers, terminal
  emulators, or browser and assistive-technology combinations.
- Some terminal output can be verbose. Use `--log-level error` to reduce
  logging and `--output json` when you need structured results.
- GitHub's documentation and issue interfaces are hosted by GitHub.
  Generated projects choose their own interfaces and accessibility support.

## Report an accessibility barrier

Use the [goboot issue chooser](https://github.com/it-timo/goboot/issues/new/choose).
Choose a bug report for CLI or generated-output problems and a documentation
report for problems with the docs.

Tell us what you were trying to do and what got in the way. A command or page
link and your OS, terminal or browser, and assistive technology can help if
you are comfortable sharing them. Screenshots, recordings, and disability
disclosure are optional. Remove secrets and personal information from logs
before sharing them.

Maintainers use reports to understand the impact, track fixes, and share
workarounds where available.
