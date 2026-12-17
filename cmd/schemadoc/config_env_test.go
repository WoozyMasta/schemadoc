// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBuildExpansion checks typed values, inheritance and single-pass expansion.
func TestBuildExpansion(t *testing.T) {
	t.Setenv("SCHEMADOC_TEST_NAME", "generated")
	t.Setenv("SCHEMADOC_TEST_WRAP", "101")
	t.Setenv("SCHEMADOC_TEST_EMPTY", "")

	path := filepath.Join(t.TempDir(), "build.yaml")
	writeGeneratorConfigFile(t, path, `defaults:
  schema2doc:
    title: "${SCHEMADOC_TEST_NAME}"
    wrap: ${SCHEMADOC_TEST_WRAP}
    footer: true
---
schema: "${SCHEMADOC_TEST_EMPTY:=fallback}.json"
schema2doc:
  description: "$${SCHEMADOC_TEST_NAME}"
  footer: false
schema2yaml:
  yaml:
    comments:
      titles: false
---
schema: second.json
schema2doc:
  wrap: null
`)

	jobs, err := loadBuildConfig(path, 0, true)
	if err != nil {
		t.Fatal(err)
	}

	if len(jobs) != 2 ||
		jobs[0].Schema != "fallback.json" ||
		os.Getenv("SCHEMADOC_TEST_EMPTY") != "" {
		t.Fatalf("unexpected expansion: %+v", jobs)
	}

	first, second := jobs[0].Schema2Doc, jobs[1].Schema2Doc
	if first.Title != "generated" ||
		first.Description != "${SCHEMADOC_TEST_NAME}" ||
		first.Wrap != 101 ||
		first.Footer {
		t.Fatalf("unexpected merged options: %+v", first)
	}

	if second.Wrap != 80 ||
		!second.Footer ||
		second.ListMarker != "*" ||
		second.Template != "list" {
		t.Fatalf("unexpected model defaults: %+v", second)
	}

	comments := jobs[0].Schema2YAML.YAML.Comments
	if comments.Titles == nil ||
		*comments.Titles ||
		comments.Enums == nil ||
		!*comments.Enums {
		t.Fatalf("explicit false or default true lost: %+v", comments)
	}
}

// TestBuildLiteralValues keeps environment access opt-in even during default application.
func TestBuildLiteralValues(t *testing.T) {
	t.Setenv("SCHEMADOC_TEST_EMPTY", "")

	path := filepath.Join(t.TempDir(), "build.yaml")

	const literal = "${SCHEMADOC_TEST_EMPTY:?missing test value}"

	writeGeneratorConfigFile(t, path, "schema: example.json\nschema2doc:\n  title: '"+literal+"'\n")

	jobs, err := loadBuildConfig(path, 0, false)
	if err != nil || jobs[0].Schema2Doc.Title != literal {
		t.Fatalf("literal changed: %+v, %v", jobs, err)
	}

	var stdout, stderr bytes.Buffer

	if code := run(
		[]string{"build", "--expand-env", path},
		&stdout,
		&stderr,
	); code == 0 ||
		!strings.Contains(stderr.String(), "missing test value") {
		t.Fatalf("required variable exit=%d: %s", code, stderr.String())
	}
}

// TestMergeExpansion exercises JSON and YAML configs without expanding the source schema.
func TestMergeExpansion(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "input.json")
	target := filepath.Join(dir, "output.json")

	t.Setenv("SCHEMADOC_TEST_INPUT", source)
	t.Setenv("SCHEMADOC_TEST_OUTPUT", target)
	writeGeneratorConfigFile(t, source, `{"description":"${SCHEMADOC_TEST_INPUT}","type":"string"}`)

	for name, content := range map[string]string{
		"merge.yaml": "source: ${SCHEMADOC_TEST_INPUT}\ntarget: ${SCHEMADOC_TEST_OUTPUT}\n",
		"merge.json": `{"source":"${SCHEMADOC_TEST_INPUT}","target":"${SCHEMADOC_TEST_OUTPUT}"}`,
	} {
		path := filepath.Join(dir, name)
		writeGeneratorConfigFile(t, path, content)

		cfg, err := loadSchemaMergeConfig(path, false)
		if err != nil || cfg.SourcePath != "${SCHEMADOC_TEST_INPUT}" {
			t.Fatalf("literal changed: %+v, %v", cfg, err)
		}

		var stdout, stderr bytes.Buffer

		if code := run([]string{
			"merge", "--expand-env", "--config", path,
		}, &stdout, &stderr); code != 0 {
			t.Fatalf("merge exit=%d: %s", code, stderr.String())
		}

		data, err := os.ReadFile(target)
		if err != nil || !strings.Contains(string(data), "${SCHEMADOC_TEST_INPUT}") {
			t.Fatalf("schema changed: %s, %v", data, err)
		}
	}
}
