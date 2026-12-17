// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"context"
	"encoding/json"
	"fmt"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/woozymasta/schemadoc/internal/typegen"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/tools/go/packages"
)

// loadSource follows the Go toolchain's file selection, build constraints and workspace.
func loadSource(ctx context.Context, target resolvedTarget) (*typegen.Source, error) {
	if err := module.CheckImportPath(target.PackagePath); err != nil ||
		strings.Contains(target.PackagePath, "...") {
		return nil, fmt.Errorf("invalid package path %q", target.PackagePath)
	}

	if target.PackagePath != target.ModulePath && !strings.HasPrefix(target.PackagePath, target.ModulePath+"/") {
		return nil, fmt.Errorf("package %q is outside module %q", target.PackagePath, target.ModulePath)
	}

	cfg := &packages.Config{
		Context: ctx,
		Dir:     target.ModuleDir,
		Mode:    packages.LoadSyntax | packages.NeedModule,
	}
	if target.Source == moduleSourceRemote {
		dir, err := downloadSource(ctx, target)
		if err != nil {
			return nil, err
		}

		cfg.Dir = dir

		cfg.Env = append(os.Environ(), "GOWORK=off")
	} else if outsideWorkspace(target.ModuleDir) {
		cfg.Env = append(os.Environ(), "GOWORK=off")
	}

	pkgs, err := loadChecked(cfg, target.PackagePath)
	if err != nil {
		return nil, err
	}

	if len(pkgs) != 1 {
		return nil, fmt.Errorf("expected one package for %q, got %d", target.PackagePath, len(pkgs))
	}

	pkg := pkgs[0]

	// Load local imports as roots so the type checker and documentation index use the same positions.
	// Leave third-party dependencies on export data.
	if paths := moduleImports(pkg.Types, target.ModulePath); len(paths) > 1 {
		pkgs, err = loadChecked(cfg, paths...)
		if err != nil {
			return nil, err
		}

		index := slices.IndexFunc(
			pkgs,
			func(candidate *packages.Package) bool { return candidate.PkgPath == target.PackagePath },
		)
		if index < 0 {
			return nil, fmt.Errorf("missing target %q in module declarations", target.PackagePath)
		}

		pkg = pkgs[index]
	}

	src := typegen.NewSource(pkg.Types, pkg.Fset)

	for _, candidate := range pkgs {
		if candidate != pkg && (candidate.Module == nil || candidate.Module.Path != target.ModulePath) {
			continue
		}

		for _, file := range candidate.Syntax {
			src.IndexFile(file, candidate.TypesInfo)
		}
	}

	return src, nil
}

// outsideWorkspace isolates standalone modules nested under an unrelated automatic go.work.
// Explicit GOWORK settings always take precedence.
func outsideWorkspace(dir string) bool {
	if work := os.Getenv("GOWORK"); work != "" && work != "auto" {
		return false
	}

	for parent := dir; ; parent = filepath.Dir(parent) {
		name := filepath.Join(parent, "go.work")
		if data, err := os.ReadFile(name); err == nil {
			work, err := modfile.ParseWork(name, data, nil)
			if err != nil {
				return false
			}

			for _, use := range work.Use {
				member := use.Path
				if !filepath.IsAbs(member) {
					member = filepath.Join(parent, member)
				}

				if canonical, err := filepath.EvalSymlinks(member); err == nil && canonical == dir {
					return false
				}
			}

			return true
		}

		if filepath.Dir(parent) == parent {
			return false
		}
	}
}

// downloadSource resolves a version in the module cache without writing a helper module.
func downloadSource(ctx context.Context, target resolvedTarget) (string, error) {
	if err := module.CheckPath(target.ModulePath); err != nil {
		return "", fmt.Errorf("invalid module path: %w", err)
	}

	env := append(os.Environ(), "GOWORK=off", "GO111MODULE=on")

	data, err := goCommandOutput(
		ctx,
		os.TempDir(),
		env,
		"mod",
		"download",
		"-json",
		target.ModulePath+"@"+target.ModuleVer,
	)
	if err != nil {
		return "", err
	}

	var result struct {
		Dir string `json:"dir"`
	}

	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("decode downloaded module: %w", err)
	}

	if result.Dir == "" {
		return "", fmt.Errorf("missing module directory for %s", target.ModulePath)
	}

	return result.Dir, nil
}

// moduleImports selects only packages reachable inside the target module path.
func moduleImports(root *types.Package, modulePath string) []string {
	seen := make(map[string]bool)
	paths := []string{}

	var visit func(*types.Package)

	visit = func(pkg *types.Package) {
		path := pkg.Path()
		if seen[path] || path != modulePath && !strings.HasPrefix(path, modulePath+"/") {
			return
		}

		seen[path] = true
		paths = append(paths, path)

		for _, dependency := range pkg.Imports() {
			visit(dependency)
		}
	}
	visit(root)

	return paths
}

// loadChecked rejects partial type information before indexing declarations.
func loadChecked(cfg *packages.Config, paths ...string) ([]*packages.Package, error) {
	pkgs, err := packages.Load(cfg, paths...)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", paths[0], err)
	}

	for _, candidate := range pkgs {
		if len(candidate.Errors) > 0 {
			return nil, fmt.Errorf("load %s: %w", candidate.PkgPath, candidate.Errors[0])
		}

		if candidate.Types == nil || candidate.IllTyped {
			return nil, fmt.Errorf("incomplete type information for %s", candidate.PkgPath)
		}
	}

	return pkgs, nil
}
