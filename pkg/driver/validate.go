package driver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ValidateLayerID rejects layer identifiers that can escape a driver root.
func ValidateLayerID(id string) error {
	if id == "" || len(id) > 256 || id == "." || id == ".." {
		return fmt.Errorf("%w: invalid layer id", ErrInvalidRequest)
	}
	for _, char := range id {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' {
			continue
		}
		switch char {
		case '.', '_', ':', '+', '-':
			continue
		}
		return fmt.Errorf("%w: invalid layer id %q", ErrInvalidRequest, id)
	}
	return nil
}

// ValidateLayerIDs validates a complete layer set and rejects duplicates.
func ValidateLayerIDs(ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: no layers", ErrInvalidRequest)
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if err := ValidateLayerID(id); err != nil {
			return err
		}
		if _, exists := seen[id]; exists {
			return fmt.Errorf("%w: duplicate layer %q", ErrInvalidRequest, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

// ValidateDriverPath checks that a driver result stays below its assigned root.
func ValidateDriverPath(root, name string) (string, error) {
	if root == "" || name == "" {
		return "", fmt.Errorf("%w: empty driver path", ErrInvalidRequest)
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absoluteName, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	resolvedRoot, err := filepath.EvalSymlinks(absoluteRoot)
	if err != nil {
		return "", err
	}
	resolvedName, err := filepath.EvalSymlinks(absoluteName)
	if err != nil {
		return "", err
	}
	validated, ok, err := driverPathBelowRoot(resolvedRoot, resolvedName)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%w: driver path escapes its root", ErrInvalidRequest)
	}
	info, err := os.Lstat(validated)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("storage: driver path is not a directory")
	}
	return validated, nil
}

func driverPathBelowRoot(root, name string) (string, bool, error) {
	if relative, err := filepath.Rel(root, name); err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return name, true, nil
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return "", false, err
	}
	current := name
	parts := make([]string, 0, 8)
	for {
		info, statErr := os.Stat(current)
		if statErr != nil {
			return "", false, statErr
		}
		if os.SameFile(rootInfo, info) {
			candidate := root
			for index := len(parts) - 1; index >= 0; index-- {
				candidate = filepath.Join(candidate, parts[index])
			}
			resolved, resolveErr := filepath.EvalSymlinks(candidate)
			if resolveErr != nil {
				return "", false, resolveErr
			}
			relative, relativeErr := filepath.Rel(root, resolved)
			if relativeErr != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
				return "", false, nil
			}
			resolvedInfo, statErr := os.Stat(resolved)
			if statErr != nil {
				return "", false, statErr
			}
			nameInfo, statErr := os.Stat(name)
			if statErr != nil {
				return "", false, statErr
			}
			if !os.SameFile(resolvedInfo, nameInfo) {
				return "", false, nil
			}
			return resolved, true, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", false, nil
		}
		parts = append(parts, filepath.Base(current))
		current = parent
	}
}
