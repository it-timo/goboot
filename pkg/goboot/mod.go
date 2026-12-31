package goboot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

const goModTidyTimeout = 2 * time.Minute

type localReplacementKey struct {
	oldPath    string
	oldVersion string
	newVersion string
}

type localReplacementRewrite struct {
	key          localReplacementKey
	originalPath string
}

// RunGoModTidy runs `go mod tidy` using the configured project root.
func (gb *GoBoot) RunGoModTidy(execute bool) error {
	projectRoot := filepath.Join(gb.cfg.TargetPath, gb.cfg.ProjectName)

	return gb.runGoModTidy(execute, projectRoot, projectRoot)
}

// RunGoModTidyWithTarget resolves external relative replacements from targetProject.
func (gb *GoBoot) RunGoModTidyWithTarget(execute bool, targetProject string) error {
	projectRoot := filepath.Join(gb.cfg.TargetPath, gb.cfg.ProjectName)

	return gb.runGoModTidy(execute, projectRoot, targetProject)
}

func (gb *GoBoot) runGoModTidy(execute bool, projectRoot, targetProject string) error {
	if !execute {
		gb.log.Debug().Msg("go mod tidy disabled")

		return nil
	}

	goModPath := filepath.Join(projectRoot, "go.mod")

	_, err := os.Stat(goModPath)
	if errors.Is(err, os.ErrNotExist) {
		gb.log.Debug().Str("path", goModPath).Msg("go.mod not found, skipping tidy")

		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to stat go.mod: %w", err)
	}

	rewrites, err := rewriteExternalLocalReplacements(goModPath, targetProject)
	if err != nil {
		return fmt.Errorf("failed to prepare local replacements for staged tidy: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), goModTidyTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "go", "mod", "tidy")
	cmd.Dir = projectRoot
	gb.log.Info().Str("project_root", projectRoot).Msg("running go mod tidy")

	tidyErr := cmd.Run()
	restoreErr := restoreLocalReplacements(goModPath, rewrites)

	if tidyErr != nil {
		tidyErr = fmt.Errorf("failed to run go mod tidy: %w", tidyErr)
	}

	if restoreErr != nil {
		restoreErr = fmt.Errorf("failed to restore relative local replacements: %w", restoreErr)
	}

	if err = errors.Join(tidyErr, restoreErr); err != nil {
		return err
	}

	gb.log.Info().Str("project_root", projectRoot).Msg("go mod tidy completed")

	return nil
}

func rewriteExternalLocalReplacements(
	goModPath string,
	targetProject string,
) ([]localReplacementRewrite, error) {
	modFile, mode, err := readGoModFile(goModPath)
	if err != nil {
		return nil, err
	}

	targetAbsolute, err := filepath.Abs(filepath.Clean(targetProject))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve target project path: %w", err)
	}

	rewrites := make([]localReplacementRewrite, 0)

	for _, replacement := range modFile.Replace {
		rewrite, found, err := rewriteExternalLocalReplacement(replacement, targetAbsolute)
		if err != nil {
			return nil, err
		}

		if found {
			rewrites = append(rewrites, rewrite)
		}
	}

	if len(rewrites) == 0 {
		return nil, nil
	}

	if err := writeGoModFile(goModPath, modFile, mode); err != nil {
		return nil, fmt.Errorf("failed to stage local replacement paths: %w", err)
	}

	return rewrites, nil
}

func rewriteExternalLocalReplacement(
	replacement *modfile.Replace,
	targetProject string,
) (localReplacementRewrite, bool, error) {
	if replacement.New.Version != "" || !isRelativeLocalReplacement(replacement.New.Path) {
		return localReplacementRewrite{}, false, nil
	}

	targetReplacement := filepath.Clean(filepath.Join(
		targetProject,
		filepath.FromSlash(replacement.New.Path),
	))

	relativePath, err := filepath.Rel(targetProject, targetReplacement)
	if err != nil {
		return localReplacementRewrite{}, false, fmt.Errorf(
			"failed to resolve local replacement %q: %w",
			replacement.New.Path,
			err,
		)
	}

	if !isOutsideProject(relativePath) {
		return localReplacementRewrite{}, false, nil
	}

	absoluteReplacement, err := filepath.Abs(targetReplacement)
	if err != nil {
		return localReplacementRewrite{}, false, fmt.Errorf(
			"failed to resolve local replacement %q: %w",
			replacement.New.Path,
			err,
		)
	}

	rewrite := localReplacementRewrite{
		key: localReplacementKey{
			oldPath:    replacement.Old.Path,
			oldVersion: replacement.Old.Version,
			newVersion: replacement.New.Version,
		},
		originalPath: replacement.New.Path,
	}
	setLocalReplacementPath(replacement, filepath.ToSlash(absoluteReplacement))

	return rewrite, true, nil
}

func isRelativeLocalReplacement(path string) bool {
	path = filepath.ToSlash(path)

	return path == ".." || strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../")
}

func isOutsideProject(path string) bool {
	return path == ".." || strings.HasPrefix(path, ".."+string(os.PathSeparator))
}

func restoreLocalReplacements(goModPath string, rewrites []localReplacementRewrite) error {
	if len(rewrites) == 0 {
		return nil
	}

	modFile, mode, err := readGoModFile(goModPath)
	if err != nil {
		return err
	}

	if !restoreReplacementPaths(modFile, rewrites) {
		return nil
	}

	if err := writeGoModFile(goModPath, modFile, mode); err != nil {
		return fmt.Errorf("failed to restore local replacement paths: %w", err)
	}

	return nil
}

func restoreReplacementPaths(modFile *modfile.File, rewrites []localReplacementRewrite) bool {
	originalPaths := make(map[localReplacementKey]string, len(rewrites))

	for _, rewrite := range rewrites {
		originalPaths[rewrite.key] = rewrite.originalPath
	}

	changed := false

	for _, replacement := range modFile.Replace {
		key := localReplacementKey{
			oldPath:    replacement.Old.Path,
			oldVersion: replacement.Old.Version,
			newVersion: replacement.New.Version,
		}

		originalPath, found := originalPaths[key]
		if !found {
			continue
		}

		setLocalReplacementPath(replacement, originalPath)

		changed = true
	}

	return changed
}

func readGoModFile(goModPath string) (*modfile.File, os.FileMode, error) {
	// #nosec G304 -- go.mod is inside the generated staged project root.
	content, err := os.ReadFile(goModPath)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read go.mod: %w", err)
	}

	modFile, err := modfile.Parse(goModPath, content, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to parse go.mod: %w", err)
	}

	info, err := os.Stat(goModPath)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to inspect go.mod: %w", err)
	}

	return modFile, info.Mode().Perm(), nil
}

func writeGoModFile(goModPath string, modFile *modfile.File, mode os.FileMode) error {
	content, err := modFile.Format()
	if err != nil {
		return fmt.Errorf("failed to format go.mod: %w", err)
	}

	// #nosec G703 -- go.mod is inside the generated staged project root.
	err = os.WriteFile(goModPath, content, mode)
	if err != nil {
		return fmt.Errorf("failed to write go.mod: %w", err)
	}

	return nil
}

func setLocalReplacementPath(replacement *modfile.Replace, path string) {
	replacement.New.Path = path
	if replacement.Syntax == nil {
		return
	}

	var tokens []string
	if !replacement.Syntax.InBlock {
		tokens = append(tokens, "replace")
	}

	tokens = append(tokens, modfile.AutoQuote(replacement.Old.Path))
	if replacement.Old.Version != "" {
		tokens = append(tokens, replacement.Old.Version)
	}

	tokens = append(tokens, "=>", modfile.AutoQuote(path))
	if replacement.New.Version != "" {
		tokens = append(tokens, replacement.New.Version)
	}

	replacement.Syntax.Token = tokens
}
