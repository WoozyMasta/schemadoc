// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
)

// TestTypeNamerModeValidation rejects unknown definition naming modes.
func TestTypeNamerModeValidation(t *testing.T) {
	t.Parallel()

	for _, mode := range []goschema.TypeNamerMode{"invalid", "FULL", " full "} {
		options := Source{
			Module:  "missing-module",
			Options: goschema.Options{TypeNamer: mode},
		}
		data, _, err := Generate(t.Context(), options)

		if !errors.Is(err, goschema.ErrInvalidTypeNamerMode) || len(data) != 0 {
			t.Fatalf("Generate(%q) data=%q, error=%v", mode, data, err)
		}
	}
}

// TestGeneratorTypeNameCollisions checks ambiguous import bases and deterministic full names.
func TestGeneratorTypeNameCollisions(t *testing.T) {
	t.Parallel()

	moduleDir, err := filepath.Abs(filepath.Join("testdata", "collisions", "root"))
	if err != nil {
		t.Fatal(err)
	}

	generator := new(Generator)

	options := Source{Module: moduleDir, Options: goschema.Options{Type: "Single"}}

	defaultSchema, _, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	options.TypeNamer = goschema.TypeNamerModePackage

	packageSchema, _, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(defaultSchema, packageSchema) ||
		!bytes.Contains(defaultSchema, []byte(`"common_Config"`)) {
		t.Fatal("default non-colliding names changed")
	}

	options.Type = "Config"
	options.TypeNamer = ""
	assertTypeNameCollision(t, generator, &options)

	options.TypeNamer = goschema.TypeNamerModePackage
	assertTypeNameCollision(t, generator, &options)

	options.TypeNamer = goschema.TypeNamerModeFull

	fullSchema, _, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	var schema struct {
		Ref  string `json:"$ref"`
		Defs map[string]struct {
			Properties map[string]struct {
				Ref   string `json:"$ref"`
				Items struct {
					Ref string `json:"$ref"`
				} `json:"items"`
			} `json:"properties"`
		} `json:"$defs"`
	}

	if err := json.Unmarshal(fullSchema, &schema); err != nil {
		t.Fatal(err)
	}

	const (
		firstName  = "github_com_acme_a_common_478c535a9efb9d99_Config"
		secondName = "github_com_acme_b_common_cb563cf1708713af_Config"
	)

	properties := schema.Defs["Config"].Properties

	if schema.Ref != "#/$defs/Config" || len(schema.Defs) != 4 {
		t.Fatalf("unexpected definitions: %s", fullSchema)
	}

	if properties["first"].Ref != "#/$defs/"+firstName ||
		properties["second"].Ref != "#/$defs/"+secondName ||
		properties["again"].Items.Ref != properties["first"].Ref ||
		properties["local"].Ref != "#/$defs/Local" {
		t.Fatalf("incorrect full refs: %s", fullSchema)
	}

	if _, exists := schema.Defs[firstName].Properties["a"]; !exists {
		t.Fatal("first external definition was lost")
	}

	if _, exists := schema.Defs[secondName].Properties["b"]; !exists {
		t.Fatal("second external definition was lost")
	}

	if schema.Defs[firstName].Properties["next"].Ref != "#/$defs/"+firstName {
		t.Fatal("recursive pointer did not reuse the same definition")
	}

	repeatedSchema, _, err := generator.Generate(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(fullSchema, repeatedSchema) {
		t.Fatal("full names changed between generations")
	}

	options.TypeNamer = goschema.TypeNamerModePackage
	assertTypeNameCollision(t, generator, &options)

	if len(generator.packages) != 1 {
		t.Fatalf("type naming modes created %d packages, want 1", len(generator.packages))
	}
}

// TestGenericQualification ensures full naming covers arguments inside local generics.
func TestGenericQualification(t *testing.T) {
	t.Parallel()

	doc, err := GenerateDocument(t.Context(), Source{
		Module: filepath.Join("testdata", "collisions", "root"),
		Options: goschema.Options{
			Type:      "Instances",
			TypeNamer: goschema.TypeNamerModeFull,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	first, ok := doc.Property("first")
	if !ok {
		t.Fatal("missing first")
	}

	second, ok := doc.Property("second")
	if !ok || first.Ref == second.Ref {
		t.Fatal("ambiguous generic references")
	}
}

// assertTypeNameCollision checks subprocess diagnostics and rejects any schema bytes.
func assertTypeNameCollision(t *testing.T, generator *Generator, options *Source) {
	t.Helper()

	data, _, err := generator.Generate(t.Context(), *options)
	if err == nil || len(data) != 0 {
		t.Fatalf("colliding generation data=%q, error=%v", data, err)
	}

	for _, part := range []string{
		`definition name collision "common_Config"`, "github.com/acme/a/common.Config",
		"github.com/acme/b/common.Config", "--type-namer full", "rename",
	} {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("collision error missing %q: %v", part, err)
		}
	}
}
