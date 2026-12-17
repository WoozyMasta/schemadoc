// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woozymasta/jamle/yaml"
	"github.com/woozymasta/schemadoc/cmd/schemadoc/internal/buildcfg"
	"github.com/woozymasta/schemadoc/modschema"
)

// TestCLI_ModuleExamples checks direct JSON and YAML output from Go types.
func TestCLI_ModuleExamples(t *testing.T) {
	dir := t.TempDir()
	module := filepath.Join(findModuleRoot(t), "modschema", "testdata", "comments")
	schemaPath := filepath.Join(dir, "schema.json")
	jsonPath := filepath.Join(dir, "example.json")
	yamlPath := filepath.Join(dir, "example.yaml")
	configPath := filepath.Join(dir, "build.yaml")
	config := buildcfg.Config{
		Schema: schemaPath,
		Mod2Schema: &buildcfg.Mod2SchemaStage{
			Module:   module,
			Type:     "Config",
			Comments: "plain",
		},
		Mod2JSON: &buildcfg.Schema2JSONStage{Output: jsonPath},
		Mod2YAML: &buildcfg.Mod2YAMLStage{Schema2YAMLStage: buildcfg.Schema2YAMLStage{Output: yamlPath}},
	}
	writeBuildTestConfig(t, configPath, config)

	var stdout, stderr bytes.Buffer

	if code := run([]string{"build", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("build exit=%d: %s", code, stderr.String())
	}

	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}

	checkContainsAll(t, string(schema), []string{"Text spans physically wrapped source lines"})

	for _, test := range []struct {
		command string
		path    string
	}{
		{
			command: "mod2json",
			path:    jsonPath,
		},
		{
			command: "mod2yaml",
			path:    yamlPath,
		},
	} {
		stdout.Reset()
		stderr.Reset()

		if code := run([]string{test.command, "--type", "Config", module}, &stdout, &stderr); code != 0 {
			t.Fatalf("%s exit=%d: %s", test.command, code, stderr.String())
		}

		built, err := os.ReadFile(test.path)
		if err != nil || !bytes.Equal(built, stdout.Bytes()) {
			t.Fatalf("%s build and direct output differ: %v", test.command, err)
		}

		if test.command == "mod2yaml" {
			checkContainsAll(t, string(built), []string{
				"Text spans physically wrapped\n",
				"# source lines", "#\n",
			})
		}
	}

	stdout.Reset()
	stderr.Reset()

	if code := run(
		[]string{
			"mod2yaml", "--comments", "plain", "--type", "Config",
			"--source-raw-path", "https://schemas.example.com/plain.json", module,
		},
		&stdout,
		&stderr,
	); code != 0 {
		t.Fatalf("plain mod2yaml exit=%d: %s", code, stderr.String())
	}

	checkContainsAll(t, stdout.String(), []string{
		"# yaml-language-server: $schema=https://schemas.example.com/plain.json",
		"Text spans physically wrapped source lines",
	})

	plainYAML := bytes.Clone(stdout.Bytes())
	stdout.Reset()
	stderr.Reset()

	if code := run([]string{"build", "--check", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("check exit=%d: %s", code, stderr.String())
	}

	config.Mod2YAML.Comments = "plain"
	config.Mod2YAML.SourceRawPath = "https://schemas.example.com/plain.json"
	writeBuildTestConfig(t, configPath, config)
	stdout.Reset()
	stderr.Reset()

	if code := run([]string{"build", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("plain build exit=%d: %s", code, stderr.String())
	}

	builtPlain, err := os.ReadFile(yamlPath)
	if err != nil || !bytes.Equal(builtPlain, plainYAML) {
		t.Fatalf("plain build and direct output differ: %v", err)
	}

	if err := os.WriteFile(yamlPath, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()

	if code := run([]string{"build", "--check", configPath}, &stdout, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "stage mod2yaml") {
		t.Fatalf("stale check exit=%d: %s", code, stderr.String())
	}
}

// TestCLI_BuildModuleDocs compares build output with direct module commands.
func TestCLI_BuildModuleDocs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	moduleDir := filepath.Join(findModuleRoot(t), "modschema", "testdata", "comments")
	schemaPath := filepath.Join(dir, "config.schema.json")
	rawPath := filepath.Join(dir, "raw.md")
	plainPath := filepath.Join(dir, "config.schema.table.md")
	configPath := filepath.Join(dir, "build.yaml")
	config := buildcfg.Config{
		Schema: schemaPath,
		Mod2Schema: &buildcfg.Mod2SchemaStage{
			Module:   moduleDir,
			Type:     "Config",
			Comments: "plain",
			RootID:   "https://example.com/config.schema.json",
			Tags:     "compact",
		},
		Mod2Doc: &buildcfg.Mod2DocStage{
			Schema2DocStage: buildcfg.Schema2DocStage{
				Output: rawPath,
				Title:  "Comment reference",
				Wrap:   200,
			},
		},
	}
	plainConfig := config
	plainConfig.Mod2Doc = &buildcfg.Mod2DocStage{
		Schema2DocStage: buildcfg.Schema2DocStage{
			Template:      "table",
			Title:         "Comment reference",
			Wrap:          200,
			SourcePath:    "custom-source",
			SourceRawPath: "https://example.com/raw.json",
		},
		Comments: "plain",
	}
	writeBuildTestConfig(t, configPath, config, plainConfig)

	var stdout, stderr bytes.Buffer

	if code := run([]string{"build", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("build exit=%d: %s", code, stderr.String())
	}

	schemaBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}

	var schema map[string]any

	if err := json.Unmarshal(schemaBytes, &schema); err != nil {
		t.Fatal(err)
	}

	if schema["$id"] != config.Mod2Schema.RootID {
		t.Fatalf("root ID was not propagated: %v", schema["$id"])
	}

	checkContainsAll(t, string(schemaBytes), []string{
		"Text spans physically wrapped source lines with SomeType and SomeType.Method.",
		"the guide (https://example.com/guide)",
	})
	checkNotContainsAny(t, string(schemaBytes), []string{"# Allowed usage", "[the guide]:"})

	rawDoc, err := os.ReadFile(rawPath)
	if err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()

	args := []string{
		"mod2doc",
		"--type", "Config",
		"--comments", "raw",
		"--title", "Comment reference",
		"--wrap", "200",
		"--source-path", schemaPath,
		"--root-id", config.Mod2Schema.RootID,
		"--tags", config.Mod2Schema.Tags, moduleDir,
	}

	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("direct mod2doc exit=%d: %s", code, stderr.String())
	}

	if !bytes.Equal(rawDoc, stdout.Bytes()) {
		t.Fatal("build mod2doc default differs from direct raw rendering")
	}

	checkContainsAll(t, string(rawDoc), []string{"config.schema.json"})

	plainDoc, err := os.ReadFile(plainPath)
	if err != nil {
		t.Fatal(err)
	}

	checkContainsAll(t, string(plainDoc), []string{
		"SomeType and SomeType.Method.",
		"the guide (https://example.com/guide)",
		"custom-source",
		"https://example.com/raw.json",
	})
	checkNotContainsAny(t, string(plainDoc), []string{"module:example.com/comments.Config"})

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 4 {
		t.Fatalf("unexpected files, including possible transient schema: %v", entries)
	}

	stdout.Reset()
	stderr.Reset()

	if code := run([]string{"build", "--check", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("matching check exit=%d: %s", code, stderr.String())
	}

	if err := os.WriteFile(rawPath, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()

	if code := run([]string{"build", "--check", configPath}, &stdout, &stderr); code != 1 {
		t.Fatalf("stale check exit=%d: %s", code, stderr.String())
	}

	checkContainsAll(t, stderr.String(), []string{"stage mod2doc", "content differs"})

	staleDoc, err := os.ReadFile(rawPath)
	if err != nil || string(staleDoc) != "stale\n" {
		t.Fatalf("check rewrote stale output: %q, error=%v", staleDoc, err)
	}

	checkedSchema, err := os.ReadFile(schemaPath)
	if err != nil || !bytes.Equal(checkedSchema, schemaBytes) {
		t.Fatalf("check changed persisted schema: %v", err)
	}
}

// TestCLI_BuildModuleDocsBeforeMerge distinguishes source documentation from merged output.
func TestCLI_BuildModuleDocsBeforeMerge(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	patchPath := filepath.Join(dir, "patch.json")

	if err := os.WriteFile(patchPath, []byte(`"Merged description."`), 0o600); err != nil {
		t.Fatal(err)
	}

	config := buildcfg.Config{
		Schema: filepath.Join(dir, "config.schema.json"),
		Mod2Schema: &buildcfg.Mod2SchemaStage{
			Module:   filepath.Join(findModuleRoot(t), "modschema", "testdata", "comments"),
			Type:     "Config",
			Comments: "plain",
		},
		Mod2Doc: &buildcfg.Mod2DocStage{
			Schema2DocStage: buildcfg.Schema2DocStage{Output: filepath.Join(dir, "source.md")},
			Comments:        "raw",
		},
		Mod2JSON: &buildcfg.Schema2JSONStage{Output: filepath.Join(dir, "source.json")},
		Mod2YAML: &buildcfg.Mod2YAMLStage{
			Schema2YAMLStage: buildcfg.Schema2YAMLStage{
				Output:        filepath.Join(dir, "source.yaml"),
				SourceRawPath: "https://schemas.example.com/source.json",
			},
		},
		Merge: &buildcfg.MergeStage{
			Patches: []buildcfg.MergePatch{
				{
					File:   patchPath,
					Target: "/$defs/Config/properties/text/description",
					Op:     buildcfg.MergeOp{Node: "replace"},
				},
			},
		},
		Schema2JSON: &buildcfg.Schema2JSONStage{Output: filepath.Join(dir, "example.json")},
		Schema2Doc:  &buildcfg.Schema2DocStage{Output: filepath.Join(dir, "merged.md")},
		Schema2YAML: &buildcfg.Schema2YAMLStage{
			Output:        filepath.Join(dir, "example.yaml"),
			SourceRawPath: "https://schemas.example.com/merged.json",
		},
	}
	configPath := filepath.Join(dir, "build.yaml")
	writeBuildTestConfig(t, configPath, config)

	var stdout, stderr bytes.Buffer

	if code := run([]string{"build", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("build exit=%d: %s", code, stderr.String())
	}

	stderr.Reset()

	if code := run([]string{"build", "--check", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("check merged schema exit=%d: %s", code, stderr.String())
	}

	last := -1

	for _, stage := range []string{
		"mod2schema", "mod2doc", "mod2json", "mod2yaml", "merge", "schema2json", "schema2doc", "schema2yaml",
	} {
		position := strings.Index(stderr.String(), "stage="+stage+" ")
		if position <= last {
			t.Fatalf("stage %s is missing or out of order: %s", stage, stderr.String())
		}

		last = position
	}

	sourceDoc, err := os.ReadFile(config.Mod2Doc.Output)
	if err != nil {
		t.Fatal(err)
	}

	mergedDoc, err := os.ReadFile(config.Schema2Doc.Output)
	if err != nil {
		t.Fatal(err)
	}

	checkNotContainsAny(t, string(sourceDoc), []string{"Merged description."})
	checkContainsAll(t, string(mergedDoc), []string{"Merged description."})

	sourceYAML, err := os.ReadFile(config.Mod2YAML.Output)
	if err != nil {
		t.Fatal(err)
	}

	mergedYAML, err := os.ReadFile(config.Schema2YAML.Output)
	if err != nil {
		t.Fatal(err)
	}

	checkContainsAll(t, string(sourceYAML), []string{
		"# yaml-language-server: $schema=https://schemas.example.com/source.json",
	})
	checkContainsAll(t, string(mergedYAML), []string{
		"# yaml-language-server: $schema=https://schemas.example.com/merged.json",
	})
	checkNotContainsAny(t, string(sourceYAML), []string{"Merged description."})
	checkContainsAll(t, string(mergedYAML), []string{"Merged description."})

	before, err := os.ReadFile(config.Schema)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(patchPath, []byte(`"New description."`), 0o600); err != nil {
		t.Fatal(err)
	}

	stderr.Reset()

	if code := run([]string{"build", "--check", configPath}, &stdout, &stderr); code != 1 {
		t.Fatalf("stale merge exit=%d: %s", code, stderr.String())
	}

	checkContainsAll(t, stderr.String(), []string{"stage merge", "output differs"})

	after, err := os.ReadFile(config.Schema)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("check modified the merged schema: %v", err)
	}
}

// TestBuildModuleDocsValidation checks stage dependencies and inherited option names.
func TestBuildModuleDocsValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "missing source",
			body: "mod2doc: {}",
			want: errMod2DocRequiresMod2Schema.Error(),
		},
		{
			name: "missing yaml source",
			body: "mod2yaml: {}",
			want: errModuleExampleRequiresMod2Schema.Error(),
		},
		{
			name: "missing json source",
			body: "mod2json: {}",
			want: errModuleExampleRequiresMod2Schema.Error(),
		},
		{
			name: "invalid yaml comments",
			body: "mod2schema: {type: Config}\nmod2yaml: {comments: invalid}",
			want: "comments",
		},
		{
			name: "invalid schema comments",
			body: "mod2schema: {type: Config, comments: invalid}",
			want: "comments",
		},
		{
			name: "invalid doc comments",
			body: "mod2schema: {type: Config}\nmod2doc: {comments: invalid}",
			want: "comments",
		},
		{
			name: "duplicated source",
			body: "mod2schema: {type: Config}\nmod2doc: {module: .}",
			want: "module",
		},
		{
			name: "duplicated tags",
			body: "mod2schema: {type: Config}\nmod2doc: {tags: compact}",
			want: "tags",
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "build.yaml")

			if err := os.WriteFile(path, []byte("schema: missing.json\n"+test.body+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := loadBuildConfig(path, 0, false)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("loadBuildConfig error=%v, want %q", err, test.want)
			}

			if test.name == "missing source" && !errors.Is(err, errMod2DocRequiresMod2Schema) {
				t.Fatalf("missing stage dependency error=%v", err)
			}
		})
	}
}

// TestBuildModuleDocsReuseAndCleanup checks repeated builds and failure paths without helper directories.
func TestBuildModuleDocsReuseAndCleanup(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMP", tempRoot)
	t.Setenv("TEMP", tempRoot)
	t.Setenv("TMPDIR", tempRoot)

	dir := t.TempDir()
	generator := new(modschema.Generator)

	runner := &cliRunner{
		stdin:  strings.NewReader(""),
		stdout: io.Discard,
		stderr: io.Discard,
	}
	config := buildcfg.Config{
		Schema: filepath.Join(dir, "config.schema.json"),
		Mod2Schema: &buildcfg.Mod2SchemaStage{
			Module:   filepath.Join(findModuleRoot(t), "modschema", "testdata", "comments"),
			Type:     "Config",
			Comments: "plain",
		},
		Mod2Doc: &buildcfg.Mod2DocStage{},
	}
	templatePath := filepath.Join(dir, "custom.gotmpl")
	templateText := `{{/*
schemadoc:
  output:
    extension: .txt
  postprocess: []
*/ -}}
CUSTOM DOC
`

	if err := os.WriteFile(templatePath, []byte(templateText), 0o600); err != nil {
		t.Fatal(err)
	}

	for index := range 2 {
		if index == 1 {
			config.Mod2Doc.TemplateFile = templatePath
		}

		if err := runner.runLoadedConfig(index+1, config, generator); err != nil {
			t.Fatal(err)
		}

		dirs, err := filepath.Glob(filepath.Join(tempRoot, "schemadoc-mod2schema-*"))
		if err != nil || len(dirs) != 0 {
			t.Fatalf("workspace dirs=%v, error=%v", dirs, err)
		}
	}

	customDoc, err := os.ReadFile(filepath.Join(dir, "config.schema.txt"))
	if err != nil || string(customDoc) != "CUSTOM DOC" {
		t.Fatalf("custom template output=%q, error=%v", customDoc, err)
	}

	config.Mod2Doc.TemplateFile = filepath.Join(dir, "missing.gotmpl")
	config.Mod2Doc.Output = filepath.Join(dir, "failed.md")
	configPath := filepath.Join(dir, "failure.yaml")
	writeBuildTestConfig(t, configPath, config)

	if err := runner.runConfig(configPath, 0, false, false); err == nil {
		t.Fatal("missing template accepted")
	}

	dirs, err := filepath.Glob(filepath.Join(tempRoot, "schemadoc-mod2schema-*"))
	if err != nil || len(dirs) != 0 {
		t.Fatalf("build failure leaked workspaces: %v, error=%v", dirs, err)
	}
}

// BenchmarkBuildModuleDocs measures repeated module documentation builds.
func BenchmarkBuildModuleDocs(b *testing.B) {
	dir := b.TempDir()

	moduleDir, err := filepath.Abs(filepath.Join("..", "..", "modschema", "testdata", "comments"))
	if err != nil {
		b.Fatal(err)
	}

	config := buildcfg.Config{
		Schema: filepath.Join(dir, "config.schema.json"),
		Mod2Schema: &buildcfg.Mod2SchemaStage{
			Module:   moduleDir,
			Type:     "Config",
			Comments: "plain",
		},
		Mod2Doc: &buildcfg.Mod2DocStage{},
	}
	configPath := filepath.Join(dir, "build.yaml")
	writeBuildTestConfig(b, configPath, config)

	runner := &cliRunner{
		stdin:  strings.NewReader(""),
		stdout: io.Discard,
		stderr: io.Discard,
	}

	for b.Loop() {
		if err := runner.runConfig(configPath, 0, false, false); err != nil {
			b.Fatal(err)
		}
	}
}

// writeBuildTestConfig encodes typed configs as an ordinary multi-document YAML stream.
func writeBuildTestConfig(t testing.TB, path string, configs ...buildcfg.Config) {
	t.Helper()

	var buffer bytes.Buffer

	for i, config := range configs {
		data, err := yaml.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}

		if i > 0 {
			buffer.WriteString("---\n")
		}

		buffer.Write(data)
	}

	if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
