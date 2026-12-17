// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
)

// TestDefinitionConstraints keeps field overlays separate from shared definitions.
func TestDefinitionConstraints(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	writeGeneratorTestFile(t, filepath.Join(dir, "tags.go"), `package reuse

type List [][]string

type Fields struct {
	Names List "minItems:\"1\" items.items.minLength:\"2\""
	Other List
	Group Config "minProperties:\"1\""
}

type Wire struct {
	Custom Config
}

type Union struct {
	Base  Config
	Value any   "jsonschema:\"oneof_type=string;integer,anchor=sample\""
	Items []any "jsonschema:\"anyof_ref=#/$defs/Config\""
}

type Groups struct {
	A      string   "json:\",omitempty\" jsonschema:\"anyof_required=pair\""
	B      string   "json:\",omitempty\" jsonschema:\"anyof_required=pair\""
	C      string   "json:\",omitempty\" jsonschema:\"anyof_required=alone\""
	Values []string "jsonschema:\"minLength=1,default=a,default=b\""
	N      *int     "jsonschema:\"default=null,nullable\""
}`)

	g := new(Generator)

	union, _, err := g.Generate(t.Context(), Source{Module: dir, Options: goschema.Options{Type: "Union"}})
	if err != nil {
		t.Fatal(err)
	}

	assertSchemaContains(
		t,
		union,
		`"oneOf":[{"type":"string"},{"type":"integer"}]`,
		`"anyOf":[{"$ref":"#/$defs/Config"}]`,
		`"$anchor":"sample"`,
	)

	data, _, err := g.Generate(t.Context(), Source{
		Module: dir,
		Options: goschema.Options{
			Type: "Fields",
			Tags: goschema.TagsSeparate,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	assertSchemaContains(
		t,
		data,
		`"Names":{"$ref":"#/$defs/List","items":{"items":{"minLength":2}},"minItems":1}`,
		`"Other":{"$ref":"#/$defs/List"}`,
		`"minProperties":1`,
	)

	if strings.Count(string(data), "minLength") != 1 {
		t.Fatal("constraints leaked into shared definition")
	}

	data, _, err = g.Generate(t.Context(), Source{Module: dir, Options: goschema.Options{Type: "Groups"}})
	if err != nil {
		t.Fatal(err)
	}

	assertSchemaContains(
		t, data,
		`"required":["A","B"]`, `"required":["C"]`, `"default":["a","b"]`, `"default":null`,
	)

	data, _, err = g.Generate(
		t.Context(),
		Source{
			Module: dir,
			Options: goschema.Options{
				Type:      "Wire",
				WireTypes: map[string]json.RawMessage{"example.com/reuse.Config": json.RawMessage(`{"type":"string"}`)},
				Examples:  map[string][]any{"Wire.Custom": {"ok"}},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	assertSchemaContains(t, data, `"examples":["ok"]`, `"type":"string"`)
}

// TestNamedPointer keeps the intermediate reference after applying field constraints.
func TestNamedPointer(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	writeGeneratorTestFile(t, filepath.Join(dir, "pointer.go"), `package reuse

type Link *Config

type Holder struct {
	Child Link "jsonschema:\"minProperties=1\""
}
`)

	doc, err := GenerateDocument(t.Context(), Source{Module: dir, Options: goschema.Options{Type: "Holder"}})
	if err != nil {
		t.Fatal(err)
	}

	child, ok := doc.Property("Child")
	if !ok || child.Ref != "#/$defs/Link" || doc.Defs["Link"].Ref != "#/$defs/Config" {
		t.Fatalf("reference chain lost: %+v", child)
	}
}

// TestInvalidFieldContracts rejects invalid schema literals before publication.
func TestInvalidFieldContracts(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	cases := []struct {
		name string
		typ  string
		tag  string
	}{
		{
			name: "Quoted",
			typ:  "uint8",
			tag:  `json:",string" jsonschema:"default=999"`,
		},
		{
			name: "Key",
			typ:  "map[uint8]string",
			tag:  `jsonschema:"default={\"256\":\"bad\"}"`,
		},
		{
			name: "Fixed",
			typ:  "Pair",
			tag:  `jsonschema:"minItems=3"`,
		},
		{
			name: "Named",
			typ:  "List",
			tag:  `jsonschema:"minItems=1,items.minimum=128"`,
		},
		{
			name: "Sample",
			typ:  "List",
			tag:  `jsonschema:"items.default=300"`,
		},
		{
			name: "NestedSample",
			typ:  "Rows",
			tag:  `jsonschema:"items.items.default=300"`,
		},
		{
			name: "Pattern",
			typ:  "uint8",
			tag:  `json:",string" jsonschema:"pattern=.*,default=256"`,
		},
		{
			name: "Fraction",
			typ:  "int",
			tag:  `jsonschema:"minimum=0.1,maximum=0.9"`,
		},
		{
			name: "Negative",
			typ:  "int",
			tag:  `jsonschema:"exclusiveMinimum=-2,exclusiveMaximum=-1"`,
		},
		{
			name: "Nullable",
			typ:  "*int",
			tag:  `jsonschema:"nullable,minimum=10,enum=1"`,
		},
		{
			name: "Range",
			typ:  "uint8",
			tag:  `jsonschema:"default=300"`,
		},
		{
			name: "Bounds",
			typ:  "int8",
			tag:  `jsonschema:"minimum=128"`,
		},
		{
			name: "Empty",
			typ:  "int",
			tag:  `jsonschema:"minimum=5,enum=1,enum=2"`,
		},
		{
			name: "BadRegexp",
			typ:  "string",
			tag:  `jsonschema:"pattern=["`,
		},
		{
			name: "Extra",
			typ:  "string",
			tag:  `jsonschema_extras:"minLength=4"`,
		},
		{
			name: "Mixed",
			typ:  "int",
			tag:  `jsonschema:"example=1,examples=[2]"`,
		},
		{
			name: "Reversed",
			typ:  "int",
			tag:  `jsonschema:"examples=[2],example=1"`,
		},
		{
			name: "Conflict",
			typ:  "int",
			tag:  `jsonschema:"minimum=1,type=string"`,
		},
		{
			name: "NotArray",
			typ:  "int",
			tag:  `items.minimum:"1"`,
		},
	}

	var model strings.Builder

	model.WriteString(`package reuse

type Pair [2]int
type List []int8
type Rows []List
`)

	for _, tc := range cases {
		model.WriteString("type ")
		model.WriteString(tc.name)
		model.WriteString(" struct { X ")
		model.WriteString(tc.typ)
		model.WriteString(" `")
		model.WriteString(tc.tag)
		model.WriteString("` }\n")
	}

	writeGeneratorTestFile(t, filepath.Join(dir, "bad.go"), model.String())

	g := new(Generator)

	for _, tc := range cases {
		mode := goschema.TagsCompact
		if tc.name == "NotArray" {
			mode = goschema.TagsSeparate
		}

		_, _, err := g.Generate(t.Context(), Source{
			Module: dir,
			Options: goschema.Options{
				Type: tc.name,
				Tags: mode,
			},
		})
		if !errors.Is(err, goschema.ErrInvalidFieldTag) {
			t.Errorf("%s: %v", tc.name, err)
		}

		if tc.name == "BadRegexp" || tc.name == "Range" || tc.name == "Empty" {
			var field *goschema.FieldError

			if !errors.As(err, &field) ||
				field.Property != "X" ||
				field.Position.Line == 0 ||
				field.Path == "" ||
				field.Code == "" ||
				field.Keyword == "" {
				t.Errorf("missing position: %v", err)
			}
		}
	}
}

// TestImportedComments preserves documentation across package boundaries in a legacy module.
func TestImportedComments(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "model"), 0o700); err != nil {
		t.Fatal(err)
	}

	writeGeneratorTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/legacy\n\ngo 1.14\n")
	writeGeneratorTestFile(t, filepath.Join(dir, "config.go"), `package legacy

import "example.com/legacy/model"

type Config struct{ Source model.Source }
`)
	writeGeneratorTestFile(t, filepath.Join(dir, "model", "model.go"), `package model

// Source locates the input.
type Source struct {
	// File selects the input path.
	File  string
	Value interface{}
}

func (Source) JSONSchemaProperty(name string) interface{} {
	if name == "Value" {
		return (*int)(nil)
	}

	return nil
}
`)

	data, _, err := Generate(t.Context(), Source{Module: dir, Options: goschema.Options{Type: "Config"}})
	if err != nil {
		t.Fatal(err)
	}

	assertSchemaContains(t, data, "Source locates the input.", "File selects the input path.")
	assertSchemaContains(t, data, `"Value":{"type":"integer"}`)
}
