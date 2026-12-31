package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/it-timo/goboot/pkg/regeneration"
)

const (
	exitInternal   = 1
	exitUsage      = 2
	exitConfig     = 3
	exitGeneration = 4
	exitConflict   = 5
)

const (
	categoryInternal   = "internal"
	categoryUsage      = "usage"
	categoryConfig     = "config"
	categoryGeneration = "generation"
	categoryConflict   = "conflict"
)

const (
	operationGenerate = "generate"
	operationValidate = "validate"
	operationDryRun   = "dry-run"
	operationVersion  = "version"
	operationHelp     = "help"
	operationMCP      = "mcp"
)

type outputFormat string

const (
	outputHuman outputFormat = "human"
	outputJSON  outputFormat = "json"
)

type commandError struct {
	format         outputFormat
	code           int
	category       string
	operation      string
	plan           *regeneration.Plan
	suppressOutput bool
	err            error
}

func newOutputWriteError(operation string, err error) *commandError {
	cmdErr := newCommandError(exitInternal, categoryInternal, operation, err, nil)
	cmdErr.suppressOutput = true

	return cmdErr
}

func newCommandError(
	code int,
	category string,
	operation string,
	err error,
	plan *regeneration.Plan,
) *commandError {
	return &commandError{
		code:      code,
		category:  category,
		operation: operation,
		plan:      plan,
		err:       err,
	}
}

func (commandErr *commandError) Error() string {
	return commandErr.err.Error()
}

func (commandErr *commandError) Unwrap() error {
	return commandErr.err
}

type successResult struct {
	Status    string             `json:"status"`
	Operation string             `json:"operation"`
	Version   string             `json:"version"`
	Config    string             `json:"config,omitempty"`
	Project   string             `json:"project,omitempty"`
	Message   string             `json:"message"`
	Plan      *regeneration.Plan `json:"plan,omitempty"`
}

type errorResult struct {
	Status    string             `json:"status"`
	Operation string             `json:"operation"`
	Version   string             `json:"version"`
	ExitCode  int                `json:"exitCode"`
	Category  string             `json:"category"`
	Message   string             `json:"message"`
	Plan      *regeneration.Plan `json:"plan,omitempty"`
}

func parseOutputFormat(raw string) (outputFormat, error) {
	format := outputFormat(strings.ToLower(strings.TrimSpace(raw)))

	switch format {
	case outputHuman, outputJSON:
		return format, nil
	default:
		return "", fmt.Errorf("unsupported --output value %q (allowed: human, json)", raw)
	}
}

func operationForOptions(opts cliOptions) string {
	if opts.showVersion {
		return operationVersion
	}

	if opts.validateOnly {
		return operationValidate
	}

	if opts.dryRun {
		return operationDryRun
	}

	return operationGenerate
}

func commandExitCode(err error) int {
	if typedErr, ok := errors.AsType[*commandError](err); ok {
		return typedErr.code
	}

	return exitInternal
}

func writeSuccess(opts cliOptions, result successResult) error {
	result.Status = "success"
	result.Version = version

	format, err := parseOutputFormat(opts.outputFormat)
	if err == nil && format == outputJSON {
		if writeErr := writeJSON(result); writeErr != nil {
			return newOutputWriteError(result.Operation, writeErr)
		}

		return nil
	}

	if result.Plan != nil {
		if writeErr := writeOutputLine(result.Plan.String()); writeErr != nil {
			return newOutputWriteError(result.Operation, writeErr)
		}
	}

	if writeErr := writeOutputLine(result.Message); writeErr != nil {
		return newOutputWriteError(result.Operation, writeErr)
	}

	return nil
}

func writeCommandError(err error) {
	result := errorResult{
		Status:    "error",
		Operation: operationGenerate,
		Version:   version,
		ExitCode:  commandExitCode(err),
		Category:  categoryInternal,
		Message:   err.Error(),
	}

	format := outputHuman

	if typedErr, ok := errors.AsType[*commandError](err); ok {
		if typedErr.suppressOutput {
			return
		}

		format = typedErr.format
		result.Operation = typedErr.operation
		result.Category = typedErr.category
		result.Plan = typedErr.plan
	}

	if format == outputJSON {
		_ = writeJSON(result)

		return
	}

	if result.Plan != nil {
		_ = writeOutputLine(result.Plan.String())
	}

	_ = writeOutputLine(result.Message)
}

func writeJSON(value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		fallback := `{"status":"error","exitCode":1,"category":"internal","message":"failed to encode output"}`
		fallbackErr := writeOutputLine(fallback)

		return errors.Join(fmt.Errorf("failed to encode JSON output: %w", err), fallbackErr)
	}

	return writeOutputLine(string(content))
}
