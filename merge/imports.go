// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package merge

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/woozymasta/schemadoc/internal/pointer"
)

const (
	// ImportConflictReplace replaces existing target definition.
	ImportConflictReplace ImportConflict = "replace"
	// ImportConflictMerge merges source definition into existing target definition.
	ImportConflictMerge ImportConflict = "merge"
	// ImportConflictKeep keeps existing target definition and skips source.
	ImportConflictKeep ImportConflict = "keep"
	// ImportConflictError fails when target definition already exists.
	ImportConflictError ImportConflict = "error"
)

const (
	// RenameNone preserves definition names.
	RenameNone RenameMode = "none"
	// RenamePrefix prepends the configured value.
	RenamePrefix RenameMode = "prefix"
	// RenameSuffix appends the configured value.
	RenameSuffix RenameMode = "suffix"
)

// RenameMode selects how imported definitions are renamed.
type RenameMode string

// ImportConflict controls collisions with existing or planned definitions.
type ImportConflict string

// DefsImportRename configures imported definition key rename strategy.
type DefsImportRename struct {
	// Mode selects rename strategy: none, prefix, suffix.
	Mode RenameMode

	// Value is prefix/suffix value for selected rename mode.
	Value string
}

// DefsImport describes one high-level `$defs` import plan.
type DefsImport struct {
	// SourcePath is source schema file path.
	SourcePath string

	// SourceDefs points to source defs object. Default is /$defs.
	SourceDefs string

	// TargetDefs points to target defs object. Default is /$defs.
	TargetDefs string

	// Rename configures imported definition name transformation.
	Rename DefsImportRename

	// Conflict selects conflict mode:
	// replace, merge, keep, error.
	Conflict ImportConflict
}

// PlanImports expands high-level defs imports into low-level merge actions.
func PlanImports(targetRoot any, imports []DefsImport, loader SourceLoader) ([]Action, error) {
	if len(imports) == 0 {
		return nil, nil
	}

	actions := make([]Action, 0, len(imports)*8)
	planned := make(map[string]struct{}, len(imports)*8)

	for importIndex, item := range imports {
		sourcePath := strings.TrimSpace(item.SourcePath)
		if sourcePath == "" {
			return nil, fmt.Errorf("imports[%d].source_path is required", importIndex)
		}

		sourceDefsPointer := cmp.Or(
			strings.TrimSpace(item.SourceDefs),
			"/$defs",
		)
		targetDefsPointer := cmp.Or(
			strings.TrimSpace(item.TargetDefs),
			"/$defs",
		)
		conflictMode := operation(item.Conflict, ImportConflictError)

		sourceRoot, err := loader.load(sourcePath)
		if err != nil {
			return nil, fmt.Errorf("imports[%d]: load source %q: %w", importIndex, sourcePath, err)
		}

		sourceRoot, err = cloneNode(sourceRoot)
		if err != nil {
			return nil, err
		}

		sourceDefsNode, err := nodeAtPointer(sourceRoot, sourceDefsPointer)
		if err != nil {
			return nil, fmt.Errorf("imports[%d]: source_defs %q: %w", importIndex, sourceDefsPointer, err)
		}

		sourceDefs, ok := sourceDefsNode.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("imports[%d]: source_defs %q must point to object", importIndex, sourceDefsPointer)
		}

		defNames := make([]string, 0, len(sourceDefs))
		for defName := range sourceDefs {
			defNames = append(defNames, defName)
		}

		sort.Strings(defNames)

		if err := relocateDefinitions(sourceDefs, sourceDefsPointer, targetDefsPointer, item.Rename); err != nil {
			return nil, fmt.Errorf("imports[%d]: %w", importIndex, err)
		}

		for _, sourceDefName := range defNames {
			targetDefName, err := applyImportRename(sourceDefName, item.Rename)
			if err != nil {
				return nil, fmt.Errorf("imports[%d]: rename %q: %w", importIndex, sourceDefName, err)
			}

			sourceDefPointer := joinPointer(sourceDefsPointer, sourceDefName)
			targetDefPointer := joinPointer(targetDefsPointer, targetDefName)
			targetExists := pointerExists(targetRoot, targetDefPointer)

			if _, ok := planned[targetDefPointer]; ok {
				targetExists = true
			}

			switch conflictMode {
			case ImportConflictError:
				if targetExists {
					return nil, fmt.Errorf(
						"imports[%d]: target %q already exists (definition %q)",
						importIndex,
						targetDefPointer,
						sourceDefName,
					)
				}

				actions = append(actions, Action{
					Type:          NodeOpReplace,
					SourcePath:    sourcePath,
					Source:        sourceRoot,
					SourcePointer: sourceDefPointer,
					TargetPointer: targetDefPointer,
				})

			case ImportConflictKeep:
				if targetExists {
					continue
				}

				actions = append(actions, Action{
					Type:          NodeOpReplace,
					SourcePath:    sourcePath,
					Source:        sourceRoot,
					SourcePointer: sourceDefPointer,
					TargetPointer: targetDefPointer,
				})

			case ImportConflictReplace:
				actions = append(actions, Action{
					Type:          NodeOpReplace,
					SourcePath:    sourcePath,
					Source:        sourceRoot,
					SourcePointer: sourceDefPointer,
					TargetPointer: targetDefPointer,
				})

			case ImportConflictMerge:
				actions = append(actions, Action{
					Type:          NodeOpMerge,
					SourcePath:    sourcePath,
					Source:        sourceRoot,
					SourcePointer: sourceDefPointer,
					TargetPointer: targetDefPointer,
					ObjectOp:      ObjectOpMerge,
					ArrayOp:       ArrayOpReplace,
				})

			default:
				return nil, fmt.Errorf(
					"imports[%d]: unsupported conflict mode %q",
					importIndex,
					conflictMode,
				)
			}

			planned[targetDefPointer] = struct{}{}
		}
	}

	return actions, nil
}

// applyImportRename applies one import rename strategy to source definition key.
func applyImportRename(sourceName string, rename DefsImportRename) (string, error) {
	sourceName = strings.TrimSpace(sourceName)
	if sourceName == "" {
		return "", errors.New("source definition name is empty")
	}

	mode := operation(rename.Mode, RenameNone)
	value := strings.TrimSpace(rename.Value)

	switch mode {
	case RenameNone:
		return sourceName, nil

	case RenamePrefix:
		return value + sourceName, nil

	case RenameSuffix:
		return sourceName + value, nil

	default:
		return "", fmt.Errorf("unsupported rename mode %q", mode)
	}
}

// pointerExists reports whether node exists at selected JSON pointer.
func pointerExists(root any, pointer string) bool {
	_, err := nodeAtPointer(root, pointer)

	return err == nil
}

// joinPointer appends escaped key to base pointer.
func joinPointer(base, key string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "/"
	}

	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	}

	if base != "/" {
		base = strings.TrimSuffix(base, "/")
	}

	escaped := pointer.Escape(key)
	if base == "/" {
		return "/" + escaped
	}

	return base + "/" + escaped
}

// relocateDefinitions rewrites only local links owned by the imported resource.
func relocateDefinitions(defs map[string]any, from, to string, rename DefsImportRename) error {
	src, err := pointerTokens(from)
	if err != nil {
		return err
	}

	dst, err := pointerTokens(to)
	if err != nil {
		return err
	}

	if from == to && operation(rename.Mode, RenameNone) == RenameNone {
		return nil
	}

	rewrite := func(node map[string]any, key string) error {
		ref := node[key].(string)
		if !strings.HasPrefix(ref, "#") {
			return nil
		}

		parts, err := pointer.Fragment(ref)
		if err != nil || len(parts) <= len(src) || !slices.Equal(parts[:len(src)], src) {
			return fmt.Errorf("cannot relocate reference %q outside %s", ref, from)
		}

		name := parts[len(src)]
		if _, ok := defs[name]; !ok {
			return fmt.Errorf("missing imported definition %q", name)
		}

		target, err := applyImportRename(name, rename)
		if err != nil {
			return err
		}

		node[key] = pointer.Reference(slices.Concat(dst, []string{target}, parts[len(src)+1:])...)

		return nil
	}

	for _, value := range defs {
		if sub, ok := value.(map[string]any); ok && sub["$id"] != nil {
			continue
		}

		if err := pointer.Walk(value, false, rewrite); err != nil {
			return err
		}
	}

	return nil
}
