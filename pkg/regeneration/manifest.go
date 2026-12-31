package regeneration

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const maximumManifestMode = 0o777

func readManifest(projectPath string) (*Manifest, error) {
	manifestPath := filepath.Join(projectPath, ManifestFileName)

	info, err := os.Lstat(manifestPath) // #nosec G703 -- validated projectPath and fixed manifest name.
	if errors.Is(err, os.ErrNotExist) {
		return &Manifest{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("failed to inspect regeneration manifest: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("regeneration manifest must be a regular file: %q", manifestPath)
	}

	content, err := os.ReadFile(manifestPath) // #nosec G304,G703 -- validated projectPath and fixed manifest name.
	if err != nil {
		return nil, fmt.Errorf("failed to read regeneration manifest: %w", err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)

	manifest, err := decodeManifestDocument(decoder)
	if err != nil {
		return nil, err
	}

	for index := range manifest.Files {
		manifest.Files[index].Path = normalizeManifestPath(projectPath, manifest.Files[index].Path)
	}

	err = validateManifest(manifest)
	if err != nil {
		return nil, err
	}

	return &manifest, nil
}

func decodeManifestDocument(decoder *yaml.Decoder) (Manifest, error) {
	var manifest Manifest

	err := decoder.Decode(&manifest)
	if err != nil && !errors.Is(err, io.EOF) {
		return Manifest{}, fmt.Errorf("failed to decode regeneration manifest: %w", err)
	}

	if err == nil {
		if err = rejectTrailingYAMLDocument(decoder); err != nil {
			return Manifest{}, err
		}
	}

	return manifest, nil
}

func rejectTrailingYAMLDocument(decoder *yaml.Decoder) error {
	var extra any

	err := decoder.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}

	if err == nil {
		return errors.New("failed to decode regeneration manifest: unexpected trailing YAML document")
	}

	return fmt.Errorf("failed to decode regeneration manifest: %w", err)
}

func validateManifest(manifest Manifest) error {
	if manifest.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("unsupported regeneration manifest schema: %d", manifest.SchemaVersion)
	}

	seenPaths := make(map[string]struct{}, len(manifest.Files))

	for _, file := range manifest.Files {
		if err := validateManifestPath(file.Path); err != nil {
			return err
		}

		if _, found := seenPaths[file.Path]; found {
			return fmt.Errorf("duplicate path in regeneration manifest: %q", file.Path)
		}

		seenPaths[file.Path] = struct{}{}

		digest, err := hex.DecodeString(file.SHA256)
		if err != nil || len(digest) != sha256.Size {
			return fmt.Errorf("invalid SHA-256 for manifest path %q", file.Path)
		}

		if file.Mode > maximumManifestMode {
			return fmt.Errorf("invalid file mode for manifest path %q: %o", file.Path, file.Mode)
		}
	}

	return nil
}

func normalizeManifestPath(projectPath, rawPath string) string {
	if runtime.GOOS != "windows" && strings.Contains(rawPath, `\`) {
		if validateManifestPath(rawPath) == nil {
			// #nosec G703 -- validateManifestPath rejects traversal and absolute paths.
			if _, err := os.Lstat(filepath.Join(projectPath, rawPath)); err == nil {
				return rawPath
			}
		}
	}

	return strings.ReplaceAll(rawPath, `\`, "/")
}

func validateManifestPath(path string) error {
	cleanPath := pathpkg.Clean(path)
	if path == "" || path == "." || pathpkg.IsAbs(path) || hasWindowsVolumePrefix(path) ||
		cleanPath != path || strings.HasPrefix(cleanPath, "../") || cleanPath == ".." ||
		strings.EqualFold(path, ManifestFileName) {
		return fmt.Errorf("invalid path in regeneration manifest: %q", path)
	}

	return nil
}

func hasWindowsVolumePrefix(path string) bool {
	if len(path) < 2 || path[1] != ':' {
		return false
	}

	return path[0] >= 'a' && path[0] <= 'z' || path[0] >= 'A' && path[0] <= 'Z'
}

func encodeManifest(manifest Manifest) ([]byte, error) {
	slices.SortFunc(manifest.Files, func(first, second ManifestFile) int {
		return cmp.Compare(first.Path, second.Path)
	})
	manifest.Services = sortedServices(manifest.Services)

	content, err := yaml.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("failed to encode regeneration manifest: %w", err)
	}

	return content, nil
}

func manifestFileMap(manifest *Manifest) map[string]ManifestFile {
	if manifest == nil {
		return map[string]ManifestFile{}
	}

	files := make(map[string]ManifestFile, len(manifest.Files))
	for _, file := range manifest.Files {
		files[file.Path] = file
	}

	return files
}
