package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/it-timo/goboot"
	"github.com/it-timo/goboot/pkg/goboottypes"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpInitResult struct {
	ConfigPath string `json:"configPath" jsonschema:"Root YAML path relative to the workspace"`
}

func addMCPInitTool(server *mcp.Server, directory string) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "goboot_init",
		Description: "Create starter configs, templates, and schemas in the workspace. Refuses to overwrite them.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, mcpInitResult, error) {
		if err := ctx.Err(); err != nil {
			return nil, mcpInitResult{}, fmt.Errorf("goboot init canceled: %w", err)
		}

		if err := copyStarterAssets(directory); err != nil {
			return nil, mcpInitResult{}, err
		}

		return nil, mcpInitResult{ConfigPath: "configs/goboot.yml"}, nil
	})
}

func copyStarterAssets(directory string) error {
	// Reserve each top-level directory before copying so existing starter files
	// are neither overwritten nor mixed with assets from a different version.
	var created []string

	for _, name := range []string{"configs", "schemas", "templates"} {
		path := filepath.Join(directory, name)

		// #nosec G301 -- scaffolded MCP workspace directories use goboot's standard DirPerm (0755).
		if err := os.Mkdir(path, goboottypes.DirPerm); err != nil {
			return cleanupStarterAssets(created, fmt.Errorf("create starter directory %q: %w", name, err))
		}

		created = append(created, path)
	}

	if err := os.CopyFS(directory, starter.Files); err != nil {
		return cleanupStarterAssets(created, fmt.Errorf("copy goboot starter assets: %w", err))
	}

	return nil
}

func cleanupStarterAssets(directories []string, failure error) error {
	for _, path := range directories {
		if err := os.RemoveAll(path); err != nil {
			failure = errors.Join(failure, fmt.Errorf("remove incomplete starter directory %q: %w", path, err))
		}
	}

	return failure
}
