package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/it-timo/goboot/pkg/config"
	"github.com/it-timo/goboot/pkg/goboot"
	"github.com/it-timo/goboot/pkg/regeneration"
	"github.com/rs/zerolog"
)

func runStagedGoModTidy(
	cfg *config.GoBoot,
	logger zerolog.Logger,
	execute bool,
	stagedProject string,
	targetProject string,
	policy regeneration.Policy,
) error {
	if !execute {
		return nil
	}

	_, err := os.Stat(filepath.Join(stagedProject, "go.mod"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to inspect staged go.mod: %w", err)
	}

	request := regeneration.Request{
		StagedProject:    stagedProject,
		TargetProject:    targetProject,
		GeneratorVersion: version,
		Profile:          cfg.Profile,
		Services:         enabledServiceIDs(cfg.Services),
		Policy:           policy,
		DryRun:           true,
	}
	_, err = regeneration.Apply(request)
	if err != nil {
		if regeneration.IsConflict(err) {
			return nil
		}

		return fmt.Errorf("failed to inspect project before dependency tidy: %w", err)
	}

	viewRoot, err := os.MkdirTemp("", "goboot-dependency-view-*")
	if err != nil {
		return fmt.Errorf("failed to create dependency view: %w", err)
	}

	defer func() {
		if removeErr := os.RemoveAll(viewRoot); removeErr != nil {
			logger.Error().Err(removeErr).Msg("failed to remove dependency view")
		}
	}()

	viewProject := filepath.Join(viewRoot, cfg.ProjectName)
	if _, err = os.Lstat(targetProject); err == nil {
		err = regeneration.CopyProjectTree(targetProject, viewProject)
		if err != nil {
			return fmt.Errorf("failed to copy target into dependency view: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to inspect target for dependency view: %w", err)
	}

	request.TargetProject = viewProject
	request.DryRun = false
	_, err = regeneration.Apply(request)
	if err != nil {
		if regeneration.IsConflict(err) {
			return nil
		}

		return fmt.Errorf("failed to build dependency view: %w", err)
	}

	viewConfig := *cfg
	viewConfig.TargetPath = viewRoot

	viewApp := goboot.NewGoBootWithLogger(
		&viewConfig,
		logger.With().Str("component", "dependency-resolution").Logger(),
	)
	err = viewApp.RunGoModTidyWithTarget(true, targetProject)
	if err != nil {
		return fmt.Errorf("failed to tidy dependency view: %w", err)
	}

	return copyTidiedModuleFiles(viewProject, stagedProject)
}

func copyTidiedModuleFiles(viewProject, stagedProject string) error {
	for _, fileName := range []string{"go.mod", "go.sum"} {
		sourcePath := filepath.Join(viewProject, fileName)
		targetPath := filepath.Join(stagedProject, fileName)

		sourceInfo, err := os.Stat(sourcePath)
		if errors.Is(err, os.ErrNotExist) {
			if fileName == "go.mod" {
				return errors.New("dependency view is missing go.mod after tidy")
			}

			err = os.Remove(targetPath)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("failed to remove staged %s: %w", fileName, err)
			}

			continue
		}

		if err != nil {
			return fmt.Errorf("failed to inspect dependency-view %s: %w", fileName, err)
		}

		content, err := os.ReadFile(sourcePath) // #nosec G304 -- fileName is a fixed module metadata name.
		if err != nil {
			return fmt.Errorf("failed to read dependency-view %s: %w", fileName, err)
		}

		mode := sourceInfo.Mode().Perm()
		if targetInfo, statErr := os.Stat(targetPath); statErr == nil {
			mode = targetInfo.Mode().Perm()
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return fmt.Errorf("failed to inspect staged %s: %w", fileName, statErr)
		}

		err = os.Remove(targetPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to replace staged %s: %w", fileName, err)
		}

		err = os.WriteFile(targetPath, content, mode) // #nosec G703 -- targetPath is one of two fixed module metadata files in staging.
		if err != nil {
			return fmt.Errorf("failed to write staged %s: %w", fileName, err)
		}

		err = os.Chmod(targetPath, mode)
		if err != nil {
			return fmt.Errorf("failed to set staged %s mode: %w", fileName, err)
		}
	}

	return nil
}
