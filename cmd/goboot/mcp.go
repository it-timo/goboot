package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpConfigInput struct {
	ConfigPath string `json:"configPath" jsonschema:"Root goboot YAML file, relative to the workspace or absolute"`
}

func runMCP(ctx context.Context, args []string) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate goboot executable: %w", err)
	}

	return serveMCP(ctx, executable, args, &mcp.StdioTransport{})
}

func serveMCP(ctx context.Context, executable string, args []string, transport mcp.Transport) error {
	flags := flag.NewFlagSet("goboot mcp", flag.ContinueOnError)
	workspace := flags.String("workspace", ".", "Working directory for goboot config and template paths")

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}

	if err != nil {
		return newCommandError(exitUsage, categoryUsage, operationMCP, fmt.Errorf("parse MCP flags: %w", err), nil)
	}

	if flags.NArg() != 0 {
		return newCommandError(
			exitUsage,
			categoryUsage,
			operationMCP,
			fmt.Errorf("unexpected MCP arguments: %v", flags.Args()),
			nil,
		)
	}

	directory, err := filepath.Abs(*workspace)
	if err != nil {
		return fmt.Errorf("resolve MCP workspace: %w", err)
	}

	info, err := os.Stat(directory)
	if err != nil {
		return fmt.Errorf("inspect MCP workspace: %w", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("MCP workspace is not a directory: %q", directory)
	}

	err = newMCPServer(executable, directory).Run(ctx, transport)
	if err != nil {
		return fmt.Errorf("serve goboot MCP over stdio: %w", err)
	}

	return nil
}

func newMCPServer(executable, directory string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "goboot", Version: version}, nil)
	addMCPInitTool(server, directory)

	addMCPTool(server, executable, directory, mcp.Tool{
		Name:        "goboot_validate",
		Description: "Validate a local goboot configuration and its enabled services.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)},
	}, "--validate")
	addMCPTool(server, executable, directory, mcp.Tool{
		Name:        "goboot_plan",
		Description: "Preview managed project generation, including file changes and conflicts.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)},
	}, "--dry-run", "--skip-go-mod-tidy", "--regeneration-policy=managed")
	addMCPTool(server, executable, directory, mcp.Tool{
		Name:        "goboot_generate",
		Description: "Write a project using managed regeneration. Preview with goboot_plan first.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)},
	}, "--skip-go-mod-tidy", "--regeneration-policy=managed")

	return server
}

func addMCPTool(server *mcp.Server, executable, directory string, tool mcp.Tool, flags ...string) {
	mcp.AddTool(server, &tool, func(
		ctx context.Context,
		_ *mcp.CallToolRequest,
		input mcpConfigInput,
	) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(input.ConfigPath) == "" {
			return nil, nil, errors.New("configPath is required")
		}

		if err := ctx.Err(); err != nil {
			return nil, nil, fmt.Errorf("goboot tool canceled: %w", err)
		}

		if !tool.Annotations.ReadOnlyHint {
			// Let an active generation finish its filesystem transaction after cancellation.
			ctx = context.WithoutCancel(ctx)
		}

		args := append([]string{"--output=json", "--config", input.ConfigPath}, flags...)
		result, err := callGoboot(ctx, executable, directory, args)

		return result, nil, err
	})
}

func callGoboot(ctx context.Context, executable, directory string, args []string) (*mcp.CallToolResult, error) {
	// #nosec G204 -- executable is the current goboot binary and arguments go directly to its CLI parser.
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = directory
	command.Stderr = os.Stderr

	output, err := command.Output()
	result := json.RawMessage(strings.TrimSpace(string(output)))

	if len(result) == 0 || !json.Valid(result) {
		if err != nil {
			return nil, fmt.Errorf("run goboot: %w", err)
		}

		return nil, errors.New("goboot did not return valid JSON")
	}

	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: string(result)}},
		StructuredContent: result,
		IsError:           err != nil,
	}, nil
}
