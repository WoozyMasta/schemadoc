// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"github.com/woozymasta/schemadoc/cmd/schemadoc/internal/buildcfg"
)

// buildOutputs holds one job until all renderers have succeeded.
type buildOutputs struct {
	inputs []string      // Read-only sources for this job.
	schema string        // Reserved even when the schema is an input only.
	files  []pendingFile // Publication order follows the build stages.
}

// outputPath caches file identity during cross-document comparisons.
type outputPath struct {
	info os.FileInfo // Existing file identity, including hard links.
	name string      // Original name for diagnostics.
	full string      // Canonical destination for files not yet written.
}

// pendingFile holds a complete artifact before publication.
type pendingFile struct {
	path    string // Destination in the user's working directory.
	content []byte // Final encoded bytes.
}

// emitBuild checks or stages an artifact without modifying the current schema.
func (runner *cliRunner) emitBuild(path string, content []byte, label string, check bool) error {
	job := runner.outputs
	if job != nil {
		if err := job.record(path, content, label); err != nil {
			return err
		}
	}

	if check {
		return checkFileContent(path, content, label)
	}

	if job == nil {
		return writeBytes(runner.stdout, path, content, label)
	}

	return nil
}

// record rejects input aliases and duplicate writers in the active job.
func (job *buildOutputs) record(path string, content []byte, label string) error {
	for _, input := range job.inputs {
		if input != "" && sameOutput(path, input) {
			return fmt.Errorf("output %q conflicts with input %q", path, input)
		}
	}

	if label != "schema" && sameOutput(path, job.schema) {
		return fmt.Errorf("%s output %q conflicts with schema %q", label, path, job.schema)
	}

	for _, prev := range job.files {
		if sameOutput(path, prev.path) {
			return fmt.Errorf("duplicate output %q conflicts with %q", path, prev.path)
		}
	}

	job.files = append(job.files, pendingFile{path: path, content: content})

	return nil
}

// readBuildSchema uses the final merged bytes even before publication.
func (runner *cliRunner) readBuildSchema(path string) ([]byte, string, error) {
	if runner.outputs != nil {
		for _, file := range runner.outputs.files {
			if file.path == path {
				data, err := normalizeSchemaInput(file.content)

				return data, path, err
			}
		}
	}

	return readSchemaInput(path, runner.stdin)
}

// checkBuildPaths reserves destinations before any document can replace a file.
// A schema can feed later jobs or be regenerated for another documentation format.
func checkBuildPaths(jobs []buildcfg.Config) error {
	type owner struct {
		path   outputPath // resolved path used for alias checks
		index  int        // owning document in the build stream
		schema bool       // primary schema path, possibly shared between jobs
		input  bool       // protects existing inputs from later writes
	}

	var files []owner

	for i := range jobs {
		job := &jobs[i]

		paths, err := artifactPaths(job)
		if err != nil {
			return fmt.Errorf("config doc %d: %w", i+1, err)
		}

		outputs := len(paths)
		paths = append(paths, buildInputs("", job)...)

		for n, path := range paths {
			if path == "" {
				continue
			}

			input := n >= outputs || job.Check || n == 0 && job.Mod2Schema == nil && job.Merge == nil
			current := inspectOutput(path)

			for _, prev := range files {
				// Later stages may read published outputs, never replace earlier inputs.
				if input || prev.index == i || !prev.path.matches(current) {
					continue
				}

				if n == 0 && prev.schema && !prev.input && compatibleSchemas(&jobs[prev.index], job) {
					continue
				}

				return fmt.Errorf(
					"config doc %d: output %q conflicts with doc %d path %q",
					i+1, path, prev.index+1, prev.path.name,
				)
			}

			files = append(files, owner{
				path:   current,
				index:  i,
				schema: n == 0,
				input:  input,
			})
		}
	}

	return nil
}

// compatibleSchemas allows consumers and repeated generation from identical inputs.
func compatibleSchemas(first, next *buildcfg.Config) bool {
	return reflect.DeepEqual(first.Mod2Schema, next.Mod2Schema) && reflect.DeepEqual(first.Merge, next.Merge)
}

// artifactPaths returns the working schema followed by explicit and inferred outputs.
func artifactPaths(job *buildcfg.Config) ([]string, error) {
	schema := strings.TrimSpace(job.Schema)
	paths := []string{schema}

	if job.Mod2JSON != nil {
		paths = append(paths, resolveBuildExampleOutputPath(schema, job.Mod2JSON.Output, "json"))
	}

	if job.Mod2YAML != nil {
		paths = append(paths, resolveBuildExampleOutputPath(schema, job.Mod2YAML.Output, "yaml"))
	}

	if job.Schema2JSON != nil {
		paths = append(paths, resolveBuildExampleOutputPath(schema, job.Schema2JSON.Output, "json"))
	}

	if job.Schema2YAML != nil {
		paths = append(paths, resolveBuildExampleOutputPath(schema, job.Schema2YAML.Output, "yaml"))
	}

	var moduleDoc *buildcfg.Schema2DocStage

	if job.Mod2Doc != nil {
		moduleDoc = &job.Mod2Doc.Schema2DocStage
	}

	for _, stage := range []*buildcfg.Schema2DocStage{moduleDoc, job.Schema2Doc} {
		if stage == nil {
			continue
		}

		request, err := docRenderRequestFromBuild(schema, stage)
		if err != nil {
			return nil, err
		}

		paths = append(paths, request.OutputPath)
	}

	return paths, nil
}

// sameOutput handles existing hard links and nonexistent files below linked directories.
func sameOutput(a, b string) bool {
	return inspectOutput(a).matches(inspectOutput(b))
}

// inspectOutput resolves the parent directory once per destination.
func inspectOutput(path string) outputPath {
	info, _ := os.Stat(path)

	full, err := filepath.Abs(path)
	if err != nil {
		full = filepath.Clean(path)
	}

	if dir, err := filepath.EvalSymlinks(filepath.Dir(full)); err == nil {
		full = filepath.Join(dir, filepath.Base(full))
	}

	return outputPath{
		info: info,
		name: path,
		full: full,
	}
}

// matches compares file identity when available and paths otherwise.
func (a outputPath) matches(b outputPath) bool {
	if a.info != nil && b.info != nil {
		return os.SameFile(a.info, b.info)
	}

	return a.full == b.full || runtime.GOOS == "windows" && strings.EqualFold(a.full, b.full)
}

// publish stages all writes before replacing individual files in the same directory.
func (job *buildOutputs) publish() (err error) {
	paths := make([]string, 0, len(job.files))
	defer func() {
		for _, path := range paths {
			if path != "" {
				err = errors.Join(err, os.Remove(path))
			}
		}
	}()

	for _, file := range job.files {
		info, statErr := os.Lstat(file.path)
		if statErr == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("output %q must be a regular file", file.path)
		}

		tmp, createErr := os.CreateTemp(filepath.Dir(file.path), ".schemadoc-*")
		if createErr != nil {
			return fmt.Errorf("prepare %q: %w", file.path, createErr)
		}

		paths = append(paths, tmp.Name())
		_, writeErr := tmp.Write(file.content)

		if writeErr == nil && statErr == nil {
			writeErr = tmp.Chmod(info.Mode().Perm())
		}

		if err := errors.Join(writeErr, tmp.Close()); err != nil {
			return fmt.Errorf("write %q: %w", file.path, err)
		}
	}

	for i, file := range job.files {
		if err := os.Rename(paths[i], file.path); err != nil {
			return fmt.Errorf("publish %q: %w", file.path, err)
		}

		paths[i] = ""
	}

	return nil
}

// buildInputs collects explicit data sources that must never be replaced by artifacts.
func buildInputs(configPath string, job *buildcfg.Config) []string {
	paths := []string{configPath}
	if job.Mod2Schema != nil {
		paths = append(paths, job.Mod2Schema.Examples)
	}

	if job.Mod2Doc != nil {
		paths = append(paths, job.Mod2Doc.TemplateFile)
	}

	if job.Schema2Doc != nil {
		paths = append(paths, job.Schema2Doc.TemplateFile)
	}

	if job.Merge != nil {
		for _, patch := range job.Merge.Patches {
			paths = append(paths, patch.File)
		}

		for _, item := range job.Merge.Imports {
			paths = append(paths, item.File)
		}
	}

	return paths
}
