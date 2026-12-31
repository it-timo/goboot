package regeneration

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/it-timo/goboot/pkg/goboottypes"
)

const ownerRWXPermissions fs.FileMode = 0o700

func applyTransaction(request Request, prepared preparedPlan) (returnErr error) {
	targetParent := filepath.Dir(request.TargetProject)

	// #nosec G301 -- scaffold output parent uses goboot's standard DirPerm (0755).
	err := os.MkdirAll(targetParent, goboottypes.DirPerm)
	if err != nil {
		return fmt.Errorf("failed to create target parent: %w", err)
	}

	candidatePath, err := os.MkdirTemp(targetParent, ".goboot-candidate-*")
	if err != nil {
		return fmt.Errorf("failed to create transaction candidate: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			if err := removeTransactionTree(candidatePath); err != nil {
				returnErr = errors.Join(returnErr, fmt.Errorf("failed to clean up transaction candidate: %w", err))
			}
		}
	}()

	err = prepareCandidate(request, prepared, candidatePath)
	if err != nil {
		return err
	}

	err = swapProject(candidatePath, request.TargetProject)
	if err != nil {
		return err
	}

	committed = true

	return nil
}

func prepareCandidate(request Request, prepared preparedPlan, candidatePath string) error {
	if projectDirectoryExists(request.TargetProject) {
		err := copyTree(request.TargetProject, candidatePath)
		if err != nil {
			return fmt.Errorf("failed to copy current project into transaction: %w", err)
		}
	}

	err := copyStagedDirectories(request.StagedProject, candidatePath)
	if err != nil {
		return err
	}

	err = applyChanges(candidatePath, request.StagedProject, prepared.plan)
	if err != nil {
		return err
	}

	manifestPath := filepath.Join(candidatePath, ManifestFileName)

	err = os.Remove(manifestPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to replace ownership manifest: %w", err)
	}

	// #nosec G306 -- ownership manifest is committed repository metadata (0644).
	err = os.WriteFile(manifestPath, prepared.manifestRaw, goboottypes.FilePerm)
	if err != nil {
		return fmt.Errorf("failed to write ownership manifest: %w", err)
	}

	// #nosec G302 -- ownership manifest is committed repository metadata (0644).
	err = os.Chmod(manifestPath, goboottypes.FilePerm)
	if err != nil {
		return fmt.Errorf("failed to set ownership manifest mode: %w", err)
	}

	return restoreCandidateModes(candidatePath, request.StagedProject, request.TargetProject)
}

func restoreCandidateModes(candidatePath, stagedProject, targetProject string) error {
	type directoryMode struct {
		path string
		mode fs.FileMode
	}

	var directories []directoryMode

	err := filepath.WalkDir(candidatePath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if !entry.IsDir() {
			return nil
		}

		relativePath, err := filepath.Rel(candidatePath, path)
		if err != nil {
			return fmt.Errorf("failed to resolve candidate directory path: %w", err)
		}

		mode, err := candidateDirectoryMode(relativePath, stagedProject, targetProject)
		if err != nil {
			return err
		}

		directories = append(directories, directoryMode{path: path, mode: mode})

		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to inspect candidate directories: %w", err)
	}

	for _, directory := range slices.Backward(directories) {
		err = os.Chmod(directory.path, directory.mode.Perm())
		if err != nil {
			return fmt.Errorf("failed to restore directory mode for %q: %w", directory.path, err)
		}
	}

	return nil
}

func candidateDirectoryMode(relativePath, stagedProject, targetProject string) (fs.FileMode, error) {
	if relativePath == "." {
		modeSource := stagedProject
		if projectDirectoryExists(targetProject) {
			modeSource = targetProject
		}

		info, err := os.Stat(modeSource)
		if err != nil {
			return 0, fmt.Errorf("failed to inspect project root mode: %w", err)
		}

		return info.Mode().Perm(), nil
	}

	targetPath := filepath.Join(targetProject, relativePath)

	info, err := os.Stat(targetPath)
	if err == nil {
		if !info.IsDir() {
			return 0, fmt.Errorf("existing project path is not a directory: %q", targetPath)
		}

		return info.Mode().Perm(), nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("failed to inspect existing directory %q: %w", targetPath, err)
	}

	stagedPath := filepath.Join(stagedProject, relativePath)

	info, err = os.Stat(stagedPath)
	if err != nil {
		return 0, fmt.Errorf("failed to inspect staged directory %q: %w", stagedPath, err)
	}

	if !info.IsDir() {
		return 0, fmt.Errorf("staged project path is not a directory: %q", stagedPath)
	}

	return info.Mode().Perm(), nil
}

func projectDirectoryExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

func applyChanges(candidatePath, stagedProject string, plan Plan) error {
	for _, change := range plan.Changes {
		if change.Path == ManifestFileName {
			continue
		}

		switch change.Action {
		case ActionCreate, ActionUpdate:
			targetPath := filepath.Join(candidatePath, filepath.FromSlash(change.Path))

			err := applyFileChange(
				change.Action,
				filepath.Join(stagedProject, filepath.FromSlash(change.Path)),
				targetPath,
			)
			if err != nil {
				return fmt.Errorf("failed to apply %s for %q: %w", change.Action, change.Path, err)
			}
		case ActionDelete:
			err := os.Remove(filepath.Join(candidatePath, filepath.FromSlash(change.Path)))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("failed to delete stale file %q: %w", change.Path, err)
			}
		case ActionPreserve, ActionUnchanged:
			continue
		case ActionConflict:
			return errors.New("refusing to apply a plan containing conflicts")
		}
	}

	return nil
}

func applyFileChange(action Action, sourcePath, targetPath string) error {
	if action == ActionUpdate {
		err := os.Remove(targetPath)
		if err != nil {
			return fmt.Errorf("failed to remove candidate file before update: %w", err)
		}
	}

	return copyFile(sourcePath, targetPath)
}

func copyStagedDirectories(stagedProject, candidatePath string) error {
	err := filepath.WalkDir(stagedProject, func(sourcePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if !entry.IsDir() {
			return nil
		}

		relativePath, err := filepath.Rel(stagedProject, sourcePath)
		if err != nil {
			return fmt.Errorf("failed to resolve staged directory path: %w", err)
		}

		if relativePath == "." {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("failed to inspect staged directory: %w", err)
		}

		targetPath := filepath.Join(candidatePath, relativePath)

		err = os.MkdirAll(targetPath, info.Mode().Perm()|ownerRWXPermissions)
		if err != nil {
			return fmt.Errorf("failed to create staged directory %q: %w", relativePath, err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to preserve staged directories: %w", err)
	}

	return nil
}

func copyTree(sourceRoot, targetRoot string) error {
	err := filepath.WalkDir(sourceRoot, func(sourcePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not supported in regeneration trees: %q", sourcePath)
		}

		relativePath, err := filepath.Rel(sourceRoot, sourcePath)
		if err != nil {
			return fmt.Errorf("failed to resolve copied project path: %w", err)
		}

		if relativePath == "." {
			return nil
		}

		targetPath := filepath.Join(targetRoot, relativePath)

		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("failed to inspect copied project entry: %w", err)
		}

		if entry.IsDir() {
			err = os.MkdirAll(targetPath, info.Mode().Perm()|ownerRWXPermissions)
			if err != nil {
				return fmt.Errorf("failed to create copied project directory: %w", err)
			}

			return nil
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular files are not supported in regeneration trees: %q", sourcePath)
		}

		return copyFile(sourcePath, targetPath)
	})
	if err != nil {
		return fmt.Errorf("failed to walk copied project tree: %w", err)
	}

	return nil
}

// CopyProjectTree copies a project tree while preserving regular-file modes.
func CopyProjectTree(sourceProject, destinationProject string) error {
	if err := validateProjectPaths(sourceProject, destinationProject); err != nil {
		return fmt.Errorf("invalid project copy paths: %w", err)
	}

	info, err := os.Lstat(sourceProject)
	if err != nil {
		return fmt.Errorf("failed to inspect project copy source: %w", err)
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("project copy source is not a directory: %q", sourceProject)
	}

	_, err = os.Lstat(destinationProject)
	if err == nil {
		return fmt.Errorf("project copy destination already exists: %q", destinationProject)
	}

	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to inspect project copy destination: %w", err)
	}

	// #nosec G301 -- copied project root uses goboot's standard DirPerm (0755).
	err = os.MkdirAll(destinationProject, goboottypes.DirPerm)
	if err != nil {
		return fmt.Errorf("failed to create project copy destination: %w", err)
	}

	err = copyTree(sourceProject, destinationProject)
	if err != nil {
		return fmt.Errorf("failed to copy project tree: %w", err)
	}

	return nil
}

// CopyProjectTreeIfExists copies a project tree under its regeneration lock.
// It returns false when the source project does not exist.
func CopyProjectTreeIfExists(sourceProject, destinationProject string) (bool, error) {
	if err := validateProjectPaths(sourceProject, destinationProject); err != nil {
		return false, fmt.Errorf("invalid project copy paths: %w", err)
	}

	parentInfo, err := os.Stat(filepath.Dir(sourceProject))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("failed to inspect project copy source parent: %w", err)
	}

	if !parentInfo.IsDir() {
		return false, fmt.Errorf("project copy source parent is not a directory: %q", filepath.Dir(sourceProject))
	}

	unlock, err := acquireProjectLock(sourceProject)
	if err != nil {
		return false, err
	}

	copied, copyErr := copyProjectTreeIfExistsLocked(sourceProject, destinationProject)

	unlockErr := unlock()
	if unlockErr != nil {
		unlockErr = fmt.Errorf("failed to release project copy lock: %w", unlockErr)
	}

	return copied, errors.Join(copyErr, unlockErr)
}

func copyProjectTreeIfExistsLocked(sourceProject, destinationProject string) (bool, error) {
	sourceInfo, err := os.Lstat(sourceProject)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("failed to inspect project copy source: %w", err)
	}

	if !sourceInfo.IsDir() || sourceInfo.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("project copy source is not a directory: %q", sourceProject)
	}

	if err := CopyProjectTree(sourceProject, destinationProject); err != nil {
		return false, fmt.Errorf("failed to copy project tree: %w", err)
	}

	return true, nil
}

func copyFile(sourcePath, targetPath string) error {
	// #nosec G301 -- copied file parent directory uses goboot's standard DirPerm (0755).
	err := os.MkdirAll(filepath.Dir(targetPath), goboottypes.DirPerm)
	if err != nil {
		return fmt.Errorf("failed to create copied file parent: %w", err)
	}

	source, err := os.Open(sourcePath) // #nosec G304 -- paths are confined to validated transaction trees.
	if err != nil {
		return fmt.Errorf("failed to open copied source file: %w", err)
	}

	info, err := source.Stat()
	if err != nil {
		_ = source.Close()

		return fmt.Errorf("failed to inspect copied source file: %w", err)
	}

	// #nosec G304 -- target is confined to the transaction tree.
	target, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		_ = source.Close()

		return fmt.Errorf("failed to open copied target file: %w", err)
	}

	_, copyErr := io.Copy(target, source)
	sourceCloseErr := source.Close()
	targetCloseErr := target.Close()

	if copyErr != nil {
		return fmt.Errorf("failed to copy file contents: %w", copyErr)
	}

	if sourceCloseErr != nil {
		return fmt.Errorf("failed to close copied source file: %w", sourceCloseErr)
	}

	if targetCloseErr != nil {
		return fmt.Errorf("failed to close copied target file: %w", targetCloseErr)
	}

	err = os.Chmod(targetPath, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("failed to set copied target mode: %w", err)
	}

	return nil
}

func swapProject(candidatePath, targetProject string) error {
	if !projectDirectoryExists(targetProject) {
		err := os.Rename(candidatePath, targetProject)
		if err != nil {
			return fmt.Errorf("failed to commit new project transaction: %w", err)
		}

		return nil
	}

	backupPath, err := reserveBackupPath(filepath.Dir(targetProject))
	if err != nil {
		return err
	}

	err = os.Rename(targetProject, backupPath)
	if err != nil {
		return fmt.Errorf("failed to move current project to transaction backup: %w", err)
	}

	err = os.Rename(candidatePath, targetProject)
	if err != nil {
		rollbackErr := os.Rename(backupPath, targetProject)
		if rollbackErr != nil {
			return fmt.Errorf("failed to commit transaction and rollback: %w", errors.Join(err, rollbackErr))
		}

		return fmt.Errorf("failed to commit transaction; previous project restored: %w", err)
	}

	err = removeTransactionTree(backupPath)
	if err != nil {
		return fmt.Errorf("transaction committed but backup cleanup failed: %w", err)
	}

	return nil
}

func removeTransactionTree(path string) error {
	removeErr := os.RemoveAll(path)
	if removeErr == nil {
		return nil
	}

	_, statErr := os.Lstat(path)
	if errors.Is(statErr, os.ErrNotExist) {
		return nil
	}

	permissionErr := makeTransactionTreeRemovable(path)

	removeErr = os.RemoveAll(path)
	if removeErr != nil {
		return fmt.Errorf(
			"failed to remove transaction tree: %w",
			errors.Join(removeErr, permissionErr),
		)
	}

	return nil
}

func makeTransactionTreeRemovable(path string) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return fmt.Errorf("failed to open transaction tree for cleanup: %w", err)
	}

	var chmodErrors []error

	walkErr := filepath.WalkDir(path, func(walkPath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if !entry.IsDir() {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("failed to inspect transaction directory: %w", err)
		}

		relativePath, err := filepath.Rel(path, walkPath)
		if err != nil {
			return fmt.Errorf("failed to resolve transaction directory path: %w", err)
		}

		err = root.Chmod(relativePath, info.Mode().Perm()|ownerRWXPermissions)
		if err != nil {
			chmodErrors = append(chmodErrors, fmt.Errorf("failed to make transaction directory removable: %w", err))
		}

		return nil
	})
	closeErr := root.Close()

	var cleanupErrors []error
	if walkErr != nil {
		cleanupErrors = append(cleanupErrors, fmt.Errorf("failed to prepare transaction tree cleanup: %w", walkErr))
	}

	if closeErr != nil {
		cleanupErrors = append(
			cleanupErrors,
			fmt.Errorf("failed to close transaction tree after cleanup preparation: %w", closeErr),
		)
	}

	return errors.Join(append(cleanupErrors, chmodErrors...)...)
}

func reserveBackupPath(parent string) (string, error) {
	backupPath, err := os.MkdirTemp(parent, ".goboot-backup-*")
	if err != nil {
		return "", fmt.Errorf("failed to reserve transaction backup: %w", err)
	}

	err = os.Remove(backupPath)
	if err != nil {
		return "", fmt.Errorf("failed to prepare transaction backup: %w", err)
	}

	return backupPath, nil
}
