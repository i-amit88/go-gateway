package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func ValidateWorkingDir(path string) error {
	if strings.TrimSpace(path) == "" {
		return ErrInvalidWorkingDir
	}

	if !filepath.IsAbs(path) {
		return ErrInvalidWorkingDir
	}

	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrInvalidWorkingDir
		}

		return err
	}

	if !info.IsDir() {
		return ErrInvalidWorkingDir
	}

	return nil
}

// ValidateWorkingDirWithin verifies that path is an existing directory whose
// resolved location is the workspace root or one of its descendants.
func ValidateWorkingDirWithin(path string, root string) error {
	if err := ValidateWorkingDir(path); err != nil {
		return err
	}
	if err := ValidateWorkingDir(root); err != nil {
		return err
	}

	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ErrInvalidWorkingDir
	}
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ErrInvalidWorkingDir
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return ErrInvalidWorkingDir
	}
	return nil
}
