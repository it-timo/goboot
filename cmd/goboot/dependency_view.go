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
	lockTargetSnapshot bool,
) error {
	if !execute {
		return nil
	}

	hasGoMod, err := stagedProjectHasGoMod(stagedProject)
	if err != nil {
		return err
	}

	if !hasGoMod {
		return nil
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

	return runDependencyView(cfg, logger, request, stagedProject, targetProject, lockTargetSnapshot)
}

func stagedProjectHasGoMod(stagedProject string) (bool, error) {
	_, err := os.Stat(filepath.Join(stagedProject, goModFileName))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("failed to inspect staged go.mod: %w", err)
	}

	return true, nil
}

func runDependencyView(
	cfg *config.GoBoot,
	logger zerolog.Logger,
	request regeneration.Request,
	stagedProject string,
	targetProject string,
	lockTargetSnapshot bool,
) error {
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

	err = copyTargetToDependencyView(targetProject, viewProject, lockTargetSnapshot)
	if err != nil {
		return err
	}

	request.TargetProject = viewProject
	request.DryRun = false

	viewPlan, err := regeneration.Apply(request)
	if err != nil {
		if regeneration.IsConflict(err) {
			return nil
		}

		return fmt.Errorf("failed to build dependency view: %w", err)
	}

	preservedModuleFiles := moduleFilesToPreserve(viewPlan)

	err = runGoModTidyInView(cfg, logger, viewRoot, targetProject)
	if err != nil {
		return err
	}

	return copyTidiedModuleFiles(viewProject, stagedProject, preservedModuleFiles)
}

func moduleFilesToPreserve(plan regeneration.Plan) map[string]struct{} {
	preservedFiles := make(map[string]struct{})

	for _, change := range plan.Changes {
		if change.Action != regeneration.ActionPreserve {
			continue
		}

		if change.Path == goModFileName || change.Path == goSumFileName {
			preservedFiles[change.Path] = struct{}{}
		}
	}

	return preservedFiles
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

func copyTargetToDependencyView(targetProject, viewProject string, lockTargetSnapshot bool) error {
	if lockTargetSnapshot {
		_, err := regeneration.CopyProjectTreeIfExists(targetProject, viewProject)
		if err != nil {
			return fmt.Errorf("failed to copy target into dependency view: %w", err)
		}

		return nil
	}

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

func copyTidiedModuleFiles(
	viewProject string,
	stagedProject string,
	preservedFiles map[string]struct{},
) error {
	if _, preserved := preservedFiles[goModFileName]; !preserved {
		err := copyTidiedModuleFile(goModFileName, viewProject, stagedProject, true)
		if err != nil {
			return err
		}
	}

	if _, preserved := preservedFiles[goSumFileName]; preserved {
		return nil
	}

	return copyTidiedModuleFile(goSumFileName, viewProject, stagedProject, false)
}

func copyTidiedModuleFile(fileName, viewProject, stagedProject string, required bool) error {
	sourcePath := filepath.Join(viewProject, fileName)
	targetPath := filepath.Join(stagedProject, fileName)

	content, sourceMode, sourceExists, err := readDependencyModuleFile(sourcePath, fileName, required)
	if err != nil {
		return err
	}

	if !sourceExists {
		return removeStagedModuleFile(targetPath, fileName)
	}

	mode, err := stagedModuleFileMode(targetPath, sourceMode)
	if err != nil {
		return fmt.Errorf("failed to inspect staged %s: %w", fileName, err)
	}

	return writeStagedModuleFile(targetPath, fileName, content, mode)
}

func readDependencyModuleFile(
	sourcePath string,
	fileName string,
	required bool,
) ([]byte, os.FileMode, bool, error) {
	sourceInfo, err := os.Stat(sourcePath)
	if errors.Is(err, os.ErrNotExist) {
		if required {
			return nil, 0, false, errors.New("dependency view is missing go.mod after tidy")
		}

		return nil, 0, false, nil
	}

	if err != nil {
		return nil, 0, false, fmt.Errorf("failed to inspect dependency-view %s: %w", fileName, err)
	}

	content, err := os.ReadFile(sourcePath) // #nosec G304 -- fileName is a fixed module metadata name.
	if err != nil {
		return nil, 0, false, fmt.Errorf("failed to read dependency-view %s: %w", fileName, err)
	}

	return content, sourceInfo.Mode().Perm(), true, nil
}

func stagedModuleFileMode(targetPath string, sourceMode os.FileMode) (os.FileMode, error) {
	targetInfo, err := os.Stat(targetPath)
	if err == nil {
		return targetInfo.Mode().Perm(), nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return sourceMode, nil
	}

	return 0, fmt.Errorf("failed to inspect staged module file mode: %w", err)
}

func removeStagedModuleFile(targetPath, fileName string) error {
	err := os.Remove(targetPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove staged %s: %w", fileName, err)
	}

	return nil
}

func writeStagedModuleFile(targetPath, fileName string, content []byte, mode os.FileMode) error {
	err := os.Remove(targetPath)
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
