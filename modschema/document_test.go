// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
	document "github.com/woozymasta/schemadoc/schema"
)

// TestDocumentGeneration checks wire schemas, tag placement and reusable generator isolation.
func TestDocumentGeneration(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	writeGeneratorTestFile(t, filepath.Join(dir, "models.go"), `package reuse

type URLConfig struct{ A string }
type UrlConfig struct{ B int }
type hidden struct{ Value bool }
type List []int8

type Model struct {
	hidden "json:\"inside\""
	A []int "enum:\"[1,2]\""
	B List  "items.minLength:\"2\""
}
`)

	g := new(Generator)

	options := Source{
		Module: dir,
		Options: goschema.Options{
			Type: "Model",
			Tags: goschema.TagsSeparate,
			WireTypes: map[string]json.RawMessage{
				"example.com/reuse.List": json.RawMessage(`{"type":"array","items":{"type":"string"}}`),
			},
			Policy: goschema.Policy{StrictWireTypes: true},
		},
	}

	doc, err := g.GenerateDocument(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := doc.Property("inside"); !ok {
		t.Fatal("missing embedded property")
	}

	a, ok := doc.Property("A")
	if !ok || len(a.Items.Enum) != 2 {
		t.Fatal("enum was not applied to items")
	}

	b, ok := doc.Property("B")
	if !ok || b.Items.MinLength == nil || *b.Items.MinLength != 2 {
		t.Fatal("wire item was not constrained")
	}

	a.Title = "edited"

	next, err := g.GenerateDocument(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	if n, _ := next.Property("A"); n.Title != "" {
		t.Fatal("shared document state")
	}

	options.Type = "URLConfig"
	if _, err := g.GenerateDocument(t.Context(), options); err == nil {
		t.Fatal("unused wire type accepted")
	}

	options.WireTypes = nil

	upper, err := g.GenerateDocument(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	options.Type = "UrlConfig"
	mixed, err := g.GenerateDocument(t.Context(), options)

	if err != nil || upper.ID == mixed.ID {
		t.Fatalf("ID collision: %v", err)
	}
}

// TestMappedTypes verifies that callbacks apply before tags and validation.
func TestMappedTypes(t *testing.T) {
	t.Parallel()

	dir := newGeneratorTestModule(t)
	opt := Source{
		Module: dir,
		Options: goschema.Options{
			Type: "Config",
			Policy: goschema.Policy{
				MapType: func(name string) (*document.Document, error) {
					if name == "example.com/reuse.Config" {
						return &document.Document{Type: "string"}, nil
					}

					return nil, nil
				},
			},
		},
	}
	d, err := GenerateDocument(t.Context(), opt)

	if err != nil || d.Defs["Config"].Type != "string" {
		t.Fatalf("mapping: %v", err)
	}
}
