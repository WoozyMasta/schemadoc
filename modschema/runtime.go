// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	// moduleSourceLocal selects a module directory.
	moduleSourceLocal = "local"
	// moduleSourceRemote selects a versioned module download.
	moduleSourceRemote = "remote"
)

// resolvedTarget stores normalized execution info for local or remote module.
type resolvedTarget struct {
	Source      string // selects local workspace or remote module loading
	ModulePath  string // canonical module import path
	ModuleDir   string // local root used for package loading
	ModuleVer   string // requested remote version, empty for local sources
	PackagePath string // import path containing the root type
}

// Generate returns the schema and its module-qualified source name.
// It loads a fresh package snapshot for each call.
//
//nolint:gocritic // Isolate request options from normalization.
func Generate(ctx context.Context, source Source) ([]byte, string, error) {
	var generator Generator

	return generator.Generate(ctx, source)
}

// resolveTarget resolves local/remote module source and validates options.
func resolveTarget(options *Source) (resolvedTarget, error) {
	moduleInput := strings.TrimSpace(options.Module)
	if moduleInput == "" {
		moduleInput = "."
	}

	if localDir, ok := toExistingAbsolutePath(moduleInput); ok {
		modulePath, err := modulePathFromDir(localDir)
		if err != nil {
			return resolvedTarget{}, err
		}

		packagePath := strings.TrimSpace(options.Package)
		if packagePath == "" {
			packagePath = modulePath
		}

		return resolvedTarget{
			Source:      moduleSourceLocal,
			ModulePath:  modulePath,
			ModuleDir:   filepath.ToSlash(localDir),
			PackagePath: packagePath,
		}, nil
	}

	if modulePath, version, ok := parseRemoteModuleSpec(moduleInput); ok {
		if err := validateRemoteModulePath(modulePath); err != nil {
			return resolvedTarget{}, err
		}

		packagePath := strings.TrimSpace(options.Package)
		if packagePath == "" {
			packagePath = modulePath
		}

		return resolvedTarget{
			Source:      moduleSourceRemote,
			ModulePath:  modulePath,
			ModuleVer:   version,
			PackagePath: packagePath,
		}, nil
	}

	if looksLikeRemoteModulePath(moduleInput) {
		return resolvedTarget{}, fmt.Errorf(
			"remote module %q must include explicit version (for example: %s@v1.2.3 or %s@latest)",
			moduleInput, moduleInput, moduleInput,
		)
	}

	return resolvedTarget{}, fmt.Errorf(
		"module %q not found on disk and is not valid remote module reference",
		moduleInput,
	)
}

// parseRemoteModuleSpec parses "path@version" input.
func parseRemoteModuleSpec(value string) (string, string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", "", false
	}

	at := strings.LastIndex(trimmed, "@")
	if at <= 0 || at == len(trimmed)-1 {
		return "", "", false
	}

	modulePath := strings.TrimSpace(trimmed[:at])
	version := strings.TrimSpace(trimmed[at+1:])

	if modulePath == "" || version == "" {
		return "", "", false
	}

	return modulePath, version, true
}

// looksLikeRemoteModulePath reports whether value resembles module import path.
func looksLikeRemoteModulePath(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}

	if strings.ContainsAny(trimmed, " \t\r\n\\") {
		return false
	}

	parts := strings.Split(trimmed, "/")
	if len(parts) < 2 {
		return false
	}

	return strings.Contains(parts[0], ".") || parts[0] == "gopkg.in"
}

// validateRemoteModulePath performs basic fast remote path validation.
func validateRemoteModulePath(modulePath string) error {
	if !looksLikeRemoteModulePath(modulePath) {
		return fmt.Errorf("invalid remote module path %q", modulePath)
	}

	if strings.Contains(modulePath, "//") {
		return fmt.Errorf("invalid remote module path %q: empty path segment", modulePath)
	}

	parts := strings.Split(modulePath, "/")
	for index := range parts {
		part := strings.TrimSpace(parts[index])
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("invalid remote module path %q", modulePath)
		}

		if strings.Contains(part, "@") {
			return fmt.Errorf("invalid remote module path %q", modulePath)
		}
	}

	return nil
}

// modulePathFromDir resolves module path from local module directory.
func modulePathFromDir(moduleDir string) (string, error) {
	goModPath := filepath.Join(moduleDir, "go.mod")
	if _, err := os.Stat(goModPath); err != nil {
		return "", fmt.Errorf("local module dir %q must contain go.mod: %w", moduleDir, err)
	}

	content, err := os.ReadFile(goModPath)
	if err != nil {
		return "", fmt.Errorf("read %q: %w", goModPath, err)
	}

	parsed, err := modfile.Parse(goModPath, content, nil)
	if err != nil {
		return "", fmt.Errorf("%w %q: %w", ErrInvalidModuleFile, goModPath, err)
	}

	if parsed.Module == nil || parsed.Module.Mod.Path == "" {
		return "", fmt.Errorf("%w %q: module directive is required", ErrInvalidModuleFile, goModPath)
	}

	return parsed.Module.Mod.Path, nil
}

// toExistingAbsolutePath normalizes path and verifies that it exists.
func toExistingAbsolutePath(value string) (string, bool) {
	absolutePath, err := filepath.Abs(strings.TrimSpace(value))
	if err != nil {
		return "", false
	}

	absolutePath = filepath.Clean(absolutePath)
	if absolutePath == "" {
		return "", false
	}

	if _, err := os.Stat(absolutePath); err != nil {
		return "", false
	}

	return absolutePath, true
}
