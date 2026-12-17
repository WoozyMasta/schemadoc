// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
)

// TestGeneratorReuse keeps request options independent within a session.
func TestGeneratorReuse(t *testing.T) {
	t.Parallel()

	moduleDir := newGeneratorTestModule(t)
	generator := new(Generator)

	options := Source{Module: moduleDir, Options: goschema.Options{Type: "Config"}}

	raw, source, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if source != "module:example.com/reuse.Config" || len(generator.packages) != 1 {
		t.Fatalf("source=%q, packages=%d", source, len(generator.packages))
	}

	goMod, err := os.Stat(filepath.Join(moduleDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}

	options.Module += string(os.PathSeparator) + "."
	options.Type = "Other"
	options.Comments = CommentModePlain
	options.KeyNamer = "snake"
	options.RootID = "urn:example:other"

	other, source, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if source != "module:example.com/reuse.Other" {
		t.Fatalf("source=%q", source)
	}

	var document map[string]any

	if err := json.Unmarshal(other, &document); err != nil {
		t.Fatal(err)
	}

	if document["$ref"] != "#/$defs/Other" || document["$id"] != options.RootID {
		t.Fatalf("unexpected root: %s", other)
	}

	if !bytes.Contains(other, []byte(`"some_value"`)) ||
		bytes.Contains(other, []byte(`"Config"`)) {
		t.Fatalf("stale type or key namer: %s", other)
	}

	options.Type = "Config"
	options.KeyNamer = "none"
	options.RootID = ""

	plain, _, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(plain, []byte(
		`"description": "Text is physically wrapped.\nSecond paragraph."`,
	)) {
		t.Fatalf("plain comments not applied: %s", plain)
	}

	options.Type = "Missing"

	if _, _, err := generator.Generate(t.Context(), options); err == nil {
		t.Fatal("missing type accepted")
	}

	options.Type = "Config"
	options.Comments = CommentModeRaw

	repeated, _, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(raw, repeated) {
		t.Fatal("raw schema changed after other requests or failed execution")
	}

	updatedGoMod, err := os.Stat(filepath.Join(moduleDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}

	if len(generator.packages) != 1 ||
		!os.SameFile(goMod, updatedGoMod) ||
		!goMod.ModTime().Equal(updatedGoMod.ModTime()) {
		t.Fatal("compatible requests repeated package loading")
	}

	writeGeneratorTestFile(t, filepath.Join(moduleDir, "added.go"), "package reuse\ntype Added struct { Value string }")

	options.Type = "Added"
	if _, _, err := generator.Generate(t.Context(), options); err == nil {
		t.Fatal("cached snapshot included a newly created file")
	}

	generator.Reset()
	generator.Reset()

	if _, _, err := generator.Generate(t.Context(), options); err != nil {
		t.Fatalf("reload after reset: %v", err)
	}
}

// TestPackageIsolation isolates package snapshots and never executes model initializers.
func TestPackageIsolation(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	writeGeneratorTestFile(t, filepath.Join(dir, "init.go"), "package reuse\nfunc init() { panic(\"model executed\") }")

	g := new(Generator)
	for _, pkg := range []string{"", "example.com/reuse/nested", "example.com/reuse/main"} {
		if _, _, err := g.Generate(t.Context(), Source{
			Module:  dir,
			Package: pkg,
			Options: goschema.Options{Type: "Config"},
		}); err != nil {
			t.Fatal(err)
		}
	}

	if _, _, err := g.Generate(t.Context(), Source{
		Module:  dir,
		Package: "example.com/reuse/missing",
		Options: goschema.Options{Type: "Config"},
	}); err == nil {
		t.Fatal("missing package accepted")
	}

	if len(g.packages) != 3 {
		t.Fatalf("cached %d packages", len(g.packages))
	}
}

// newGeneratorTestModule creates a local fixture with two types and two packages.
func newGeneratorTestModule(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	writeGeneratorTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/reuse\n\ngo 1.25.0\n")
	writeGeneratorTestFile(t, filepath.Join(dir, "config.go"), `package reuse

// Config is the first root.
type Config struct {
	// Text is physically
	// wrapped.
	//
	// Second paragraph.
	Text string
}

// Other is the second root.
type Other struct {
	SomeValue int
}
`)

	writeGeneratorTestFile(t, filepath.Join(dir, "nested", "config.go"), `package nested

type Config struct { Nested bool }
`)

	writeGeneratorTestFile(t, filepath.Join(dir, "main", "main.go"), `package main

type Config struct{}

func main() {}
`)

	return dir
}

// writeGeneratorTestFile writes fixture sources and creates their parent directories.
func writeGeneratorTestFile(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
