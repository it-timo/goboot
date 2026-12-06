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

const (
	goModFileName = "go.mod"
	goSumFileName = "go.sum"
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

	stagedGoMod := filepath.Join(stagedProject, goModFileName)
	if _, err := os.Stat(stagedGoMod); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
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

	hasConflicts, err := hasDependencyPlanConflicts(request)
	if err != nil {
		return err
	}

	if hasConflicts {
		return nil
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
	err = copyTargetToDependencyView(targetProject, viewProject)
	if err != nil {
		return err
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

	err = runGoModTidyInView(cfg, logger, viewRoot, targetProject)
	if err != nil {
		return err
	}

	return copyTidiedModuleFiles(viewProject, stagedProject)
}

func hasDependencyPlanConflicts(request regeneration.Request) (bool, error) {
	_, err := regeneration.Apply(request)
	if err == nil {
		return false, nil
	}

	if regeneration.IsConflict(err) {
		return true, nil
	}

	return false, fmt.Errorf("failed to inspect project before dependency tidy: %w", err)
}

func copyTargetToDependencyView(targetProject, viewProject string) error {
	_, err := os.Lstat(targetProject)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to inspect target for dependency view: %w", err)
	}

	err = regeneration.CopyProjectTree(targetProject, viewProject)
	if err != nil {
		return fmt.Errorf("failed to copy target into dependency view: %w", err)
	}

	return nil
}

func runGoModTidyInView(
	cfg *config.GoBoot,
	logger zerolog.Logger,
	viewRoot string,
	targetProject string,
) error {
	viewConfig := *cfg
	viewConfig.TargetPath = viewRoot

	viewApp := goboot.NewGoBootWithLogger(
		&viewConfig,
		logger.With().Str("component", "dependency-resolution").Logger(),
	)
	err := viewApp.RunGoModTidyWithTarget(true, targetProject)
	if err != nil {
		return fmt.Errorf("failed to tidy dependency view: %w", err)
	}

	return nil
}

func copyTidiedModuleFiles(viewProject, stagedProject string) error {
	err := copyTidiedModuleFile(goModFileName, viewProject, stagedProject, true)
	if err != nil {
		return err
	}

	return copyTidiedModuleFile(goSumFileName, viewProject, stagedProject, false)
}

func copyTidiedModuleFile(fileName, viewProject, stagedProject string, required bool) error {
	sourcePath := filepath.Join(viewProject, fileName)
	targetPath := filepath.Join(stagedProject, fileName)

	sourceInfo, err := os.Stat(sourcePath)
	if errors.Is(err, os.ErrNotExist) {
		if required {
			return errors.New("dependency view is missing go.mod after tidy")
		}

		err = os.Remove(targetPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to remove staged %s: %w", fileName, err)
		}

		return nil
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

	// #nosec G703 -- targetPath is one of two fixed module metadata files in staging.
	err = os.WriteFile(targetPath, content, mode)
	if err != nil {
		return fmt.Errorf("failed to write staged %s: %w", fileName, err)
	}

	err = os.Chmod(targetPath, mode)
	if err != nil {
		return fmt.Errorf("failed to set staged %s mode: %w", fileName, err)
	}

	return nil
}
