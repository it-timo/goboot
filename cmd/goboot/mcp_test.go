package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/onsi/gomega"
)

const mcpWorkspaceArg = "--workspace"

func TestMCPTools(t *testing.T) {
	t.Parallel()

	check := gomega.NewWithT(t)
	workspace := t.TempDir()
	ctx := t.Context()
	session := startMCPTestSession(t, workspace)

	tools, err := session.ListTools(ctx, nil)
	check.Expect(err).NotTo(gomega.HaveOccurred())
	check.Expect(tools.Tools).To(gomega.HaveLen(4))

	configPath := initializeMCPWorkspace(t, session, workspace)
	target := filepath.Join(workspace, "outputs")

	call := func(name, path string) *mcp.CallToolResult {
		t.Helper()

		result, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      name,
			Arguments: map[string]string{"configPath": path},
		})
		check.Expect(err).NotTo(gomega.HaveOccurred())

		return result
	}

	validation := call("goboot_validate", configPath)
	check.Expect(validation.IsError).To(gomega.BeFalse())
	check.Expect(validation.StructuredContent).To(gomega.HaveKeyWithValue("operation", "validate"))

	plan := call("goboot_plan", configPath)
	check.Expect(plan.IsError).To(gomega.BeFalse())
	check.Expect(plan.StructuredContent).To(gomega.HaveKey("plan"))
	check.Expect(target).NotTo(gomega.BeAnExistingFile())

	generated := call("goboot_generate", configPath)
	check.Expect(generated.IsError).To(gomega.BeFalse())

	readme := filepath.Join(target, "IntroProject", "README.md")
	check.Expect(os.WriteFile(readme, []byte("user edit"), 0o644)).To(gomega.Succeed())

	conflict := call("goboot_generate", configPath)
	check.Expect(conflict.IsError).To(gomega.BeTrue())
	check.Expect(conflict.StructuredContent).To(gomega.HaveKeyWithValue("category", "conflict"))

	actual, err := os.ReadFile(readme)
	check.Expect(err).NotTo(gomega.HaveOccurred())
	check.Expect(string(actual)).To(gomega.Equal("user edit"))

	invalid := call("goboot_validate", "missing.yml")
	check.Expect(invalid.IsError).To(gomega.BeTrue())
	check.Expect(invalid.StructuredContent).To(gomega.HaveKeyWithValue("category", "config"))
}

func startMCPTestSession(t *testing.T, workspace string) *mcp.ClientSession {
	t.Helper()

	check := gomega.NewWithT(t)
	executable := filepath.Join(t.TempDir(), testBinaryName)

	if runtime.GOOS == "windows" {
		executable += ".exe"
	}

	build := exec.CommandContext(t.Context(), "go", "build", "-o", executable, ".")
	output, err := build.CombinedOutput()
	check.Expect(err).NotTo(gomega.HaveOccurred(), string(output))

	ctx := context.WithoutCancel(t.Context())
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverDone := make(chan error, 1)

	go func() {
		serverDone <- serveMCP(ctx, executable, []string{mcpWorkspaceArg, workspace}, serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "goboot-test"}, nil)
	session, err := client.Connect(t.Context(), clientTransport, nil)
	check.Expect(err).NotTo(gomega.HaveOccurred())

	t.Cleanup(func() {
		check.Expect(session.Close()).To(gomega.Succeed())
		check.Expect(<-serverDone).To(gomega.Succeed())
	})

	return session
}

func TestMCPRejectsInvalidWorkspaceOptions(t *testing.T) {
	t.Parallel()

	check := gomega.NewWithT(t)
	ctx := t.Context()

	check.Expect(runMCP(ctx, []string{argHelp})).To(gomega.Succeed())
	invalidFlagErr := runMCP(ctx, []string{"--invalid"})
	check.Expect(invalidFlagErr).To(gomega.MatchError(gomega.ContainSubstring("parse MCP flags")))
	check.Expect(commandExitCode(invalidFlagErr)).To(gomega.Equal(exitUsage))

	unexpectedArgErr := runMCP(ctx, []string{"unexpected"})
	check.Expect(unexpectedArgErr).
		To(gomega.MatchError(gomega.ContainSubstring("unexpected MCP arguments")))
	check.Expect(commandExitCode(unexpectedArgErr)).To(gomega.Equal(exitUsage))
	check.Expect(runMCP(ctx, []string{mcpWorkspaceArg, filepath.Join(t.TempDir(), "missing")})).
		To(gomega.MatchError(gomega.ContainSubstring("inspect MCP workspace")))

	file := filepath.Join(t.TempDir(), "file")
	check.Expect(os.WriteFile(file, nil, 0o644)).To(gomega.Succeed())
	check.Expect(runMCP(ctx, []string{mcpWorkspaceArg, file})).
		To(gomega.MatchError(gomega.ContainSubstring("workspace is not a directory")))
}

func initializeMCPWorkspace(t *testing.T, session *mcp.ClientSession, workspace string) string {
	t.Helper()

	check := gomega.NewWithT(t)
	params := &mcp.CallToolParams{Name: "goboot_init", Arguments: map[string]any{}}

	result, err := session.CallTool(t.Context(), params)
	check.Expect(err).NotTo(gomega.HaveOccurred())
	check.Expect(result.IsError).To(gomega.BeFalse())
	check.Expect(result.StructuredContent).To(gomega.HaveKeyWithValue("configPath", "configs/goboot.yml"))

	configPath := filepath.Join(workspace, "configs", "goboot.yml")
	original, err := os.ReadFile(configPath)
	check.Expect(err).NotTo(gomega.HaveOccurred())

	repeated, err := session.CallTool(t.Context(), params)
	check.Expect(err).NotTo(gomega.HaveOccurred())
	check.Expect(repeated.IsError).To(gomega.BeTrue())

	actual, err := os.ReadFile(configPath)
	check.Expect(err).NotTo(gomega.HaveOccurred())
	check.Expect(actual).To(gomega.Equal(original))

	return "configs/goboot.yml"
}

func TestMCPInitPreservesExistingStarterDirectories(t *testing.T) {
	t.Parallel()

	check := gomega.NewWithT(t)
	workspace := t.TempDir()
	schemas := filepath.Join(workspace, "schemas")
	ownedFile := filepath.Join(schemas, "custom.json")

	check.Expect(os.Mkdir(schemas, 0o750)).To(gomega.Succeed())
	check.Expect(os.WriteFile(ownedFile, []byte("custom"), 0o644)).To(gomega.Succeed())

	err := copyStarterAssets(workspace)
	check.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("create starter directory \"schemas\"")))
	check.Expect(filepath.Join(workspace, "configs")).NotTo(gomega.BeAnExistingFile())
	check.Expect(filepath.Join(workspace, "templates")).NotTo(gomega.BeAnExistingFile())

	contents, err := os.ReadFile(ownedFile)
	check.Expect(err).NotTo(gomega.HaveOccurred())
	check.Expect(string(contents)).To(gomega.Equal("custom"))
}
