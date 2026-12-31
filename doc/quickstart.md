# Quickstart (No Code Reading Required)

This guide is for first-time users who want to run `goboot` and inspect generated output.

## Generate from a release bundle

Starting with v1.0, release archives include the matching `configs/`, `templates/`, and
`schemas/` directories. Extract the archive for your platform and open a terminal in the
extracted directory. Keep those directories together with the executable.

```bash
./goboot --config ./configs/goboot.yml --validate
./goboot --config ./configs/goboot.yml --skip-go-mod-tidy
```

On Windows, run `.\goboot.exe` and pass the same flags. The example writes
`outputs/IntroProject` under the extracted directory. The generation command
above runs offline. Run `go mod tidy` in the generated project when dependencies
are available.

Edit `targetPath`, `projectName`, and `repoUrl` in `configs/goboot.yml` to
start your own project. Service configs can still point `sourcePath` at a
custom template directory.

## Generate from a source checkout

### 1. Pick a target directory

Example:

```bash
mkdir -p /tmp/goboot-demo
```

### 2. Use the provided configs as a baseline

Start from:

- `configs/goboot.yml`
- `configs/base_project.yml`
- `configs/base_lint.yml`
- `configs/base_test.yml`
- `configs/base_logger.yml`
- `configs/base_docker.yml`
- `configs/base_release.yml`
- `configs/base_governance.yml`
- `configs/base_supplychain.yml`
- `configs/base_local.yml`
- `configs/base_ci.yml`

Set in `configs/goboot.yml`:

- `projectName: "IntroProject"`
- `repoUrl: "https://github.com/projects"`
- `gitProvider: "gitlab"`
- `targetPath: "/tmp/goboot-demo"`
- `profile: "standard"`
- `parallelism: 4` for bounded concurrent service generation, or `1` for serial execution
- `regenerationPolicy: "managed"` to protect existing user-modified files

### 3. Run goboot

```bash
go run ./cmd/goboot --config ./configs/goboot.yml
```

Validate the root file and every enabled service config without generating:

```bash
go run ./cmd/goboot --config ./configs/goboot.yml --validate
```

For CI or editor automation, request one JSON object on stdout:

```bash
go run ./cmd/goboot --config ./configs/goboot.yml --validate --output json
```

### 4. Check expected output

If `projectName` is `IntroProject` and `targetPath` is `/tmp/goboot-demo`, expect:

- `/tmp/goboot-demo/IntroProject/go.mod`
- `/tmp/goboot-demo/IntroProject/README.md`
- `/tmp/goboot-demo/IntroProject/PROFILE.md`
- `/tmp/goboot-demo/IntroProject/Makefile` (when `base_local` enabled)
- `/tmp/goboot-demo/IntroProject/scripts/lint.sh` (when `base_local` + lint registration enabled)
- `/tmp/goboot-demo/IntroProject/.golangci.yml` (when `base_lint` enabled)
- logger-aware CLI/service wiring for `slog` or `zerolog` (when `base_logger` enabled)
- `/tmp/goboot-demo/IntroProject/Dockerfile` and
  `/tmp/goboot-demo/IntroProject/docker-compose.yml` (when `base_docker` enabled)
- `/tmp/goboot-demo/IntroProject/.github/workflows/*.yml` or
  `/tmp/goboot-demo/IntroProject/.gitlab-ci.yml` (when `base_ci` enabled)
- `/tmp/goboot-demo/IntroProject/CODEOWNERS`, `CONTRIBUTING.md`, and
  provider-native contribution templates (when `base_governance` enabled)
- `/tmp/goboot-demo/IntroProject/SUPPLY_CHAIN.md` and a provider-native
  `security.yml` pipeline (when `base_supplychain` and `base_ci` are enabled)

`base_logger` does not overwrite project files directly. It provides validated logger
settings to `base_project`, which owns the generated runtime code.

`base_docker` packages the generated CLI-style application. It does not assume
the project is a network service, so compose port mappings are empty by default.

`base_governance` writes policy files only. Provider-side branch protection,
approval enforcement, and private vulnerability reporting remain administrator settings.

`base_supplychain` registers CI controls with `base_ci`. GitHub includes CodeQL;
GitLab receives the portable vulnerability, license, and SBOM controls.

`parallelism` affects only independent services. Project initialization remains
first, and aggregate CI/local rendering remains last. Omit it to retain serial
execution.

### 5. Iterate safely

Preview changes before regenerating:

```bash
go run ./cmd/goboot --config ./configs/goboot.yml --dry-run
```

Change one config at a time, preview, regenerate, and diff output.

Suggested loop:

1. edit one config field
2. run with `--dry-run` and resolve any conflicts
3. run `go run ./cmd/goboot --config ...`
4. inspect generated files and `.goboot-manifest.yml`
5. run generated project checks (`make lint`, `make test`, and
    `make container-check` when Docker is enabled)

Commit `.goboot-manifest.yml`; it records which exact file versions goboot may
safely update on the next managed run. See [`regeneration.md`](./regeneration.md)
before using the destructive `replace` policy.
