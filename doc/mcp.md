# Use goboot over MCP

The goboot executable can also run as a local Model Context Protocol (MCP)
server over standard input and output. Build it from this checkout:

```bash
go build -o bin/goboot ./cmd/goboot
```

Add the executable to an MCP client that supports local stdio servers. For
clients that use an `mcpServers` JSON configuration, the server entry looks
like this:

```json
{
  "mcpServers": {
    "goboot": {
      "command": "/absolute/path/to/bin/goboot",
      "args": ["mcp", "--workspace", "/absolute/path/to/workspace"]
    }
  }
}
```

Use the directory from which you would normally run goboot as the workspace.
It can be an empty directory or an existing checkout. Without `--workspace`,
the server uses its starting directory.
On Windows, use the path to `goboot.exe`.

## Tools

Start in an empty workspace by calling `goboot_init` with `{}`. The executable
contains the starter configs, templates, and editor schemas, so this works
offline from a standalone binary. The tool creates `configs/`, `templates/`,
and `schemas/`. If any of those paths already exists, it leaves it intact
and returns an error.

The other tools accept a `configPath` string such as `configs/goboot.yml`,
which is the path returned by initialization. It can be absolute or relative
to the workspace. The CLI's rules for paths inside the YAML configs also apply.

| Tool | Behavior |
| --- | --- |
| `goboot_init` | Write the starter configs, templates, and schemas without overwriting existing files |
| `goboot_validate` | Validate the root and enabled service configs without generating files |
| `goboot_plan` | Preview managed regeneration and return its file changes and conflicts |
| `goboot_generate` | Apply managed regeneration, stopping on conflicts with user edits |

The starter config generates `outputs/IntroProject`. For a new project,
edit the starter YAML to set your project name, repository URL, output path,
and service settings before generation. Validate the config and review the
plan before you apply it.
Plan and generation both skip `go mod tidy` so they can run offline. Run
`go mod tidy` separately in the generated project when dependencies are
available. Tool responses include goboot's JSON result, including structured
conflict details when generation is blocked.

Run this server with trusted configs and templates. It has the same file
access as the goboot CLI. The workspace sets the base for relative paths,
while the config can point to source and target directories elsewhere.
