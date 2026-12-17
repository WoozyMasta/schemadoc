// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/woozymasta/jamle"
	"github.com/woozymasta/jamle/yaml"
	"github.com/woozymasta/schemadoc/merge"
)

// schemaMergePlan describes resolved merge execution plan.
type schemaMergePlan struct {
	SourcePath           string             // base schema selected after applying CLI overrides
	TargetPath           string             // destination resolved from the command and config
	Format               string             // serialization format for the merged schema
	Actions              []merge.Action     // ordered operations applied to the base
	Imports              []merge.DefsImport // definition sets to import before applying actions
	Check                bool               // reports differences without writing files
	InPlace              bool               // writes the result back to the source file
	PruneUnreachableDefs bool               // drops definitions that the result cannot reach
}

// schemaMergeConfigFile describes merge config for merge subcommand.
type schemaMergeConfigFile struct {
	// SourcePath is base schema source path.
	SourcePath string `json:"source,omitempty"`

	// TargetPath is optional output path.
	TargetPath string `json:"target,omitempty"`

	// Format selects output format.
	Format string `json:"format,omitempty"`

	// Actions lists merge operations.
	Actions []merge.Action `json:"actions,omitempty"`

	// Check enables diff-only output mode.
	Check bool `json:"check,omitempty"`

	// InPlace writes output into source path.
	InPlace bool `json:"inplace,omitempty"`

	// PruneUnreachableDefs removes unreachable defs after merge.
	PruneUnreachableDefs bool `json:"prune_unreachable_defs,omitempty"`
}

// Execute runs merge subcommand.
func (command *schemaMergeCommand) Execute(_ []string) error {
	return command.runner.runSchemaMerge(
		command.Args.Input,
		command.Args.Output,
		command.MergeFlags,
	)
}

// runSchemaMerge executes schema merge request and writes result to output.
func (runner *cliRunner) runSchemaMerge(
	inputPath string,
	outputPath string,
	flags schemaMergeFlags,
) error {
	runner.logf(
		"merge: input=%s output=%s check=%t inplace=%t",
		firstNonEmpty(strings.TrimSpace(inputPath), "-"),
		firstNonEmpty(strings.TrimSpace(outputPath), "-"),
		flags.Check,
		flags.InPlace,
	)

	plan, err := buildSchemaMergePlan(inputPath, outputPath, flags)
	if err != nil {
		return err
	}

	if err := runner.executeSchemaMergePlan(&plan, nil); err != nil {
		return err
	}

	runner.logf("merge: ok")

	return nil
}

// UnmarshalFlag parses one mapping value in form key=value.
func (value *schemaMergeMap) UnmarshalFlag(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("empty mapping value")
	}

	key, mappedValue, ok := strings.Cut(trimmed, "=")
	if !ok {
		return fmt.Errorf("invalid mapping %q: expected key=value", raw)
	}

	key = strings.TrimSpace(key)
	mappedValue = strings.TrimSpace(mappedValue)

	if key == "" {
		return fmt.Errorf("invalid mapping %q: empty key", raw)
	}

	if mappedValue == "" {
		return fmt.Errorf("invalid mapping %q: empty value", raw)
	}

	if *value == nil {
		*value = make(map[string]string)
	}

	(*value)[key] = mappedValue

	return nil
}

// executeSchemaMergePlan runs merge plan and writes/checks output.
func (runner *cliRunner) executeSchemaMergePlan(plan *schemaMergePlan, input []byte) error {
	sourcePath := strings.TrimSpace(plan.SourcePath)
	if sourcePath == "" {
		return merge.ErrSourcePathRequired
	}

	var (
		root any
		err  error
	)

	if input == nil {
		root, err = merge.DecodeFile(sourcePath)
	} else {
		root, err = merge.Decode(input, resolveMergeOutputFormat(sourcePath, ""))
	}

	if err != nil {
		return err
	}

	// Resolve conflicts against the same snapshot used for the merge.
	imports, err := merge.PlanImports(root, plan.Imports, nil)
	if err != nil {
		return fmt.Errorf("merge.imports: %w", err)
	}

	actions := slices.Concat(plan.Actions, imports)

	merged, err := merge.Apply(root, actions, merge.ApplyOptions{
		PruneUnreachableDefs: plan.PruneUnreachableDefs,
	})
	if err != nil {
		return err
	}

	outputPath := resolveMergeOutputPath(plan.TargetPath, sourcePath, plan.InPlace)
	format := resolveMergeOutputFormat(outputPath, plan.Format)

	encoded, err := merge.Encode(merged, format)
	if err != nil {
		return err
	}

	if plan.Check {
		if strings.TrimSpace(outputPath) == "" {
			return errors.New("check mode requires output path")
		}

		current, readErr := os.ReadFile(outputPath)
		if readErr != nil {
			return fmt.Errorf("read existing output %q: %w", outputPath, readErr)
		}

		if !bytes.Equal(current, encoded) {
			return fmt.Errorf("output differs from %q", outputPath)
		}

		if runner.outputs != nil {
			return runner.outputs.record(outputPath, encoded, "schema")
		}

		return nil
	}

	return runner.emitBuild(outputPath, encoded, "schema", false)
}

// buildSchemaMergePlan composes runtime merge plan from CLI args and flags.
func buildSchemaMergePlan(
	inputPath string,
	outputPath string,
	flags schemaMergeFlags,
) (schemaMergePlan, error) {
	plan := schemaMergePlan{
		SourcePath:           strings.TrimSpace(inputPath),
		TargetPath:           strings.TrimSpace(outputPath),
		Format:               strings.TrimSpace(flags.Format),
		Check:                flags.Check,
		InPlace:              flags.InPlace,
		PruneUnreachableDefs: flags.PruneUnreachableDefs,
		Actions:              make([]merge.Action, 0, len(flags.Replace)+len(flags.Merge)+len(flags.MergeDefs)),
	}

	if strings.TrimSpace(flags.ConfigPath) != "" {
		loaded, err := loadSchemaMergeConfig(flags.ConfigPath, flags.ExpandEnv)
		if err != nil {
			return schemaMergePlan{}, err
		}

		plan.SourcePath = firstNonEmpty(plan.SourcePath, strings.TrimSpace(loaded.SourcePath))
		plan.TargetPath = firstNonEmpty(plan.TargetPath, strings.TrimSpace(loaded.TargetPath))
		plan.Format = firstNonEmpty(plan.Format, strings.TrimSpace(loaded.Format))
		plan.Check = plan.Check || loaded.Check
		plan.InPlace = plan.InPlace || loaded.InPlace
		plan.PruneUnreachableDefs = plan.PruneUnreachableDefs || loaded.PruneUnreachableDefs
		plan.Actions = append(plan.Actions, loaded.Actions...)
	}

	actionsFromFlags, err := mergeActionsFromFlags(flags)
	if err != nil {
		return schemaMergePlan{}, err
	}

	plan.Actions = append(plan.Actions, actionsFromFlags...)

	return plan, nil
}

// loadSchemaMergeConfig decodes merge config file.
func loadSchemaMergeConfig(path string, expandEnv bool) (schemaMergeConfigFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return schemaMergeConfigFile{}, fmt.Errorf("read merge config %q: %w", path, err)
	}

	var cfg schemaMergeConfigFile

	if strings.EqualFold(filepath.Ext(path), ".json") && !json.Valid(content) {
		return cfg, fmt.Errorf("decode merge config %q: invalid JSON", path)
	}

	if expandEnv {
		err = jamle.UnmarshalWithOptions(content, &cfg, jamle.UnmarshalOptions{Assignment: jamle.AssignmentIgnore})
	} else {
		err = yaml.Unmarshal(content, &cfg)
	}

	if err != nil {
		return schemaMergeConfigFile{}, fmt.Errorf("decode merge config %q: %w", path, err)
	}

	return cfg, nil
}

// mergeActionsFromFlags builds actions from map-based CLI flags.
func mergeActionsFromFlags(flags schemaMergeFlags) ([]merge.Action, error) {
	actions := make([]merge.Action, 0, len(flags.Replace)+len(flags.Merge)+len(flags.MergeDefs))

	for target, source := range flags.Replace {
		action, err := parseActionMapping(merge.NodeOpReplace, target, source, flags)
		if err != nil {
			return nil, err
		}

		actions = append(actions, action)
	}

	for target, source := range flags.Merge {
		action, err := parseActionMapping(merge.NodeOpMerge, target, source, flags)
		if err != nil {
			return nil, err
		}

		actions = append(actions, action)
	}

	for target, source := range flags.MergeDefs {
		action, err := parseActionMapping(merge.NodeOpMergeDefs, target, source, flags)
		if err != nil {
			return nil, err
		}

		actions = append(actions, action)
	}

	return actions, nil
}

// parseActionMapping parses target=source mapping into merge action.
func parseActionMapping(
	nodeOp merge.NodeOp,
	targetPointer string,
	rawSource string,
	flags schemaMergeFlags,
) (merge.Action, error) {
	sourcePath, sourcePointer, err := splitSourceRef(rawSource)
	if err != nil {
		return merge.Action{}, err
	}

	return merge.Action{
		Type:          nodeOp,
		SourcePath:    sourcePath,
		SourcePointer: sourcePointer,
		TargetPointer: strings.TrimSpace(targetPointer),
		ObjectOp:      merge.ObjectOp(flags.ObjectOp),
		ArrayOp:       merge.ArrayOp(flags.ArrayOp),
	}, nil
}

// splitSourceRef parses path[#/pointer] reference.
func splitSourceRef(value string) (string, string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", "", errors.New("source reference is empty")
	}

	pathPart, pointerPart, ok := strings.Cut(trimmed, "#")
	pathPart = strings.TrimSpace(pathPart)

	if pathPart == "" {
		return "", "", errors.New("source reference path is empty")
	}

	if !ok {
		return pathPart, "", nil
	}

	pointerPart = strings.TrimSpace(pointerPart)
	if pointerPart == "" {
		return "", "", errors.New("source reference pointer is empty")
	}

	return pathPart, "/" + strings.TrimPrefix(pointerPart, "/"), nil
}

// resolveMergeOutputFormat resolves output format by flag and output extension.
func resolveMergeOutputFormat(outputPath, format string) string {
	normalized := strings.ToLower(strings.TrimSpace(format))
	if normalized != "" {
		return normalized
	}

	extension := strings.ToLower(filepath.Ext(strings.TrimSpace(outputPath)))
	switch extension {
	case ".yaml", ".yml":
		return merge.FormatYAML

	default:
		return merge.FormatJSON
	}
}

// resolveMergeOutputPath resolves write path for merge command.
func resolveMergeOutputPath(targetPath, sourcePath string, inPlace bool) string {
	if target := strings.TrimSpace(targetPath); target != "" {
		return target
	}

	if inPlace {
		return strings.TrimSpace(sourcePath)
	}

	return ""
}
