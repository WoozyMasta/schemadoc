// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/woozymasta/schemadoc/cmd/schemadoc/internal/buildcfg"
	"github.com/woozymasta/schemadoc/merge"
)

// TestBuildPreservesOutputs ensures a later failure cannot replace an existing schema.
func TestBuildPreservesOutputs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	schema := filepath.Join(dir, "schema.json")
	path := filepath.Join(dir, "job.yaml")
	module := filepath.ToSlash(filepath.Join(findModuleRoot(t), "modschema", "testdata", "comments"))
	original := []byte(`{"type":"boolean"}`)

	if err := os.WriteFile(schema, original, 0o600); err != nil {
		t.Fatal(err)
	}

	schemaPath := filepath.ToSlash(schema)
	missing := filepath.ToSlash(filepath.Join(dir, "absent"))

	for _, stage := range []string{
		"schema2json: {output: " + schemaPath + "}",
		"schema2doc: {template_file: " + missing + "}",
	} {
		job := fmt.Sprintf(`schema: %s
mod2schema: {module: %s, type: Config}
%s
`, schemaPath, module, stage)

		if err := os.WriteFile(path, []byte(job), 0o600); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer

		if run([]string{"build", path}, &stdout, &stderr) == 0 {
			t.Fatal("accepted invalid job")
		}

		got, err := os.ReadFile(schema)
		if err != nil || !bytes.Equal(got, original) {
			t.Fatalf("schema changed: %s (%v)", got, err)
		}

		if strings.Contains(stage, "schema2json") && !strings.Contains(stderr.String(), "conflicts") {
			t.Fatal(stderr.String())
		}
	}
}

// TestBuildOutputConflicts ensures separate jobs cannot silently replace earlier artifacts.
func TestBuildOutputConflicts(t *testing.T) {
	t.Parallel()

	dir := filepath.ToSlash(t.TempDir())
	config := dir + "/build.yaml"
	output := dir + "/first.example.json"
	first := "schema: " + dir + "/first.json\nschema2json: {}\n---\n"
	second := "schema: " + dir + "/second.json\nschema2json: {output: " + output + "}\n"

	for path, content := range map[string]string{
		dir + "/first.json":  `{"const":1}`,
		dir + "/second.json": `{"const":2}`,
		output:               "original",
		config:               first + second,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, args := range [][]string{
		{"build", config},
		{"build", "--check", config},
	} {
		var stdout, stderr bytes.Buffer

		if run(args, &stdout, &stderr) == 0 || !strings.Contains(stderr.String(), "conflicts") {
			t.Fatalf("%v: %s", args, stderr.String())
		}

		if data, err := os.ReadFile(output); err != nil || string(data) != "original" {
			t.Fatalf("output changed: %q (%v)", data, err)
		}
	}
}

// TestBuildSchemaReuse distinguishes shared inputs and checks from competing writers.
func TestBuildSchemaReuse(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.schema.json")
	first := buildcfg.Config{
		Schema:     path,
		Mod2Schema: &buildcfg.Mod2SchemaStage{Type: "Config"},
	}
	reader := buildcfg.Config{
		Schema:      path,
		Schema2JSON: &buildcfg.Schema2JSONStage{},
	}
	check := reader
	check.Check = true

	if err := checkBuildPaths([]buildcfg.Config{first, first, reader, check}); err != nil {
		t.Fatal(err)
	}

	other := buildcfg.Config{
		Schema:     path,
		Mod2Schema: &buildcfg.Mod2SchemaStage{Type: "Other"},
	}
	if err := checkBuildPaths([]buildcfg.Config{first, other}); err == nil {
		t.Fatal("accepted different generators for one schema")
	}
}

// TestEditorDocuments validates both input shapes and the comments shorthand.
func TestEditorDocuments(t *testing.T) {
	t.Parallel()

	raw, err := editorSchema()
	if err != nil {
		t.Fatal(err)
	}

	committed, err := os.ReadFile(filepath.Join("doc", "config.editor.schema.json"))
	if err != nil || !bytes.Equal(raw, committed) {
		t.Fatalf("regenerate config.editor.schema.json (%v)", err)
	}

	var root any

	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}

	c := jsonschema.NewCompiler()

	const resource = "urn:test:editor"

	if err := c.AddResource(resource, root); err != nil {
		t.Fatal(err)
	}

	compiled, err := c.Compile(resource)
	if err != nil {
		t.Fatal(err)
	}

	input := []byte(`defaults: {mod2schema: {module: .}}
---
schema: test.json
mod2schema: {type: Config}
mod2yaml: {yaml: {comments: false}}`)

	docs, err := readBuildDocuments(input, false)
	if err != nil {
		t.Fatal(err)
	}

	for _, doc := range docs {
		if err := compiled.Validate(doc); err != nil {
			t.Fatal(err)
		}
	}

	strict, err := compileBuildConfigSchema()
	if err != nil {
		t.Fatal(err)
	}

	jobs, err := decodeBuildConfigDocuments(input, 0, strict, false)
	if err != nil {
		t.Fatal(err)
	}

	policy := yamlOutputFromBuild(jobs[0].Mod2YAML.YAML).Comments
	if policy == nil ||
		policy.Descriptions ||
		policy.Defaults ||
		policy.Titles ||
		policy.Enums ||
		policy.Examples != "none" {
		t.Fatalf("comments: %+v", policy)
	}
}

// TestExactSchemaYAML compares both readers on oversized integers and timestamp-like strings.
func TestExactSchemaYAML(t *testing.T) {
	t.Parallel()

	data := []byte("enum: [18446744073709551617, 2026-01-02, 0.1234567890123456789]")

	normalized, err := normalizeSchemaInput(data)
	if err != nil {
		t.Fatal(err)
	}

	if string(normalized) != `{"enum":[18446744073709551617,"2026-01-02",0.1234567890123456789]}` {
		t.Fatal(string(normalized))
	}

	root, err := merge.Decode(data, merge.FormatYAML)
	if err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(root)
	if err != nil || !bytes.Equal(got, normalized) {
		t.Fatalf("merge: %s (%v)", got, err)
	}

	for _, invalid := range []string{"type: object\n---\ntype: boolean", "a: .nan", "a: 1\na: 2"} {
		if _, err := normalizeSchemaInput([]byte(invalid)); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

// TestBuildSampleFile supplies a single array value for two different action branches.
func TestBuildSampleFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	module := filepath.ToSlash(findModuleRoot(t))
	config := filepath.Join(dir, "build.yaml")
	samples := filepath.Join(dir, "samples.yaml")
	example := filepath.Join(dir, "example.json")
	schema := filepath.Join(dir, "schema.json")

	job := fmt.Sprintf(
		`schema: %s
mod2schema:
  module: %s
  package: github.com/woozymasta/schemadoc/testdata/wire
  type: Config
  examples: %s
mod2json:
  output: %s`,
		filepath.ToSlash(schema),
		module,
		filepath.ToSlash(samples),
		filepath.ToSlash(example),
	)

	writeGeneratorConfigFile(t, config, job)
	writeGeneratorConfigFile(t, samples, `Config.rules:
  - remove: [a]
  - encrypt: [b]
`)

	var out, log bytes.Buffer

	for _, args := range [][]string{
		{"build", config},
		{"build", "--check", config},
	} {
		if run(args, &out, &log) != 0 {
			t.Fatal(log.String())
		}
	}

	data, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}

	var actual struct {
		Rules []map[string][]string `json:"rules"`
	}

	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatal(err)
	}

	if len(actual.Rules) != 2 ||
		strings.Join(actual.Rules[0]["remove"], "") != "a" ||
		strings.Join(actual.Rules[1]["encrypt"], "") != "b" {
		t.Fatal(string(data))
	}

	writeGeneratorConfigFile(t, samples, `Config.rules:
  - remove: [a]
    encrypt: [b]
`)

	if run([]string{"build", config}, &out, &log) == 0 ||
		!strings.Contains(log.String(), "/rules/examples") {
		t.Fatal(log.String())
	}
}
