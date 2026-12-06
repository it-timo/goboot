package regeneration

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/it-timo/goboot/pkg/goboottypes"
)

type fileState struct {
	digest string
	mode   fs.FileMode
}

type preparedPlan struct {
	plan        Plan
	manifestRaw []byte
}

// Apply plans a staged project and transactionally updates the target unless
// DryRun is set. The returned plan is always safe to display to users.
func Apply(request Request) (Plan, error) {
	if request.DryRun {
		return planDryRun(request)
	}

	return applyWithProjectLock(request)
}

func planDryRun(request Request) (Plan, error) {
	prepared, err := prepare(request)
	if err != nil {
		return Plan{}, err
	}

	if prepared.plan.HasConflicts() {
		return prepared.plan, ConflictError{Count: prepared.plan.Count(ActionConflict)}
	}

	return prepared.plan, nil
}

func applyWithProjectLock(request Request) (Plan, error) {
	request, err := validateRequest(request)
	if err != nil {
		return Plan{}, err
	}

	err = os.MkdirAll(filepath.Dir(request.TargetProject), goboottypes.DirPerm)
	if err != nil {
		return Plan{}, fmt.Errorf("failed to create target parent: %w", err)
	}

	unlock, err := acquireProjectLock(request.TargetProject)
	if err != nil {
		return Plan{}, err
	}

	var prepared preparedPlan

	err = rejectWorkingDirectoryInsideTarget(request.TargetProject)
	if err == nil {
		prepared, err = prepareValidated(request)
	}

	if err == nil {
		err = applyPreparedTransaction(request, prepared)
	}

	unlockErr := unlock()
	if unlockErr != nil {
		err = errors.Join(err, fmt.Errorf("failed to release project lock: %w", unlockErr))
	}

	if err != nil {
		return prepared.plan, err
	}

	return prepared.plan, nil
}

func rejectWorkingDirectoryInsideTarget(targetProject string) error {
	workingDirectory, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to inspect current working directory: %w", err)
	}

	workingDirectory, err = resolvePathWithExistingAncestor(workingDirectory)
	if err != nil {
		return fmt.Errorf("failed to resolve current working directory: %w", err)
	}

	targetProject, err = resolvePathWithExistingAncestor(targetProject)
	if err != nil {
		return fmt.Errorf("failed to resolve target project path: %w", err)
	}

	if pathContains(targetProject, workingDirectory) {
		return errors.New(
			"cannot regenerate target project from within it; run Goboot from outside the target project",
		)
	}

	return nil
}

func applyPreparedTransaction(request Request, prepared preparedPlan) error {
	if prepared.plan.HasConflicts() {
		return ConflictError{Count: prepared.plan.Count(ActionConflict)}
	}

	return applyTransaction(request, prepared)
}

func prepare(request Request) (preparedPlan, error) {
	request, err := validateRequest(request)
	if err != nil {
		return preparedPlan{}, err
	}

	return prepareValidated(request)
}

func validateRequest(request Request) (Request, error) {
	policy, err := ParsePolicy(string(request.Policy))
	if err != nil {
		return Request{}, err
	}

	request.Policy = policy
	request.StagedProject = filepath.Clean(request.StagedProject)
	request.TargetProject = filepath.Clean(request.TargetProject)

	err = validateProjectPaths(request.StagedProject, request.TargetProject)
	if err != nil {
		return Request{}, err
	}

	return request, nil
}

func prepareValidated(request Request) (preparedPlan, error) {
	desired, err := scanProject(request.StagedProject)
	if err != nil {
		return preparedPlan{}, fmt.Errorf("failed to scan staged project: %w", err)
	}

	current, err := scanOptionalProject(request.TargetProject)
	if err != nil {
		return preparedPlan{}, fmt.Errorf("failed to scan target project: %w", err)
	}

	previousManifest, err := readManifest(request.TargetProject)
	if err != nil {
		return preparedPlan{}, err
	}

	previous := manifestFileMap(previousManifest)

	current, previous, err = resolveFilesystemAliases(request.TargetProject, desired, current, previous)
	if err != nil {
		return preparedPlan{}, err
	}

	plan, ownedFiles := buildPlan(desired, current, previous, request.Policy)

	typeConflicts, err := pathTypeConflicts(request.StagedProject, request.TargetProject)
	if err != nil {
		return preparedPlan{}, err
	}

	plan = mergeTypeConflicts(plan, typeConflicts)

	manifest := Manifest{
		SchemaVersion:    ManifestSchemaVersion,
		GeneratorVersion: request.GeneratorVersion,
		Profile:          request.Profile,
		Services:         sortedServices(request.Services),
		Files:            ownedFiles,
	}

	manifestRaw, err := encodeManifest(manifest)
	if err != nil {
		return preparedPlan{}, err
	}

	plan = addManifestChange(plan, request.TargetProject, manifestRaw)

	return preparedPlan{
		plan:        plan,
		manifestRaw: manifestRaw,
	}, nil
}

func mergeTypeConflicts(plan Plan, conflicts []Change) Plan {
	if len(conflicts) == 0 {
		return plan
	}

	conflictPaths := make(map[string]struct{}, len(conflicts))
	for _, conflict := range conflicts {
		conflictPaths[conflict.Path] = struct{}{}
	}

	filtered := make([]Change, 0, len(plan.Changes)+len(conflicts))
	for _, change := range plan.Changes {
		if _, found := conflictPaths[change.Path]; !found {
			filtered = append(filtered, change)
		}
	}

	filtered = append(filtered, conflicts...)
	plan.Changes = filtered

	return plan
}

func pathTypeConflicts(stagedProject, targetProject string) ([]Change, error) {
	desiredTypes, err := scanPathTypes(stagedProject)
	if err != nil {
		return nil, fmt.Errorf("failed to inspect staged path types: %w", err)
	}

	currentTypes, err := scanOptionalPathTypes(targetProject)
	if err != nil {
		return nil, fmt.Errorf("failed to inspect target path types: %w", err)
	}

	var conflicts []Change

	for path, desiredDirectory := range desiredTypes {
		currentDirectory, found := currentTypes[path]
		if !found || currentDirectory == desiredDirectory {
			continue
		}

		conflicts = append(conflicts, Change{
			Path:   path,
			Action: ActionConflict,
			Reason: "generated and existing path types differ",
		})
	}

	return conflicts, nil
}

func scanOptionalPathTypes(projectPath string) (map[string]bool, error) {
	_, err := os.Lstat(projectPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]bool{}, nil
		}

		return nil, fmt.Errorf("failed to inspect optional target path types: %w", err)
	}

	return scanPathTypes(projectPath)
}

func scanPathTypes(projectPath string) (map[string]bool, error) {
	pathTypes := make(map[string]bool)

	err := filepath.WalkDir(projectPath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		relativePath, err := filepath.Rel(projectPath, path)
		if err != nil {
			return fmt.Errorf("failed to resolve project path type: %w", err)
		}

		if relativePath == "." || relativePath == ManifestFileName {
			return nil
		}

		pathTypes[filepath.ToSlash(relativePath)] = entry.IsDir()

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan project path types: %w", err)
	}

	return pathTypes, nil
}

func validateProjectPaths(stagedProject, targetProject string) error {
	stagedAbsolute, err := resolvePathWithExistingAncestor(stagedProject)
	if err != nil {
		return fmt.Errorf("failed to resolve staged project path: %w", err)
	}

	targetAbsolute, err := resolvePathWithExistingAncestor(targetProject)
	if err != nil {
		return fmt.Errorf("failed to resolve target project path: %w", err)
	}

	if projectPathsOverlap(stagedAbsolute, targetAbsolute) {
		return errors.New("staged and target project paths must not overlap")
	}

	return nil
}

func resolvePathWithExistingAncestor(path string) (string, error) {
	absolutePath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("failed to make project path absolute: %w", err)
	}

	currentPath := absolutePath

	var missingComponents []string

	for {
		resolvedPath, resolveErr := filepath.EvalSymlinks(currentPath)
		if resolveErr == nil {
			for index := len(missingComponents) - 1; index >= 0; index-- {
				resolvedPath = filepath.Join(resolvedPath, missingComponents[index])
			}

			return filepath.Clean(resolvedPath), nil
		}

		if !errors.Is(resolveErr, os.ErrNotExist) {
			return "", fmt.Errorf("failed to resolve project path component %q: %w", currentPath, resolveErr)
		}

		_, lstatErr := os.Lstat(currentPath)
		if lstatErr == nil {
			return "", fmt.Errorf("failed to resolve existing path component %q: %w", currentPath, resolveErr)
		}

		if !errors.Is(lstatErr, os.ErrNotExist) {
			return "", fmt.Errorf("failed to inspect project path component %q: %w", currentPath, lstatErr)
		}

		parentPath := filepath.Dir(currentPath)
		if parentPath == currentPath {
			return "", fmt.Errorf("failed to resolve project path ancestor %q: %w", currentPath, resolveErr)
		}

		missingComponents = append(missingComponents, filepath.Base(currentPath))
		currentPath = parentPath
	}
}

func projectPathsOverlap(firstPath, secondPath string) bool {
	if firstPath == secondPath {
		return true
	}

	if pathContains(firstPath, secondPath) {
		return true
	}

	return pathContains(secondPath, firstPath)
}

func pathContains(parentPath, childPath string) bool {
	relativePath, err := filepath.Rel(parentPath, childPath)
	if err != nil {
		return false
	}

	return relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(os.PathSeparator))
}

func scanOptionalProject(projectPath string) (map[string]fileState, error) {
	info, err := os.Lstat(projectPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]fileState{}, nil
		}

		return nil, fmt.Errorf("failed to inspect optional target project: %w", err)
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, fmt.Errorf("target project must be a real directory: %q", projectPath)
	}

	return scanProject(projectPath)
}

func scanProject(projectPath string) (map[string]fileState, error) {
	files := make(map[string]fileState)

	err := filepath.WalkDir(projectPath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		relativePath, state, include, err := scanProjectEntry(projectPath, path, entry)
		if err != nil {
			return err
		}

		if include {
			files[relativePath] = state
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to walk project tree: %w", err)
	}

	return files, nil
}

func scanProjectEntry(
	projectPath string,
	path string,
	entry fs.DirEntry,
) (string, fileState, bool, error) {
	if entry.Type()&os.ModeSymlink != 0 {
		return "", fileState{}, false, fmt.Errorf(
			"symbolic links are not supported in regeneration trees: %q",
			path,
		)
	}

	relativePath, err := filepath.Rel(projectPath, path)
	if err != nil {
		return "", fileState{}, false, fmt.Errorf("failed to resolve project file path: %w", err)
	}

	relativePath = filepath.ToSlash(relativePath)

	skip, err := skipReservedManifestEntry(projectPath, path, relativePath)
	if err != nil {
		return "", fileState{}, false, err
	}

	if skip {
		return "", fileState{}, false, nil
	}

	if entry.IsDir() {
		return "", fileState{}, false, nil
	}

	info, err := entry.Info()
	if err != nil {
		return "", fileState{}, false, fmt.Errorf("failed to inspect project entry: %w", err)
	}

	if !info.Mode().IsRegular() {
		return "", fileState{}, false, fmt.Errorf("non-regular files are not supported in regeneration trees: %q", path)
	}

	digest, err := fileDigest(path)
	if err != nil {
		return "", fileState{}, false, err
	}

	return relativePath, fileState{digest: digest, mode: info.Mode().Perm()}, true, nil
}

func skipReservedManifestEntry(
	projectPath string,
	path string,
	relativePath string,
) (bool, error) {
	if relativePath == ManifestFileName {
		info, err := os.Lstat(path)
		if err != nil {
			return false, fmt.Errorf("failed to inspect reserved regeneration manifest path %q: %w", path, err)
		}

		if !info.Mode().IsRegular() {
			return false, fmt.Errorf(
				"reserved regeneration manifest path must be a regular file: %q",
				path,
			)
		}

		return true, nil
	}

	isManifestAlias, err := aliasesManifestName(projectPath, relativePath)
	if err != nil {
		return false, fmt.Errorf("failed to inspect reserved manifest alias %q: %w", path, err)
	}

	if isManifestAlias {
		return false, fmt.Errorf("case-insensitive alias of reserved regeneration manifest path: %q", path)
	}

	return false, nil
}

func aliasesManifestName(projectPath, relativePath string) (bool, error) {
	if !strings.EqualFold(relativePath, ManifestFileName) {
		return false, nil
	}

	entryInfo, err := os.Stat(filepath.Join(projectPath, filepath.FromSlash(relativePath)))
	if err != nil {
		return false, fmt.Errorf("failed to inspect project entry: %w", err)
	}

	manifestInfo, err := os.Stat(filepath.Join(projectPath, ManifestFileName))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("failed to inspect manifest path: %w", err)
	}

	return os.SameFile(entryInfo, manifestInfo), nil
}

func resolveFilesystemAliases(
	targetProject string,
	desired map[string]fileState,
	current map[string]fileState,
	previous map[string]ManifestFile,
) (map[string]fileState, map[string]ManifestFile, error) {
	desiredPaths := make([]string, 0, len(desired))
	for path := range desired {
		desiredPaths = append(desiredPaths, path)
	}

	sort.Strings(desiredPaths)

	currentPaths := make([]string, 0, len(current))
	for path := range current {
		currentPaths = append(currentPaths, path)
	}

	sort.Strings(currentPaths)

	for _, desiredPath := range desiredPaths {
		if _, found := current[desiredPath]; found {
			continue
		}

		currentPath, found, err := resolveFilesystemAlias(targetProject, desiredPath, currentPaths)
		if err != nil {
			return nil, nil, err
		}

		if !found {
			continue
		}

		current[desiredPath] = current[currentPath]
		if previousFile, found := previous[currentPath]; found {
			delete(previous, currentPath)
			previous[desiredPath] = previousFile
		}
	}

	return current, previous, nil
}

func resolveFilesystemAlias(targetProject, desiredPath string, currentPaths []string) (string, bool, error) {
	desiredTargetPath := filepath.Join(targetProject, filepath.FromSlash(desiredPath))

	desiredInfo, err := os.Stat(desiredTargetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}

		return "", false, fmt.Errorf("failed to inspect target path alias %q: %w", desiredPath, err)
	}

	if !desiredInfo.Mode().IsRegular() {
		return "", false, nil
	}

	for _, currentPath := range currentPaths {
		if !strings.EqualFold(desiredPath, currentPath) {
			continue
		}

		currentTargetPath := filepath.Join(targetProject, filepath.FromSlash(currentPath))

		currentInfo, err := os.Stat(currentTargetPath)
		if err != nil {
			return "", false, fmt.Errorf("failed to inspect existing target file %q: %w", currentPath, err)
		}

		if os.SameFile(desiredInfo, currentInfo) {
			return currentPath, true, nil
		}
	}

	return "", false, nil
}

func fileDigest(path string) (string, error) {
	file, err := os.Open(path) // #nosec G304 -- paths are discovered under validated project roots.
	if err != nil {
		return "", fmt.Errorf("failed to open project file for hashing: %w", err)
	}

	hash := sha256.New()
	_, copyErr := io.Copy(hash, file)
	closeErr := file.Close()

	if copyErr != nil {
		return "", fmt.Errorf("failed to hash project file: %w", copyErr)
	}

	if closeErr != nil {
		return "", fmt.Errorf("failed to close hashed project file: %w", closeErr)
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

func buildPlan(
	desired map[string]fileState,
	current map[string]fileState,
	previous map[string]ManifestFile,
	policy Policy,
) (Plan, []ManifestFile) {
	paths := combinedPaths(desired, previous)
	changes := make([]Change, 0, len(paths))
	ownedFiles := make([]ManifestFile, 0, len(desired))

	for _, path := range paths {
		change, owned := planPath(path, desired, current, previous, policy)
		if change != nil {
			changes = append(changes, *change)
		}

		if owned {
			ownedFiles = append(ownedFiles, ManifestFile{
				Path:   path,
				SHA256: desired[path].digest,
				Mode:   uint32(desired[path].mode.Perm()),
			})
		}
	}

	return Plan{Changes: changes}, ownedFiles
}

func combinedPaths(desired map[string]fileState, previous map[string]ManifestFile) []string {
	pathSet := make(map[string]struct{}, len(desired)+len(previous))
	for path := range desired {
		pathSet[path] = struct{}{}
	}

	for path := range previous {
		pathSet[path] = struct{}{}
	}

	paths := make([]string, 0, len(pathSet))
	for path := range pathSet {
		paths = append(paths, path)
	}

	sort.Strings(paths)

	return paths
}

func planPath(
	path string,
	desired map[string]fileState,
	current map[string]fileState,
	previous map[string]ManifestFile,
	policy Policy,
) (*Change, bool) {
	desiredFile, desiredFound := desired[path]
	currentFile, currentFound := current[path]
	previousFile, previouslyOwned := previous[path]

	if desiredFound {
		return planDesiredPath(path, desiredFile, currentFile, currentFound, previousFile, previouslyOwned, policy)
	}

	return planStalePath(path, currentFile, currentFound, previousFile, previouslyOwned, policy)
}

func planDesiredPath(
	path string,
	desired fileState,
	current fileState,
	currentFound bool,
	previous ManifestFile,
	previouslyOwned bool,
	policy Policy,
) (*Change, bool) {
	if !currentFound {
		return &Change{Path: path, Action: ActionCreate, Reason: "generated file is new"}, true
	}

	if previouslyOwned && desired.digest == current.digest && desired.mode == current.mode {
		return &Change{Path: path, Action: ActionUnchanged, Reason: "content and mode already match"}, true
	}

	if previouslyOwned && current.digest == previous.SHA256 && uint32(current.mode.Perm()) == previous.Mode {
		return &Change{Path: path, Action: ActionUpdate, Reason: "previously generated file is unchanged by the user"}, true
	}

	reason := desiredPathConflictReason(previouslyOwned)

	return policyChange(path, reason, policy)
}

func desiredPathConflictReason(previouslyOwned bool) string {
	if previouslyOwned {
		return "previously generated file was modified after generation"
	}

	return "existing file is not owned by goboot"
}

func policyChange(path, reason string, policy Policy) (*Change, bool) {
	switch policy {
	case PolicyReplace:
		return &Change{Path: path, Action: ActionUpdate, Reason: reason + "; replace policy selected"}, true
	case PolicyPreserve:
		return &Change{Path: path, Action: ActionPreserve, Reason: reason + "; preserve policy selected"}, false
	case PolicyManaged:
		return &Change{Path: path, Action: ActionConflict, Reason: reason}, false
	}

	return &Change{Path: path, Action: ActionConflict, Reason: reason}, false
}

func planStalePath(
	path string,
	current fileState,
	currentFound bool,
	previous ManifestFile,
	previouslyOwned bool,
	policy Policy,
) (*Change, bool) {
	if !previouslyOwned || !currentFound {
		return nil, false
	}

	if policy == PolicyPreserve {
		return &Change{Path: path, Action: ActionPreserve, Reason: "stale generated file preserved by policy"}, false
	}

	currentUnchanged := current.digest == previous.SHA256 && uint32(current.mode.Perm()) == previous.Mode
	if currentUnchanged || policy == PolicyReplace {
		return &Change{Path: path, Action: ActionDelete, Reason: "file is no longer generated"}, false
	}

	return &Change{Path: path, Action: ActionConflict, Reason: "stale generated file was modified after generation"}, false
}

func addManifestChange(plan Plan, targetProject string, manifestRaw []byte) Plan {
	action := ActionCreate
	reason := "ownership manifest is new"

	current, err := os.ReadFile(filepath.Join(targetProject, ManifestFileName)) // #nosec G304 -- target path is validated.
	if err == nil {
		if bytes.Equal(current, manifestRaw) {
			action = ActionUnchanged
			reason = "ownership manifest already matches"
		} else {
			action = ActionUpdate
			reason = "ownership metadata changed"
		}
	}

	plan.Changes = append(plan.Changes, Change{Path: ManifestFileName, Action: action, Reason: reason})
	sort.Slice(plan.Changes, func(firstIndex, secondIndex int) bool {
		return plan.Changes[firstIndex].Path < plan.Changes[secondIndex].Path
	})

	return plan
}
