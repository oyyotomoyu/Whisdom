// Package storage owns file path validation and on-disk persistence for
// uploaded training materials.
package storage

import (
	"errors"
	"path"
	"strings"
)

// ValidateDestinationPath enforces the rules shared by the training-material
// config path and per-material destination paths: it must be an absolute,
// traversal-free POSIX or Windows path.
func ValidateDestinationPath(p string) error {
	if strings.TrimSpace(p) == "" {
		return errors.New("path is required")
	}
	if strings.ContainsRune(p, 0) {
		return errors.New("path cannot contain null bytes")
	}
	if !IsAbsolutePath(p) {
		return errors.New("path must be absolute (for example /training/docs/ or C:\\Whisdom\\training\\docs)")
	}
	if strings.Contains(p, "..") {
		return errors.New("path cannot contain \"..\"")
	}
	return nil
}

// IsAbsolutePath recognizes POSIX paths, Windows drive paths, and Windows UNC
// paths independent of the operating system on which the server was built.
func IsAbsolutePath(p string) bool {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\\`) {
		return true
	}
	return len(p) >= 3 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) &&
		p[1] == ':' && (p[2] == '/' || p[2] == '\\')
}

// NormalizeDestinationPath cleans a validated virtual path, preserving a
// trailing slash when the caller supplied one (destination paths are
// conventionally directory-like).
func NormalizeDestinationPath(p string) string {
	// Store Windows paths with forward slashes so normalization is stable even
	// when a config is moved between Windows and Linux hosts.
	canonical := p
	if len(p) >= 2 && (p[1] == ':' || strings.HasPrefix(p, `\\`)) {
		canonical = strings.ReplaceAll(p, `\`, "/")
	}
	cleaned := path.Clean(canonical)
	if cleaned != "/" && (strings.HasSuffix(p, "/") || strings.HasSuffix(p, `\`)) && !strings.HasSuffix(cleaned, "/") {
		cleaned += "/"
	}
	return cleaned
}
