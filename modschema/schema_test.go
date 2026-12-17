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

// TestTagProfiles checks grammar isolation and precise JSON literals.
func TestTagProfiles(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	writeGeneratorTestFile(t, filepath.Join(dir, "tags.go"), `package reuse

type Model struct {
	Enabled bool    "json:\"active,omitempty\" jsonschema:\"required,default=false,example=true\" default:\"true\""
	Max     uint64  "jsonschema:\"minimum=1,default=18446744073709551615\" minimum:\"2\" enum:\"[2,3]\""
	Name    string  "jsonschema:\"description=one\\\\, two\" description:\"label\""
	Points  [][]int "items.minItems:\"2\" items.items.maximum:\"8\""
}
`)

	g := new(Generator)

	for mode, want := range map[goschema.TagMode][]string{
		goschema.TagsCompact: {
			`"default":false`,
			`"examples":[true]`,
			`"default":18446744073709551615`,
			`"description":"one, two"`,
			`"required":["active",`,
		},
		goschema.TagsSeparate: {
			`"default":true`,
			`"enum":[2,3]`,
			`"minimum":2`,
			`"minItems":2`,
			`"maximum":8`,
			`"description":"label"`,
		},
		goschema.TagsDescription: {
			`"description":"required,default=false,example=true"`,
			`"description":"minimum=1,default=18446744073709551615"`,
		},
	} {
		raw, _, err := g.Generate(t.Context(), Source{
			Module: dir,
			Options: goschema.Options{
				Type: "Model",
				Tags: mode,
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		assertSchemaContains(t, raw, want...)
	}

	_, _, err := g.Generate(t.Context(), Source{
		Module: dir,
		Options: goschema.Options{
			Type: "Model",
			Tags: "unknown",
		},
	})
	if !errors.Is(err, goschema.ErrInvalidTagMode) {
		t.Fatalf("invalid profile: %v", err)
	}
}

// TestSourceGraph checks recursive references, embedded fields and static wire overrides.
func TestSourceGraph(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	writeGeneratorTestFile(t, filepath.Join(dir, "graph.go"), `package reuse

import "encoding/json"

type Base struct {
	ID     int
	Shadow bool
}

type Box[T any] struct {
	Value T
}

type Node struct {
	Base
	Shadow string
	Next   *Node "jsonschema:\"nullable\""
	Data   Box[int]
	Raw    json.RawMessage
	Pairs  []string
}

func (Node) JSONSchemaProperty(name string) any {
	switch name {
	case "Pairs":
		return [][2]float64(nil)
	}

	return nil
}

type Root = Node
`)

	raw, _, err := Generate(t.Context(), Source{Module: dir, Options: goschema.Options{Type: "Root"}})
	if err != nil {
		t.Fatal(err)
	}

	assertSchemaContains(t, raw,
		`"ID":{"type":"integer"}`,
		`"Shadow":{"type":"string"}`,
		`"Raw":{}`,
		`"Box[int]"`,
		`"Value":{"type":"integer"}`,
		`"maxItems":2`,
		`"minItems":2`,
		`"Next":{"anyOf":[{"$ref":"#/$defs/Node"},{"type":"null"}]}`,
	)
}

// TestSourceDiagnostics requires precise failures without evaluating model code.
func TestSourceDiagnostics(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	writeGeneratorTestFile(t, filepath.Join(dir, "invalid.go"), `package reuse
type Bad struct { Amount int "jsonschema:\"minimum=9007199254740993,maximum=9007199254740992\"" }
type Dynamic struct { Value string }
func (Dynamic) JSONSchemaProperty(name string) any { panic(name) }
`)

	g := new(Generator)
	_, _, err := g.Generate(t.Context(), Source{Module: dir, Options: goschema.Options{Type: "Bad"}})

	if !errors.Is(err, goschema.ErrInvalidFieldTag) ||
		!strings.Contains(err.Error(), "invalid.go:2:") ||
		!strings.Contains(err.Error(), "Amount") {
		t.Fatalf("bad tag diagnostic: %v", err)
	}

	_, _, err = g.Generate(t.Context(), Source{Module: dir, Options: goschema.Options{Type: "Dynamic"}})
	if err == nil || !strings.Contains(err.Error(), "invalid.go:4:") {
		t.Fatalf("dynamic hook diagnostic: %v", err)
	}
}

// TestWireTypes covers numeric property names and duration defaults in the example project.
func TestWireTypes(t *testing.T) {
	t.Parallel()

	raw, _, err := Generate(t.Context(), Source{
		Module:  filepath.Join("..", "testdata", "module_app"),
		Package: "github.com/woozymasta/schemadoc-test-app/model",
		Options: goschema.Options{Type: "ServiceConfig"},
	})
	if err != nil {
		t.Fatal(err)
	}

	assertSchemaContains(t, raw,
		`"patternProperties":{"^-?[0-9]+$"`,
		`"default":45000000000`,
		`"default":5000000000`,
	)
}

// assertSchemaContains checks exact JSON tokens independently of indentation.
func assertSchemaContains(t *testing.T, raw []byte, want ...string) {
	t.Helper()

	var compact bytes.Buffer

	if err := json.Compact(&compact, raw); err != nil {
		t.Fatal(err)
	}

	for _, part := range want {
		if !strings.Contains(compact.String(), part) {
			t.Errorf("missing %s in %s", part, compact.String())
		}
	}
}
