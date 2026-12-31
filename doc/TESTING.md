# Testing Guide for goboot

This guide describes testing approach, structure, and quality gates for goboot.

goboot uses **Ginkgo v2** and **Gomega** for BDD-style tests across packages.

## Coverage Targets

The project reports coverage during local and CI test runs and enforces the
root overall threshold in Make, Task, script, GitHub, and GitLab test paths:

- **Overall project coverage gate**: >=80%
- **Critical services target** (`baseproject`, `config`, `goboot`): >90%
- **Helpers & Utils target**: >85%
- **All tests**: Must pass with `-race` enabled

Package-level thresholds remain targets until the critical-service baseline is
high enough to enforce without encouraging low-value tests.

## Running Tests

### Quick Start

```bash
# Run all tests (race + coverage, filtered to real packages)
make test

# Using go-task (if installed)
task test
```

`make test` and `task test` use `go list ./...` and intentionally exclude
`/test/noauto` and `/templates`.

### Detailed Commands

```bash
# Run all package tests directly (no filters)
go test ./...

# Run tests with coverage
go test -cover ./...

# Generate coverage profile
go test -cover -coverprofile=coverage.out ./...
go tool cover -func=coverage.out

# View HTML coverage report
go tool cover -html=coverage.out
```

Performance checks and repeatable profiles are documented in
[`performance.md`](./performance.md). The common entry points are:

```bash
make benchmark
make profile_generation BENCH_TIME=3s
```

### Running Specific Package Tests

```bash
# Test gobootutils package
go test -v ./pkg/gobootutils

# Test goboottypes package
go test -v ./pkg/goboottypes

# Test config package
go test -v ./pkg/config
```

### Updating Generated Output Assertions (E2E)

`cmd/goboot/main_e2e_test.go` contains deterministic shape/content assertions for
selected generated outputs.

Update them only when output changes are intentional.

```bash
# Run the relevant E2E specs and review failing output assertions
go test ./cmd/goboot -ginkgo.focus "scaffolds a full project|supports go-style tests|generates deterministic output"

# After updating expected shape/content assertions, verify everything
go test ./...
make lint
```

Rules:

- Confirm the changed generated files match the intended contract/policy changes.
- Keep deterministic assertions focused on stable, high-signal generated files.
- Update `testdata/golden/base_project.paths` only after reviewing every added or
  removed output path.

### Release-Candidate and Dogfood Gates

`make verify_dogfood` builds goboot from the real committed configuration twice
and compares every generated file digest. `make verify_install_upgrade` builds a
baseline revision, replaces that installed binary with the candidate, and runs
version, help, and validation checks. It also confirms that managed regeneration
preserves a user-edited file while reporting a conflict.

The `Release Candidate` workflow also builds GoReleaser snapshots, validates
checksums and SBOM coverage, and runs an offline generation from an extracted
Linux archive with its bundled configs and templates. See
[`release-candidate.md`](./release-candidate.md) for the complete acceptance contract.

### Generated Project Matrix

`make verify_intro` regenerates representative Intro projects and validates them as
real generated repositories in a temporary output directory. The matrix currently
covers:

- Ginkgo tests + `slog` + GitLab CI
- stdlib Go tests + `slog` + GitLab CI
- Ginkgo tests + `zerolog` + GitLab CI
- stdlib Go tests + `zerolog` + GitLab CI
- stdlib Go tests + `slog` + GitHub CI

Each generated project runs its own `make test`, `make lint`, `make
container-check`, `task test`, `task lint`, `task container-check`,
`scripts/test.sh`, and `scripts/lint.sh` when the corresponding services are
enabled. That wrapper repetition is intentional: it proves that the generated
Makefile, Taskfile, and scripts stay aligned. The verifier also checks
provider-specific CI files, container CI files, test style, and logger
implementation.

Docker is required for the container matrix. Generated `container-check`
validates compose configuration, builds the image, and smoke-runs the generated
CLI help path.

Generated project tests are scaffold smoke tests. They prove the generated
repository compiles and its own commands run; domain-specific behavior belongs
to the application that is built on top of the scaffold.

## Test Organization

### Suite Structure

Each package follows this structure:

``` bash
pkg/
└── packagename/
    ├── packagename.go
    ├── packagename_suite_test.go  # Ginkgo suite bootstrap
    └── packagename_test.go        # Test specs
```

### Test Naming Conventions

We follow BDD-style naming with Ginkgo's `Describe`, `Context`, and `It` blocks:

```go
Describe("FunctionName", func() {
    Context("when specific condition", func() {
        It("does expected behavior", func() {
            // Test implementation
        })
    })
})
```

## Package Test Coverage

### pkg/gobootutils

Tests filesystem operations, templates, and path utilities:

- ✅ `EnsureDir` - Directory creation with path escape prevention
- ✅ `ComparePaths` - Path comparison and normalization
- ✅ `CreateRootDir` - Root directory creation
- ✅ `CloseFileWithErr` - Safe file closing
- ✅ `ExecuteTemplateText` - Template rendering
- ✅ `RenderTemplateToFile` - File template rendering

**Security**: Includes tests for path traversal prevention (`../` attacks)

### pkg/goboottypes

Tests constants and type definitions:

- ✅ Default linter commands validation
- ✅ Linter identifiers naming
- ✅ Script names and conventions
- ✅ Service name conventions
- ✅ File permission constants

### pkg/config

Tests configuration management:

- ✅ Manager initialization
- ✅ Service registration and retrieval
- ✅ Registrar management
- ✅ Unregistration operations
- ✅ ServiceConfigMeta operations
- ✅ Loader and validator logic (full coverage)

## Writing New Tests

### Best Practices

1. **BDD Style**: Use descriptive `Describe`, `Context`, and `It` blocks
2. **Table-Driven Tests**: Use `DescribeTable` for testing multiple scenarios
3. **Setup/Teardown**: Use `BeforeEach`/`AfterEach` for test isolation
4. **Assertions**: Use Gomega matchers for readable assertions
5. **Mock Usage**: Create simple mock implementations for interfaces

### Example Test

```go
var _ = Describe("MyFunction", func() {
    var (
        input  string
        result string
    )

    BeforeEach(func() {
        input = "test"
    })

    Context("when input is valid", func() {
        It("returns expected output", func() {
            result = MyFunction(input)
            Expect(result).To(Equal("expected"))
        })
    })
})
```

### Table-Driven Tests

```go
DescribeTable("validation tests",
    func(input string, expected bool) {
        result := Validate(input)
        Expect(result).To(Equal(expected))
    },
    Entry("valid input", "valid", true),
    Entry("invalid input", "", false),
)
```

## Test Helpers and Utilities

### Temporary Directories

For filesystem tests, use temporary directories:

```go
BeforeEach(func() {
    var err error
    tempDir, err = os.MkdirTemp("", "test-*")
    Expect(err).NotTo(HaveOccurred())
})

AfterEach(func() {
    os.RemoveAll(tempDir)
})
```

### Mock Implementations

Create simple mocks for testing:

```go
type mockService struct {
    id          string
    shouldError bool
}

func (m *mockService) ID() string {
    return m.id
}

func (m *mockService) Run() error {
    if m.shouldError {
        return errors.New("mock error")
    }
    return nil
}
```

## Coverage Policy

The enforced gate is the root overall >=80% coverage threshold described above.
Package-level values are non-blocking targets until they can be enforced without
encouraging low-value tests.

## Continuous Integration

Tests can be run in CI using the same entrypoints:

```yaml
- name: Run linters
  run: make lint

- name: Run tests
  run: make test
```

## Troubleshooting

### Common Issues

#### Tests fail with "no test files"

- Ensure test files end with `_test.go`
- Ensure package name is `packagename_test`

#### Import cycle errors

- Use `packagename_test` package name
- Import the package under test explicitly

#### Coverage not showing

- Ensure you're using `-cover` flag
- Check that test files are in the same directory as source files

## Additional Resources

- [Ginkgo Documentation](https://onsi.github.io/ginkgo/)
- [Gomega Matchers](https://onsi.github.io/gomega/)
- [Go Testing Best Practices](https://go.dev/doc/tutorial/add-a-test)

## Invariant regression matrix

Use these cases to review [behavioral invariants](INVARIANTS.md). The last
column identifies where to start collecting evidence. Record the command,
observed result and any untested cases in the change or release review.

| ID | Positive case | Negative or recovery case | Evidence |
| --- | --- | --- | --- |
| GB-001 | Create nested files under a valid root | Reject aliased roots and file/directory collisions without changing an external sentinel | [Root tests](../pkg/gobootutils/utils_test.go), [regeneration tests](../pkg/regeneration/regeneration_test.go) |
| GB-002 | Validate enabled services without generating | Reject malformed YAML and missing required fields, compare target before and after | [Config tests](../pkg/config/goboot_test.go), [CLI tests](../cmd/goboot/main_test.go) |
| GB-003 | Update untouched managed files | Keep unrelated files and reject edited or stale managed files | [Ownership cases](../pkg/regeneration/regeneration_test.go), [guide lifecycle](../cmd/goboot/main_e2e_test.go) |
| GB-004 | Publish a complete candidate | Fail the commit rename, inspect the restored tree and retry | [Swap fault injection](../pkg/regeneration/transaction_internal_test.go), [recovery procedure](OPERATIONS.md#interrupted-generation) |
| GB-005 | Bound concurrent workers and wait for completion | Contend for one target and verify stable error reporting across workers | [Lock tests](../pkg/regeneration/project_lock_test.go), [worker tests](../pkg/goboot/service_internal_test.go) |
| GB-006 | Parse successful JSON and version output | Reject unsupported flags and check write failures and workspace errors | [CLI tests](../cmd/goboot/main_test.go), [MCP tests](../cmd/goboot/mcp_test.go) |
| GB-007 | Generate both test styles and compare the base-only paths | Disable a service and check stale guides, overrides and provider-specific output | [End-to-end tests](../cmd/goboot/main_e2e_test.go), [golden paths](../testdata/golden/base_project.paths), [CI tests](../pkg/baseci/template_contract_test.go) |
| GB-008 | Install and upgrade a candidate, then generate offline | Reject altered assets or missing evidence before promotion | [Upgrade script](../scripts/verify_install_upgrade.sh), [artifact checks](../scripts/verify_release_artifacts.sh), [release gates](release-candidate.md) |
