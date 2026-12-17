// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schema_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/woozymasta/schemadoc/internal/schemacodec"
	"github.com/woozymasta/schemadoc/schema"
)

// TestDocumentRoundTrip preserves JSON semantics through editable documents and YAML.
func TestDocumentRoundTrip(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"false",
		"true",
		"{}",
		`{
			"type": ["string", "null"],
			"default": null,
			"const": null,
			"examples": [],
			"title": "",
			"x-other": {"a": 1},
			"Title": "not-title"
		}`,
		`{
			"$defs": {
				"A/B": {
					"type": "integer",
					"minimum": -9223372036854775808,
					"maximum": 18446744073709551615
				}
			},
			"$ref": "#/$defs/A~1B"
		}`,
		`{
			"properties": {"enabled": false},
			"additionalProperties": true,
			"anyOf": [true, false],
			"required": [],
			"allOf": [{"properties": {}}]
		}`,
	} {
		doc, err := schema.Parse([]byte(input))
		if err != nil {
			t.Fatal(err)
		}

		yaml, err := doc.YAML()
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := schema.ParseYAML(yaml)
		if err != nil {
			t.Fatalf("%v: %s", err, yaml)
		}

		data, err := json.Marshal(decoded)
		if err != nil {
			t.Fatal(err)
		}

		want, err := schemacodec.DecodeJSON([]byte(input))
		if err != nil {
			t.Fatal(err)
		}

		got, err := schemacodec.DecodeJSON(data)
		if err != nil || !reflect.DeepEqual(want, got) {
			t.Fatalf("%s became %s: %v", input, data, err)
		}
	}
}

// TestDocumentEdits verifies local reference traversal and independent edits.
func TestDocumentEdits(t *testing.T) {
	t.Parallel()

	doc, err := schema.Parse([]byte(`{
		"$ref": "#/$defs/A~1B",
		"$defs": {
			"A/B": {"properties": {"key": {"default": null}}}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	prop, ok := doc.Property("key")
	if !ok || string(prop.Default) != "null" {
		t.Fatal("missing property")
	}

	prop.Title = "changed"
	if doc.Defs["A/B"].Properties["key"].Title != "changed" {
		t.Fatal("edit lost")
	}

	doc.Defs["A/B"].Ref = doc.Ref
	if _, ok := doc.Property("missing"); ok {
		t.Fatal("cycle")
	}

	doc.Items = doc
	if _, err := json.Marshal(doc); err == nil {
		t.Fatal("accepted Go pointer cycle")
	}

	for _, input := range []string{"null", "1", "[]", `{"type":null}`} {
		if _, err := schema.Parse([]byte(input)); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}
